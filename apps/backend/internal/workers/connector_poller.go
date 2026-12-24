package workers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"radare-datarecon/apps/backend/internal/cache"
	"radare-datarecon/apps/backend/internal/connectors"
)

const defaultConnectorPollInterval = 60 * time.Second
const defaultPollerTickInterval = 10 * time.Second

// ConnectorConfig represents a persisted external historian connector configuration.
type ConnectorConfig struct {
	ID                  uint            `gorm:"primarykey" json:"id"`
	TenantID            uint            `gorm:"not null;index" json:"tenant_id"`
	Name                string          `gorm:"not null" json:"name"`
	ConnectorType       string          `gorm:"not null" json:"connector_type"`
	ConfigJSON          json.RawMessage `gorm:"type:jsonb;not null" json:"config_json"`
	PollIntervalSeconds int             `gorm:"not null;default:60" json:"poll_interval_seconds"`
	Enabled             bool            `gorm:"not null;default:true" json:"enabled"`
	LastPolledAt        *time.Time      `json:"last_polled_at,omitempty"`
	LastError           string          `gorm:"not null;default:''" json:"last_error"`
	CreatedAt           time.Time       `json:"created_at"`
	UpdatedAt           time.Time       `json:"updated_at"`
}

// TableName returns the database table name for ConnectorConfig.
func (ConnectorConfig) TableName() string {
	return "connector_configs"
}

// TagBinding maps an internal Radare tag ID to an external historian tag name.
type TagBinding struct {
	TagID       uint   `json:"tag_id"`
	ExternalTag string `json:"external_tag"`
}

// ConnectorPollTarget pairs a connector configuration with its tag bindings.
type ConnectorPollTarget struct {
	Config   ConnectorConfig
	Bindings []TagBinding
}

// ConnectorPoller polls configured HistorianConnectors and caches fetched tag values.
type ConnectorPoller struct {
	Registry     *connectors.Registry
	SaveValueFn  func(ctx context.Context, tagID uint, value float64) error
	TouchFn      func(ctx context.Context, name string)
	NowFn        func() time.Time
	TickInterval time.Duration
}

// NewConnectorPoller creates a ConnectorPoller with default cache writers.
func NewConnectorPoller(registry *connectors.Registry) *ConnectorPoller {
	if registry == nil {
		registry = connectors.DefaultRegistry
	}
	return &ConnectorPoller{
		Registry:     registry,
		SaveValueFn:  cache.SetTagValue,
		TouchFn:      cache.TouchConnector,
		NowFn:        func() time.Time { return time.Now().UTC() },
		TickInterval: defaultPollerTickInterval,
	}
}

// PollOnce executes a single poll cycle for cfg and pushes values for mapped bindings.
func (p *ConnectorPoller) PollOnce(ctx context.Context, cfg ConnectorConfig, bindings []TagBinding) error {
	if !cfg.Enabled || len(bindings) == 0 {
		return nil
	}

	registry := p.Registry
	if registry == nil {
		registry = connectors.DefaultRegistry
	}
	saveFn := p.SaveValueFn
	if saveFn == nil {
		saveFn = cache.SetTagValue
	}
	touchFn := p.TouchFn
	if touchFn == nil {
		touchFn = cache.TouchConnector
	}
	nowFn := p.NowFn
	if nowFn == nil {
		nowFn = func() time.Time { return time.Now().UTC() }
	}

	tagMap := make(map[string][]uint, len(bindings))
	externalTags := make([]string, 0, len(bindings))
	for _, b := range bindings {
		if b.ExternalTag == "" {
			continue
		}
		if _, exists := tagMap[b.ExternalTag]; !exists {
			externalTags = append(externalTags, b.ExternalTag)
		}
		tagMap[b.ExternalTag] = append(tagMap[b.ExternalTag], b.TagID)
	}
	if len(externalTags) == 0 {
		return nil
	}

	conn, err := registry.Create(cfg.ConnectorType, cfg.ConfigJSON)
	if err != nil {
		return fmt.Errorf("create connector %q (%s): %w", cfg.Name, cfg.ConnectorType, err)
	}

	to := nowFn().UTC()
	interval := time.Duration(cfg.PollIntervalSeconds) * time.Second
	if interval <= 0 {
		interval = defaultConnectorPollInterval
	}
	from := to.Add(-interval)
	if cfg.LastPolledAt != nil && !cfg.LastPolledAt.IsZero() && cfg.LastPolledAt.Before(to) {
		from = cfg.LastPolledAt.UTC()
	}

	readings, err := conn.FetchReadings(ctx, externalTags, from, to)
	if err != nil {
		return fmt.Errorf("fetch readings for connector %q: %w", cfg.Name, err)
	}

	heartbeatName := cfg.Name
	if heartbeatName == "" {
		heartbeatName = cfg.ConnectorType
	}
	touchFn(ctx, heartbeatName)

	// Keep the latest reading per external tag in case multiple samples are returned.
	latestByTag := make(map[string]connectors.Reading, len(externalTags))
	for _, r := range readings {
		prev, ok := latestByTag[r.Tag]
		if !ok || !r.Timestamp.Before(prev.Timestamp) {
			latestByTag[r.Tag] = r
		}
	}

	var saveErrs []error
	for extTag, reading := range latestByTag {
		tagIDs, ok := tagMap[extTag]
		if !ok {
			continue
		}
		for _, tagID := range tagIDs {
			if err := saveFn(ctx, tagID, reading.Value); err != nil {
				saveErrs = append(saveErrs, fmt.Errorf("save tag %d (%s): %w", tagID, extTag, err))
			}
		}
	}

	return errors.Join(saveErrs...)
}

// RunLoop periodically loads connector targets and polls each due connector until ctx is cancelled.
func (p *ConnectorPoller) RunLoop(ctx context.Context, loadConfigsFn func(ctx context.Context) ([]ConnectorPollTarget, error)) {
	if loadConfigsFn == nil {
		return
	}

	tickInterval := p.TickInterval
	if tickInterval <= 0 {
		tickInterval = defaultPollerTickInterval
	}
	nowFn := p.NowFn
	if nowFn == nil {
		nowFn = func() time.Time { return time.Now().UTC() }
	}

	lastRun := make(map[uint]time.Time)

	runPass := func() {
		targets, err := loadConfigsFn(ctx)
		if err != nil {
			slog.Warn("Connector poller: failed to load configs", "error", err)
			return
		}

		now := nowFn().UTC()
		for _, target := range targets {
			if ctx.Err() != nil {
				return
			}
			if !target.Config.Enabled {
				continue
			}

			interval := time.Duration(target.Config.PollIntervalSeconds) * time.Second
			if interval <= 0 {
				interval = defaultConnectorPollInterval
			}
			if prev, ok := lastRun[target.Config.ID]; ok && now.Sub(prev) < interval {
				continue
			}

			lastRun[target.Config.ID] = now
			if err := p.PollOnce(ctx, target.Config, target.Bindings); err != nil {
				slog.Warn("Connector poller: poll failed",
					"connector_id", target.Config.ID,
					"connector_name", target.Config.Name,
					"error", err,
				)
			}
		}
	}

	runPass()

	ticker := time.NewTicker(tickInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			runPass()
		}
	}
}
