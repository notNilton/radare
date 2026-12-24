package connectors

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// Supported OPC UA security policies and modes.
const (
	OPCUAPolicyNone               = "None"
	OPCUAPolicyBasic128Rsa15      = "Basic128Rsa15"
	OPCUAPolicyBasic256           = "Basic256"
	OPCUAPolicyBasic256Sha256     = "Basic256Sha256"
	OPCUAPolicyAes128Sha256RsaOaep = "Aes128_Sha256_RsaOaep"
	OPCUAPolicyAes256Sha256RsaPss  = "Aes256_Sha256_RsaPss"

	OPCUAModeNone           = "None"
	OPCUAModeSign           = "Sign"
	OPCUAModeSignAndEncrypt = "SignAndEncrypt"

	opcuaDefaultTimeout = 15
)

var (
	validOPCUAPolicies = map[string]bool{
		OPCUAPolicyNone:                true,
		OPCUAPolicyBasic128Rsa15:       true,
		OPCUAPolicyBasic256:            true,
		OPCUAPolicyBasic256Sha256:      true,
		OPCUAPolicyAes128Sha256RsaOaep: true,
		OPCUAPolicyAes256Sha256RsaPss:  true,
	}
	validOPCUAModes = map[string]bool{
		OPCUAModeNone:           true,
		OPCUAModeSign:           true,
		OPCUAModeSignAndEncrypt: true,
	}
	opcuaNodeIDPattern = regexp.MustCompile(`^(ns=\d+;)?[isgb]=.+$`)
)

// OPCUAConfig defines the connection, security, and node mapping settings for OPC UA.
type OPCUAConfig struct {
	Endpoint       string            `json:"endpoint"`
	SecurityPolicy string            `json:"security_policy,omitempty"`
	SecurityMode   string            `json:"security_mode,omitempty"`
	Username       string            `json:"username,omitempty"`
	Password       string            `json:"password,omitempty"`
	NodeMappings   map[string]string `json:"node_mappings,omitempty"`
	TimeoutSeconds int               `json:"timeout_seconds,omitempty"`
}

// Validate checks endpoint syntax, security policy/mode pairing, and node IDs.
func (c *OPCUAConfig) Validate() error {
	if strings.TrimSpace(c.Endpoint) == "" {
		return fmt.Errorf("%w: endpoint is required", ErrInvalidConfig)
	}
	parsed, err := url.Parse(c.Endpoint)
	if err != nil || parsed.Scheme != "opc.tcp" || parsed.Host == "" {
		return fmt.Errorf("%w: endpoint must be a valid opc.tcp:// URL", ErrInvalidConfig)
	}

	policy := c.SecurityPolicy
	if policy == "" {
		policy = OPCUAPolicyNone
	}
	if !validOPCUAPolicies[policy] {
		return fmt.Errorf("%w: unsupported security_policy %q", ErrInvalidConfig, policy)
	}

	mode := c.SecurityMode
	if mode == "" {
		mode = OPCUAModeNone
	}
	if !validOPCUAModes[mode] {
		return fmt.Errorf("%w: unsupported security_mode %q", ErrInvalidConfig, mode)
	}

	if (policy == OPCUAPolicyNone) != (mode == OPCUAModeNone) {
		return fmt.Errorf("%w: security_policy None requires security_mode None", ErrInvalidConfig)
	}

	for tag, nodeID := range c.NodeMappings {
		if err := ValidateNodeID(nodeID); err != nil {
			return fmt.Errorf("%w: mapping for %q: %v", ErrInvalidConfig, tag, err)
		}
	}
	return nil
}

// ValidateNodeID checks whether s conforms to standard OPC UA NodeId string syntax.
func ValidateNodeID(s string) error {
	if !opcuaNodeIDPattern.MatchString(strings.TrimSpace(s)) {
		return fmt.Errorf("invalid OPC UA node id %q", s)
	}
	return nil
}

// OPCUAClient abstracts the underlying OPC UA transport/session for batch history reads.
type OPCUAClient interface {
	Ping(ctx context.Context, cfg OPCUAConfig) error
	ReadHistoryBatch(ctx context.Context, cfg OPCUAConfig, nodeIDs []string, from, to time.Time) ([]Reading, error)
}

// OPCUAConnector implements HistorianConnector for OPC UA servers.
type OPCUAConnector struct {
	cfg    OPCUAConfig
	client OPCUAClient
}

func init() {
	Register(TypeOPCUA, func(raw json.RawMessage) (HistorianConnector, error) {
		var cfg OPCUAConfig
		if err := json.Unmarshal(raw, &cfg); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalidConfig, err)
		}
		return NewOPCUAConnector(cfg)
	})
}

// NewOPCUAConnector creates an OPCUAConnector using the default TCP reachability client.
func NewOPCUAConnector(cfg OPCUAConfig) (*OPCUAConnector, error) {
	return NewOPCUAConnectorWithClient(cfg, nil)
}

// NewOPCUAConnectorWithClient creates an OPCUAConnector with a custom OPCUAClient implementation.
func NewOPCUAConnectorWithClient(cfg OPCUAConfig, client OPCUAClient) (*OPCUAConnector, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if cfg.SecurityPolicy == "" {
		cfg.SecurityPolicy = OPCUAPolicyNone
	}
	if cfg.SecurityMode == "" {
		cfg.SecurityMode = OPCUAModeNone
	}
	if cfg.TimeoutSeconds <= 0 {
		cfg.TimeoutSeconds = opcuaDefaultTimeout
	}
	if client == nil {
		client = defaultOPCUAClient{}
	}
	return &OPCUAConnector{cfg: cfg, client: client}, nil
}

// Name returns "opcua".
func (c *OPCUAConnector) Name() string {
	return TypeOPCUA
}

// TestConnection verifies connectivity to the configured OPC UA endpoint.
func (c *OPCUAConnector) TestConnection(ctx context.Context) error {
	return c.client.Ping(ctx, c.cfg)
}

// FetchReadings resolves logical tags via NodeMappings and executes a batch read.
func (c *OPCUAConnector) FetchReadings(ctx context.Context, tags []string, from, to time.Time) ([]Reading, error) {
	if to.Before(from) {
		return nil, fmt.Errorf("invalid time range: to (%s) is before from (%s)", to, from)
	}
	if len(tags) == 0 {
		return []Reading{}, nil
	}

	nodeIDs := make([]string, 0, len(tags))
	reverseMap := make(map[string]string, len(tags))
	for _, tag := range tags {
		nodeID := tag
		if mapped, ok := c.cfg.NodeMappings[tag]; ok && mapped != "" {
			nodeID = mapped
		}
		if err := ValidateNodeID(nodeID); err != nil {
			return nil, err
		}
		nodeIDs = append(nodeIDs, nodeID)
		reverseMap[nodeID] = tag
	}

	readings, err := c.client.ReadHistoryBatch(ctx, c.cfg, nodeIDs, from, to)
	if err != nil {
		return nil, err
	}

	for i := range readings {
		if origTag, ok := reverseMap[readings[i].Tag]; ok {
			readings[i].Tag = origTag
		}
	}
	return readings, nil
}

type defaultOPCUAClient struct{}

func (defaultOPCUAClient) Ping(ctx context.Context, cfg OPCUAConfig) error {
	parsed, err := url.Parse(cfg.Endpoint)
	if err != nil {
		return err
	}
	host := parsed.Host
	if !strings.Contains(host, ":") {
		host += ":4840"
	}
	dialer := net.Dialer{Timeout: time.Duration(cfg.TimeoutSeconds) * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", host)
	if err != nil {
		return fmt.Errorf("opcua tcp dial %s failed: %w", host, err)
	}
	_ = conn.Close()
	return nil
}

func (defaultOPCUAClient) ReadHistoryBatch(context.Context, OPCUAConfig, []string, time.Time, time.Time) ([]Reading, error) {
	return nil, errors.New("opcua binary session client not configured")
}
