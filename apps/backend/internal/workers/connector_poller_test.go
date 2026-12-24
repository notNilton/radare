package workers

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"radare-datarecon/apps/backend/internal/connectors"
)

type mockHistorianConnector struct {
	name     string
	readings []connectors.Reading
	fetchErr error
	called   int
}

func (m *mockHistorianConnector) Name() string {
	return m.name
}

func (m *mockHistorianConnector) TestConnection(ctx context.Context) error {
	return nil
}

func (m *mockHistorianConnector) FetchReadings(ctx context.Context, tags []string, from, to time.Time) ([]connectors.Reading, error) {
	m.called++
	if m.fetchErr != nil {
		return nil, m.fetchErr
	}
	return m.readings, nil
}

func TestConnectorPoller_PollOnce_Success(t *testing.T) {
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	mockConn := &mockHistorianConnector{
		name: "mock_historian",
		readings: []connectors.Reading{
			{Tag: "EXT.FLOW.1", Timestamp: now.Add(-30 * time.Second), Value: 100.25, Quality: "Good"},
			{Tag: "EXT.FLOW.1", Timestamp: now.Add(-5 * time.Second), Value: 102.75, Quality: "Good"},
			{Tag: "EXT.TEMP.1", Timestamp: now.Add(-10 * time.Second), Value: 345.5, Quality: "Good"},
			{Tag: "EXT.UNMAPPED", Timestamp: now.Add(-10 * time.Second), Value: 999.0, Quality: "Good"},
		},
	}

	reg := connectors.NewRegistry()
	reg.Register("mock_historian", func(raw json.RawMessage) (connectors.HistorianConnector, error) {
		return mockConn, nil
	})

	saved := make(map[uint]float64)
	var touched []string

	poller := NewConnectorPoller(reg)
	poller.NowFn = func() time.Time { return now }
	poller.SaveValueFn = func(ctx context.Context, tagID uint, value float64) error {
		saved[tagID] = value
		return nil
	}
	poller.TouchFn = func(ctx context.Context, name string) {
		touched = append(touched, name)
	}

	cfg := ConnectorConfig{
		ID:                  1,
		TenantID:            10,
		Name:                "pi-plant-a",
		ConnectorType:       "mock_historian",
		ConfigJSON:          json.RawMessage(`{"endpoint":"https://historian.local"}`),
		PollIntervalSeconds: 60,
		Enabled:             true,
	}
	bindings := []TagBinding{
		{TagID: 101, ExternalTag: "EXT.FLOW.1"},
		{TagID: 102, ExternalTag: "EXT.TEMP.1"},
	}

	if err := poller.PollOnce(context.Background(), cfg, bindings); err != nil {
		t.Fatalf("PollOnce() unexpected error: %v", err)
	}

	if mockConn.called != 1 {
		t.Fatalf("expected FetchReadings called once, got %d", mockConn.called)
	}
	if len(touched) != 1 || touched[0] != "pi-plant-a" {
		t.Fatalf("expected TouchFn called with 'pi-plant-a', got %v", touched)
	}
	if got := saved[101]; got != 102.75 {
		t.Errorf("tag 101 value = %v, want 102.75 (latest sample)", got)
	}
	if got := saved[102]; got != 345.5 {
		t.Errorf("tag 102 value = %v, want 345.5", got)
	}
	if len(saved) != 2 {
		t.Errorf("expected 2 saved tags, got %d (%v)", len(saved), saved)
	}
}

func TestConnectorPoller_PollOnce_Disabled(t *testing.T) {
	mockConn := &mockHistorianConnector{name: "mock_historian"}
	reg := connectors.NewRegistry()
	reg.Register("mock_historian", func(raw json.RawMessage) (connectors.HistorianConnector, error) {
		return mockConn, nil
	})

	touched := false
	saved := false
	poller := NewConnectorPoller(reg)
	poller.SaveValueFn = func(ctx context.Context, tagID uint, value float64) error {
		saved = true
		return nil
	}
	poller.TouchFn = func(ctx context.Context, name string) {
		touched = true
	}

	cfg := ConnectorConfig{
		ID:            2,
		Name:          "disabled-conn",
		ConnectorType: "mock_historian",
		Enabled:       false,
	}
	bindings := []TagBinding{{TagID: 1, ExternalTag: "EXT.1"}}

	if err := poller.PollOnce(context.Background(), cfg, bindings); err != nil {
		t.Fatalf("PollOnce() unexpected error for disabled config: %v", err)
	}
	if mockConn.called != 0 || touched || saved {
		t.Fatalf("expected no connector calls for disabled config (called=%d, touched=%v, saved=%v)", mockConn.called, touched, saved)
	}
}

func TestConnectorPoller_PollOnce_ErrorsCapturedWithoutPanic(t *testing.T) {
	t.Run("unknown connector type", func(t *testing.T) {
		reg := connectors.NewRegistry()
		touched := false
		poller := NewConnectorPoller(reg)
		poller.TouchFn = func(ctx context.Context, name string) { touched = true }
		poller.SaveValueFn = func(ctx context.Context, tagID uint, value float64) error { return nil }

		cfg := ConnectorConfig{
			ID:            3,
			Name:          "missing-type",
			ConnectorType: "does_not_exist",
			Enabled:       true,
		}
		err := poller.PollOnce(context.Background(), cfg, []TagBinding{{TagID: 1, ExternalTag: "EXT.1"}})
		if err == nil {
			t.Fatal("expected error for unknown connector type, got nil")
		}
		if !errors.Is(err, connectors.ErrUnknownConnector) {
			t.Fatalf("expected ErrUnknownConnector, got %v", err)
		}
		if touched {
			t.Fatal("expected TouchFn not to be called on factory error")
		}
	})

	t.Run("fetch readings error", func(t *testing.T) {
		expectedErr := errors.New("historian timeout")
		mockConn := &mockHistorianConnector{
			name:     "mock_historian",
			fetchErr: expectedErr,
		}
		reg := connectors.NewRegistry()
		reg.Register("mock_historian", func(raw json.RawMessage) (connectors.HistorianConnector, error) {
			return mockConn, nil
		})

		touched := false
		saved := false
		poller := NewConnectorPoller(reg)
		poller.TouchFn = func(ctx context.Context, name string) { touched = true }
		poller.SaveValueFn = func(ctx context.Context, tagID uint, value float64) error {
			saved = true
			return nil
		}

		cfg := ConnectorConfig{
			ID:            4,
			Name:          "failing-conn",
			ConnectorType: "mock_historian",
			Enabled:       true,
		}
		err := poller.PollOnce(context.Background(), cfg, []TagBinding{{TagID: 1, ExternalTag: "EXT.1"}})
		if !errors.Is(err, expectedErr) {
			t.Fatalf("expected wrapped %v, got %v", expectedErr, err)
		}
		if touched || saved {
			t.Fatalf("expected no heartbeat or save on fetch error (touched=%v, saved=%v)", touched, saved)
		}
	})

	t.Run("save value error does not abort remaining tags", func(t *testing.T) {
		now := time.Now().UTC()
		mockConn := &mockHistorianConnector{
			name: "mock_historian",
			readings: []connectors.Reading{
				{Tag: "EXT.1", Timestamp: now, Value: 11.1},
				{Tag: "EXT.2", Timestamp: now, Value: 22.2},
			},
		}
		reg := connectors.NewRegistry()
		reg.Register("mock_historian", func(raw json.RawMessage) (connectors.HistorianConnector, error) {
			return mockConn, nil
		})

		saveErr := errors.New("redis unavailable")
		saved := make(map[uint]float64)
		poller := NewConnectorPoller(reg)
		poller.TouchFn = func(ctx context.Context, name string) {}
		poller.SaveValueFn = func(ctx context.Context, tagID uint, value float64) error {
			if tagID == 1 {
				return saveErr
			}
			saved[tagID] = value
			return nil
		}

		cfg := ConnectorConfig{
			ID:            5,
			Name:          "partial-save",
			ConnectorType: "mock_historian",
			Enabled:       true,
		}
		err := poller.PollOnce(context.Background(), cfg, []TagBinding{
			{TagID: 1, ExternalTag: "EXT.1"},
			{TagID: 2, ExternalTag: "EXT.2"},
		})
		if !errors.Is(err, saveErr) {
			t.Fatalf("expected saveErr, got %v", err)
		}
		if saved[2] != 22.2 {
			t.Fatalf("expected tag 2 to still be saved, got %v", saved[2])
		}
	})
}

func TestConnectorPoller_RunLoop_PollsAndCancelsCleanly(t *testing.T) {
	mockConn := &mockHistorianConnector{
		name: "mock_historian",
		readings: []connectors.Reading{
			{Tag: "EXT.A", Timestamp: time.Now().UTC(), Value: 42.0},
		},
	}
	reg := connectors.NewRegistry()
	reg.Register("mock_historian", func(raw json.RawMessage) (connectors.HistorianConnector, error) {
		return mockConn, nil
	})

	var mu sync.Mutex
	savedCount := 0
	touchedCount := 0

	poller := NewConnectorPoller(reg)
	poller.TickInterval = 15 * time.Millisecond
	poller.SaveValueFn = func(ctx context.Context, tagID uint, value float64) error {
		mu.Lock()
		savedCount++
		mu.Unlock()
		return nil
	}
	poller.TouchFn = func(ctx context.Context, name string) {
		mu.Lock()
		touchedCount++
		mu.Unlock()
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})

	go func() {
		defer close(done)
		poller.RunLoop(ctx, func(ctx context.Context) ([]ConnectorPollTarget, error) {
			return []ConnectorPollTarget{
				{
					Config: ConnectorConfig{
						ID:                  10,
						Name:                "loop-conn",
						ConnectorType:       "mock_historian",
						PollIntervalSeconds: 60,
						Enabled:             true,
					},
					Bindings: []TagBinding{{TagID: 500, ExternalTag: "EXT.A"}},
				},
			}, nil
		})
	}()

	time.Sleep(40 * time.Millisecond)
	cancel()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("RunLoop did not exit after context cancellation")
	}

	mu.Lock()
	defer mu.Unlock()
	if savedCount != 1 {
		t.Errorf("expected 1 poll within 60s interval, got savedCount=%d", savedCount)
	}
	if touchedCount != 1 {
		t.Errorf("expected 1 heartbeat touch, got touchedCount=%d", touchedCount)
	}
}
