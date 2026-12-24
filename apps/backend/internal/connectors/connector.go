package connectors

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"
)

// Connector type identifiers registered in DefaultRegistry.
const (
	TypePIWebAPI     = "pi_web_api"
	TypeOPCUA        = "opcua"
	TypeSQLHistorian = "sql_historian"
)

var (
	// ErrUnknownConnector is returned when a connector type is not registered.
	ErrUnknownConnector = errors.New("unknown connector type")
	// ErrInvalidConfig is returned when connector configuration fails validation.
	ErrInvalidConfig = errors.New("invalid connector configuration")
)

// Reading represents a single time-series sample fetched from an external historian.
type Reading struct {
	Tag       string    `json:"tag"`
	Timestamp time.Time `json:"timestamp"`
	Value     float64   `json:"value"`
	Quality   string    `json:"quality"`
}

// HistorianConnector defines the contract for external industrial historian adapters.
type HistorianConnector interface {
	// Name returns the canonical connector type identifier.
	Name() string
	// TestConnection verifies that the external historian is reachable and credentials are valid.
	TestConnection(ctx context.Context) error
	// FetchReadings retrieves historical values for the given external tags in [from, to].
	FetchReadings(ctx context.Context, tags []string, from, to time.Time) ([]Reading, error)
}

// FactoryFunc constructs a HistorianConnector from a JSON configuration payload.
type FactoryFunc func(rawConfig json.RawMessage) (HistorianConnector, error)

// Registry manages available HistorianConnector factories by type name.
type Registry struct {
	mu        sync.RWMutex
	factories map[string]FactoryFunc
}

// NewRegistry creates an empty connector registry.
func NewRegistry() *Registry {
	return &Registry{
		factories: make(map[string]FactoryFunc),
	}
}

// Register associates a connector type name with its factory function.
func (r *Registry) Register(connectorType string, factory FactoryFunc) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.factories[connectorType] = factory
}

// Create instantiates a HistorianConnector for the given type and JSON config.
func (r *Registry) Create(connectorType string, rawConfig json.RawMessage) (HistorianConnector, error) {
	r.mu.RLock()
	factory, ok := r.factories[connectorType]
	r.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrUnknownConnector, connectorType)
	}
	return factory(rawConfig)
}

// SupportedTypes returns the sorted list of registered connector type names.
func (r *Registry) SupportedTypes() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	types := make([]string, 0, len(r.factories))
	for k := range r.factories {
		types = append(types, k)
	}
	sort.Strings(types)
	return types
}

// DefaultRegistry is the global registry populated by built-in connectors.
var DefaultRegistry = NewRegistry()

// Register registers a connector factory in DefaultRegistry.
func Register(connectorType string, factory FactoryFunc) {
	DefaultRegistry.Register(connectorType, factory)
}

// Create instantiates a connector from DefaultRegistry.
func Create(connectorType string, rawConfig json.RawMessage) (HistorianConnector, error) {
	return DefaultRegistry.Create(connectorType, rawConfig)
}

// SupportedTypes returns all connector types registered in DefaultRegistry.
func SupportedTypes() []string {
	return DefaultRegistry.SupportedTypes()
}
