package connectors

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestRegistrySupportedTypesAndCreate(t *testing.T) {
	types := SupportedTypes()
	if len(types) < 3 {
		t.Fatalf("expected at least 3 registered connectors, got %v", types)
	}

	if _, err := Create("unknown_type", json.RawMessage(`{}`)); !errors.Is(err, ErrUnknownConnector) {
		t.Fatalf("expected ErrUnknownConnector, got %v", err)
	}

	conn, err := Create(TypePIWebAPI, json.RawMessage(`{"base_url":"https://pi.local/piwebapi","auth_type":"none"}`))
	if err != nil {
		t.Fatalf("unexpected error creating pi_web_api: %v", err)
	}
	if conn.Name() != TypePIWebAPI {
		t.Fatalf("expected name %q, got %q", TypePIWebAPI, conn.Name())
	}
}

func TestPIWebAPIConnector_BasicAndBearerAuth(t *testing.T) {
	var seenAuth string
	var seenPath string
	var seenQuery string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenAuth = r.Header.Get("Authorization")
		seenPath = r.URL.Path
		seenQuery = r.URL.RawQuery

		switch {
		case r.URL.Path == "/piwebapi":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"Links":{}}`))
		case strings.HasSuffix(r.URL.Path, "/recorded"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"Items": [
					{"Timestamp":"2026-01-01T00:00:00Z","Value":42.5,"Good":true,"Questionable":false,"Substituted":false},
					{"Timestamp":"2026-01-01T00:05:00Z","Value":43.0,"Good":true,"Questionable":true,"Substituted":false},
					{"Timestamp":"2026-01-01T00:10:00Z","Value":{"Name":"Bad"},"Good":false}
				]
			}`))
		case strings.HasSuffix(r.URL.Path, "/interpolated"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"Items": [
					{"Timestamp":"2026-01-01T00:00:00Z","Value":10.25,"Good":true}
				]
			}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	// Basic auth + recorded mode
	c, err := NewPIWebAPIConnector(PIWebAPIConfig{
		BaseURL:  srv.URL + "/piwebapi",
		AuthType: "basic",
		Username: "alice",
		Password: "secret",
		Mode:     "recorded",
	})
	if err != nil {
		t.Fatalf("NewPIWebAPIConnector failed: %v", err)
	}

	ctx := context.Background()
	if err := c.TestConnection(ctx); err != nil {
		t.Fatalf("TestConnection failed: %v", err)
	}
	if !strings.HasPrefix(seenAuth, "Basic ") {
		t.Fatalf("expected Basic auth header, got %q", seenAuth)
	}

	from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	to := from.Add(time.Hour)
	readings, err := c.FetchReadings(ctx, []string{"F1DP123"}, from, to)
	if err != nil {
		t.Fatalf("FetchReadings recorded failed: %v", err)
	}
	if len(readings) != 2 {
		t.Fatalf("expected 2 numeric readings, got %d", len(readings))
	}
	if readings[0].Value != 42.5 || readings[0].Quality != "Good" {
		t.Fatalf("unexpected first reading: %+v", readings[0])
	}
	if readings[1].Quality != "Questionable" {
		t.Fatalf("expected Questionable quality, got %q", readings[1].Quality)
	}
	if seenPath != "/piwebapi/streams/F1DP123/recorded" {
		t.Fatalf("unexpected recorded path: %q", seenPath)
	}

	// Bearer auth + interpolated mode
	cInterp, err := NewPIWebAPIConnector(PIWebAPIConfig{
		BaseURL:  srv.URL + "/piwebapi",
		AuthType: "bearer",
		Token:    "tok-123",
		Mode:     "interpolated",
		Interval: "15m",
	})
	if err != nil {
		t.Fatalf("NewPIWebAPIConnector interpolated failed: %v", err)
	}
	readings, err = cInterp.FetchReadings(ctx, []string{"F1DP999"}, from, to)
	if err != nil {
		t.Fatalf("FetchReadings interpolated failed: %v", err)
	}
	if len(readings) != 1 || readings[0].Value != 10.25 {
		t.Fatalf("unexpected interpolated readings: %+v", readings)
	}
	if seenAuth != "Bearer tok-123" {
		t.Fatalf("expected Bearer token, got %q", seenAuth)
	}
	if !strings.Contains(seenQuery, "interval=15m") {
		t.Fatalf("expected interval=15m in query %q", seenQuery)
	}
}

func TestPIWebAPIConfigValidationAndHTTPError(t *testing.T) {
	if _, err := NewPIWebAPIConnector(PIWebAPIConfig{}); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("expected ErrInvalidConfig for empty base_url, got %v", err)
	}
	if _, err := NewPIWebAPIConnector(PIWebAPIConfig{BaseURL: "https://pi.local", AuthType: "bearer"}); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("expected ErrInvalidConfig for missing bearer token, got %v", err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()

	c, err := NewPIWebAPIConnector(PIWebAPIConfig{BaseURL: srv.URL, AuthType: "none"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := c.TestConnection(context.Background()); err == nil {
		t.Fatal("expected error on HTTP 401")
	}
}

type mockOPCUAClient struct {
	pingErr  error
	readings []Reading
	readErr  error
	lastIDs  []string
}

func (m *mockOPCUAClient) Ping(context.Context, OPCUAConfig) error {
	return m.pingErr
}

func (m *mockOPCUAClient) ReadHistoryBatch(_ context.Context, _ OPCUAConfig, nodeIDs []string, _, _ time.Time) ([]Reading, error) {
	m.lastIDs = append([]string(nil), nodeIDs...)
	if m.readErr != nil {
		return nil, m.readErr
	}
	return m.readings, nil
}

func TestOPCUAConnector_ValidationAndBatchRead(t *testing.T) {
	if _, err := NewOPCUAConnector(OPCUAConfig{Endpoint: "http://bad"}); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("expected ErrInvalidConfig for non-opc.tcp endpoint, got %v", err)
	}
	if _, err := NewOPCUAConnector(OPCUAConfig{
		Endpoint:       "opc.tcp://plc:4840",
		SecurityPolicy: OPCUAPolicyNone,
		SecurityMode:   OPCUAModeSign,
	}); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("expected ErrInvalidConfig for policy/mode mismatch, got %v", err)
	}
	if _, err := NewOPCUAConnector(OPCUAConfig{
		Endpoint:     "opc.tcp://plc:4840",
		NodeMappings: map[string]string{"TAG1": "bad-node-id"},
	}); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("expected ErrInvalidConfig for invalid node id, got %v", err)
	}

	ts := time.Date(2026, 2, 1, 12, 0, 0, 0, time.UTC)
	mock := &mockOPCUAClient{
		readings: []Reading{
			{Tag: "ns=2;s=Plant.Flow1", Timestamp: ts, Value: 99.1, Quality: "Good"},
		},
	}

	conn, err := NewOPCUAConnectorWithClient(OPCUAConfig{
		Endpoint:       "opc.tcp://plc.local:4840",
		SecurityPolicy: OPCUAPolicyBasic256Sha256,
		SecurityMode:   OPCUAModeSignAndEncrypt,
		NodeMappings: map[string]string{
			"FLOW_01": "ns=2;s=Plant.Flow1",
		},
	}, mock)
	if err != nil {
		t.Fatalf("NewOPCUAConnectorWithClient failed: %v", err)
	}
	if conn.Name() != TypeOPCUA {
		t.Fatalf("expected %q, got %q", TypeOPCUA, conn.Name())
	}
	if err := conn.TestConnection(context.Background()); err != nil {
		t.Fatalf("TestConnection failed: %v", err)
	}

	readings, err := conn.FetchReadings(context.Background(), []string{"FLOW_01"}, ts.Add(-time.Hour), ts)
	if err != nil {
		t.Fatalf("FetchReadings failed: %v", err)
	}
	if len(mock.lastIDs) != 1 || mock.lastIDs[0] != "ns=2;s=Plant.Flow1" {
		t.Fatalf("expected mapped node id, got %v", mock.lastIDs)
	}
	if len(readings) != 1 || readings[0].Tag != "FLOW_01" || readings[0].Value != 99.1 {
		t.Fatalf("unexpected readings: %+v", readings)
	}
}

func TestSQLHistorianConnector_BuildQueryAndStubDB(t *testing.T) {
	if _, err := NewSQLHistorianConnector(SQLHistorianConfig{Dialect: "unknown"}, nil); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("expected ErrInvalidConfig for unknown dialect, got %v", err)
	}
	if _, err := NewSQLHistorianConnector(SQLHistorianConfig{Dialect: SQLDialectIgnition, TableName: "bad; DROP TABLE x"}, nil); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("expected ErrInvalidConfig for unsafe table name, got %v", err)
	}

	from := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	to := from.Add(time.Hour)

	// Ignition with dollar placeholders
	ign, err := NewSQLHistorianConnector(SQLHistorianConfig{
		Dialect:          SQLDialectIgnition,
		PlaceholderStyle: PlaceholderDollar,
	}, nil)
	if err != nil {
		t.Fatalf("ignition init failed: %v", err)
	}
	q, args, err := ign.BuildQuery([]string{"T1", "T2"}, from, to)
	if err != nil {
		t.Fatalf("BuildQuery failed: %v", err)
	}
	if !strings.Contains(q, "IN ($1, $2)") || !strings.Contains(q, "$3") || !strings.Contains(q, "$4") {
		t.Fatalf("unexpected ignition query: %s", q)
	}
	if len(args) != 4 || args[0] != "T1" || args[1] != "T2" {
		t.Fatalf("unexpected args: %v", args)
	}

	// Elipse E3 with @p placeholders
	e3, err := NewSQLHistorianConnector(SQLHistorianConfig{
		Dialect:          SQLDialectElipseE3,
		PlaceholderStyle: PlaceholderAt,
	}, nil)
	if err != nil {
		t.Fatalf("elipse_e3 init failed: %v", err)
	}
	q, args, err = e3.BuildQuery([]string{"E3_TAG"}, from, to)
	if err != nil {
		t.Fatalf("BuildQuery failed: %v", err)
	}
	if !strings.Contains(q, "IN (@p1)") || !strings.Contains(q, "@p2") || !strings.Contains(q, "@p3") {
		t.Fatalf("unexpected elipse query: %s", q)
	}
	if len(args) != 3 {
		t.Fatalf("unexpected args length: %d", len(args))
	}

	// Stub database/sql connector for TestConnection & FetchReadings
	db := sql.OpenDB(&stubSQLConnector{
		sampleTime: from.Add(10 * time.Minute),
	})
	defer db.Close()

	pims, err := NewSQLHistorianConnector(SQLHistorianConfig{
		Dialect:          SQLDialectPIMS,
		PlaceholderStyle: PlaceholderQuestion,
	}, db)
	if err != nil {
		t.Fatalf("pims init failed: %v", err)
	}
	if err := pims.TestConnection(context.Background()); err != nil {
		t.Fatalf("TestConnection failed: %v", err)
	}
	readings, err := pims.FetchReadings(context.Background(), []string{"PIMS_01"}, from, to)
	if err != nil {
		t.Fatalf("FetchReadings failed: %v", err)
	}
	if len(readings) != 1 || readings[0].Tag != "PIMS_01" || readings[0].Value != 123.45 || readings[0].Quality != "Good" {
		t.Fatalf("unexpected SQL readings: %+v", readings)
	}
}

// Minimal database/sql/driver stub for testing SQLHistorianConnector without external DB drivers.
type stubSQLConnector struct {
	sampleTime time.Time
}

func (c *stubSQLConnector) Connect(context.Context) (driver.Conn, error) {
	return &stubSQLConn{sampleTime: c.sampleTime}, nil
}
func (c *stubSQLConnector) Driver() driver.Driver { return nil }

type stubSQLConn struct {
	sampleTime time.Time
}

func (c *stubSQLConn) Prepare(string) (driver.Stmt, error) { return nil, errors.New("not implemented") }
func (c *stubSQLConn) Close() error                       { return nil }
func (c *stubSQLConn) Begin() (driver.Tx, error)          { return nil, errors.New("not implemented") }
func (c *stubSQLConn) Ping(context.Context) error         { return nil }
func (c *stubSQLConn) QueryContext(_ context.Context, _ string, _ []driver.NamedValue) (driver.Rows, error) {
	return &stubSQLRows{
		data: [][]driver.Value{
			{"PIMS_01", c.sampleTime, 123.45, "Good"},
		},
	}, nil
}

type stubSQLRows struct {
	data [][]driver.Value
	idx  int
}

func (r *stubSQLRows) Columns() []string { return []string{"tag", "ts", "val", "quality"} }
func (r *stubSQLRows) Close() error      { return nil }
func (r *stubSQLRows) Next(dest []driver.Value) error {
	if r.idx >= len(r.data) {
		return io.EOF
	}
	copy(dest, r.data[r.idx])
	r.idx++
	return nil
}
