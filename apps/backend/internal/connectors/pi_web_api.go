package connectors

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	piModeRecorded     = "recorded"
	piModeInterpolated = "interpolated"
	piDefaultInterval  = "1h"
	piDefaultTimeout   = 30
)

// PIWebAPIConfig holds connection and query settings for an OSIsoft PI Web API server.
type PIWebAPIConfig struct {
	BaseURL            string `json:"base_url"`
	AuthType           string `json:"auth_type"` // "basic", "bearer", or "none"
	Username           string `json:"username,omitempty"`
	Password           string `json:"password,omitempty"`
	Token              string `json:"token,omitempty"`
	Mode               string `json:"mode,omitempty"`               // "recorded" (default) or "interpolated"
	Interval           string `json:"interval,omitempty"`           // used when mode == "interpolated"
	TimeoutSeconds     int    `json:"timeout_seconds,omitempty"`    // HTTP request timeout
	InsecureSkipVerify bool   `json:"insecure_skip_verify,omitempty"`
}

// Validate checks that the PI Web API configuration is well-formed.
func (c *PIWebAPIConfig) Validate() error {
	if strings.TrimSpace(c.BaseURL) == "" {
		return fmt.Errorf("%w: base_url is required", ErrInvalidConfig)
	}
	parsed, err := url.Parse(c.BaseURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return fmt.Errorf("%w: base_url must be a valid http or https URL", ErrInvalidConfig)
	}

	switch strings.ToLower(strings.TrimSpace(c.AuthType)) {
	case "", "none":
	case "basic":
		if strings.TrimSpace(c.Username) == "" {
			return fmt.Errorf("%w: username is required for basic auth", ErrInvalidConfig)
		}
	case "bearer":
		if strings.TrimSpace(c.Token) == "" {
			return fmt.Errorf("%w: token is required for bearer auth", ErrInvalidConfig)
		}
	default:
		return fmt.Errorf("%w: unsupported auth_type %q", ErrInvalidConfig, c.AuthType)
	}

	switch strings.ToLower(strings.TrimSpace(c.Mode)) {
	case "", piModeRecorded, piModeInterpolated:
	default:
		return fmt.Errorf("%w: unsupported mode %q (expected recorded or interpolated)", ErrInvalidConfig, c.Mode)
	}

	return nil
}

// PIWebAPIConnector implements HistorianConnector for OSIsoft PI Web API over HTTPS/HTTP.
type PIWebAPIConnector struct {
	cfg     PIWebAPIConfig
	baseURL string
	client  *http.Client
}

func init() {
	Register(TypePIWebAPI, func(raw json.RawMessage) (HistorianConnector, error) {
		var cfg PIWebAPIConfig
		if err := json.Unmarshal(raw, &cfg); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalidConfig, err)
		}
		return NewPIWebAPIConnector(cfg)
	})
}

// NewPIWebAPIConnector validates cfg and returns a configured PIWebAPIConnector.
func NewPIWebAPIConnector(cfg PIWebAPIConfig) (*PIWebAPIConnector, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if cfg.Mode == "" {
		cfg.Mode = piModeRecorded
	} else {
		cfg.Mode = strings.ToLower(strings.TrimSpace(cfg.Mode))
	}
	if cfg.Interval == "" {
		cfg.Interval = piDefaultInterval
	}
	if cfg.TimeoutSeconds <= 0 {
		cfg.TimeoutSeconds = piDefaultTimeout
	}
	cfg.AuthType = strings.ToLower(strings.TrimSpace(cfg.AuthType))

	transport := &http.Transport{}
	if cfg.InsecureSkipVerify {
		transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // explicit user opt-in for self-signed industrial certs
	}

	return &PIWebAPIConnector{
		cfg:     cfg,
		baseURL: strings.TrimRight(cfg.BaseURL, "/"),
		client: &http.Client{
			Timeout:   time.Duration(cfg.TimeoutSeconds) * time.Second,
			Transport: transport,
		},
	}, nil
}

// Name returns "pi_web_api".
func (c *PIWebAPIConnector) Name() string {
	return TypePIWebAPI
}

// TestConnection performs a GET request to the PI Web API root endpoint.
func (c *PIWebAPIConnector) TestConnection(ctx context.Context) error {
	req, err := c.newRequest(ctx, http.MethodGet, c.baseURL)
	if err != nil {
		return err
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return fmt.Errorf("pi_web_api connection failed: %w", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("pi_web_api returned HTTP %d", resp.StatusCode)
	}
	return nil
}

// FetchReadings queries /streams/{webId}/recorded or /interpolated for each tag WebID.
func (c *PIWebAPIConnector) FetchReadings(ctx context.Context, tags []string, from, to time.Time) ([]Reading, error) {
	if to.Before(from) {
		return nil, fmt.Errorf("invalid time range: to (%s) is before from (%s)", to, from)
	}
	if len(tags) == 0 {
		return []Reading{}, nil
	}

	var readings []Reading
	for _, webID := range tags {
		tagReadings, err := c.fetchStream(ctx, webID, from, to)
		if err != nil {
			return nil, err
		}
		readings = append(readings, tagReadings...)
	}
	return readings, nil
}

func (c *PIWebAPIConnector) fetchStream(ctx context.Context, webID string, from, to time.Time) ([]Reading, error) {
	endpoint := fmt.Sprintf("%s/streams/%s/%s", c.baseURL, url.PathEscape(webID), c.cfg.Mode)
	params := url.Values{}
	params.Set("startTime", from.UTC().Format(time.RFC3339))
	params.Set("endTime", to.UTC().Format(time.RFC3339))
	if c.cfg.Mode == piModeInterpolated {
		params.Set("interval", c.cfg.Interval)
	}

	req, err := c.newRequest(ctx, http.MethodGet, endpoint+"?"+params.Encode())
	if err != nil {
		return nil, err
	}

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("pi_web_api fetch %q failed: %w", webID, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("pi_web_api fetch %q returned HTTP %d: %s", webID, resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var payload piStreamResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, fmt.Errorf("pi_web_api decode %q failed: %w", webID, err)
	}

	out := make([]Reading, 0, len(payload.Items))
	for _, item := range payload.Items {
		val, ok := extractPIFloat(item.Value)
		if !ok {
			slog.Debug("pi_web_api skipping non-numeric value", "web_id", webID, "timestamp", item.Timestamp)
			continue
		}
		quality := "Good"
		if !item.Good {
			quality = "Bad"
		} else if item.Questionable {
			quality = "Questionable"
		} else if item.Substituted {
			quality = "Substituted"
		}
		out = append(out, Reading{
			Tag:       webID,
			Timestamp: item.Timestamp,
			Value:     val,
			Quality:   quality,
		})
	}
	return out, nil
}

func (c *PIWebAPIConnector) newRequest(ctx context.Context, method, targetURL string) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, targetURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	switch c.cfg.AuthType {
	case "basic":
		creds := base64.StdEncoding.EncodeToString([]byte(c.cfg.Username + ":" + c.cfg.Password))
		req.Header.Set("Authorization", "Basic "+creds)
	case "bearer":
		req.Header.Set("Authorization", "Bearer "+c.cfg.Token)
	}
	return req, nil
}

type piStreamResponse struct {
	Items []piStreamItem `json:"Items"`
}

type piStreamItem struct {
	Timestamp    time.Time `json:"Timestamp"`
	Value        any       `json:"Value"`
	Good         bool      `json:"Good"`
	Questionable bool      `json:"Questionable"`
	Substituted  bool      `json:"Substituted"`
}

func extractPIFloat(v any) (float64, bool) {
	switch val := v.(type) {
	case float64:
		return val, true
	case int64:
		return float64(val), true
	case json.Number:
		f, err := val.Float64()
		return f, err == nil
	case string:
		f, err := strconv.ParseFloat(val, 64)
		return f, err == nil
	default:
		return 0, false
	}
}
