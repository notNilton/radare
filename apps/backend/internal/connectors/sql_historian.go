package connectors

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// Supported SQL historian dialects and placeholder styles.
const (
	SQLDialectIgnition = "ignition"
	SQLDialectElipseE3 = "elipse_e3"
	SQLDialectPIMS     = "pims"
	SQLDialectCustom   = "custom"

	PlaceholderDollar   = "dollar"   // $1, $2, ...
	PlaceholderQuestion = "question" // ?, ?, ...
	PlaceholderAt       = "at"       // @p1, @p2, ...

	sqlDefaultTimeout = 30
)

var safeSQLIdentifier = regexp.MustCompile(`^[a-zA-Z0-9_.]+$`)

var presetDialectTemplates = map[string]struct {
	table    string
	template string
}{
	SQLDialectIgnition: {
		table:    "sqlth_data",
		template: "SELECT tagname, t_stamp, COALESCE(floatvalue, CAST(intvalue AS DOUBLE PRECISION)) AS value, CAST(dataintegrity AS VARCHAR(32)) AS quality FROM {{TABLE}} WHERE tagname IN ({{TAGS}}) AND t_stamp >= {{FROM}} AND t_stamp <= {{TO}} ORDER BY t_stamp ASC",
	},
	SQLDialectElipseE3: {
		table:    "E3Historian",
		template: "SELECT TagName, E3TimeStamp, FieldValue, CAST(Quality AS VARCHAR(32)) FROM {{TABLE}} WHERE TagName IN ({{TAGS}}) AND E3TimeStamp >= {{FROM}} AND E3TimeStamp <= {{TO}} ORDER BY E3TimeStamp ASC",
	},
	SQLDialectPIMS: {
		table:    "pims_history",
		template: "SELECT tag_name, sample_time, value, quality FROM {{TABLE}} WHERE tag_name IN ({{TAGS}}) AND sample_time >= {{FROM}} AND sample_time <= {{TO}} ORDER BY sample_time ASC",
	},
}

// SQLDB abstracts *sql.DB so callers and tests can inject any database/sql compatible handle.
type SQLDB interface {
	PingContext(ctx context.Context) error
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// SQLHistorianConfig defines connection and query template settings for SQL/ODBC historians.
type SQLHistorianConfig struct {
	Dialect          string `json:"dialect"`                     // ignition, elipse_e3, pims, custom
	DriverName       string `json:"driver_name,omitempty"`       // e.g. pgx, odbc, sqlserver
	DSN              string `json:"dsn,omitempty"`               // connection string when opening via sql.Open
	TableName        string `json:"table_name,omitempty"`        // optional override for preset dialects
	QueryTemplate    string `json:"query_template,omitempty"`    // required when dialect == "custom"
	PlaceholderStyle string `json:"placeholder_style,omitempty"` // dollar (default), question, at
	TimeoutSeconds   int    `json:"timeout_seconds,omitempty"`
}

// Validate checks dialect, table name safety, placeholder style, and template requirements.
func (c *SQLHistorianConfig) Validate() error {
	dialect := strings.ToLower(strings.TrimSpace(c.Dialect))
	switch dialect {
	case SQLDialectIgnition, SQLDialectElipseE3, SQLDialectPIMS:
	case SQLDialectCustom:
		if strings.TrimSpace(c.QueryTemplate) == "" {
			return fmt.Errorf("%w: query_template is required for custom dialect", ErrInvalidConfig)
		}
	default:
		return fmt.Errorf("%w: unsupported sql dialect %q", ErrInvalidConfig, c.Dialect)
	}

	if c.TableName != "" && !safeSQLIdentifier.MatchString(c.TableName) {
		return fmt.Errorf("%w: invalid table_name %q", ErrInvalidConfig, c.TableName)
	}

	switch strings.ToLower(strings.TrimSpace(c.PlaceholderStyle)) {
	case "", PlaceholderDollar, PlaceholderQuestion, PlaceholderAt:
	default:
		return fmt.Errorf("%w: unsupported placeholder_style %q", ErrInvalidConfig, c.PlaceholderStyle)
	}

	return nil
}

// SQLHistorianConnector implements HistorianConnector for Ignition, Elipse E3, PIMS, and custom SQL historians.
type SQLHistorianConnector struct {
	cfg SQLHistorianConfig
	db  SQLDB
}

func init() {
	Register(TypeSQLHistorian, func(raw json.RawMessage) (HistorianConnector, error) {
		var cfg SQLHistorianConfig
		if err := json.Unmarshal(raw, &cfg); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalidConfig, err)
		}
		return NewSQLHistorianConnector(cfg, nil)
	})
}

// NewSQLHistorianConnector validates cfg and binds an optional SQLDB handle.
// If db is nil and cfg.DriverName/cfg.DSN are provided, it opens a handle with sql.Open.
func NewSQLHistorianConnector(cfg SQLHistorianConfig, db SQLDB) (*SQLHistorianConnector, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	cfg.Dialect = strings.ToLower(strings.TrimSpace(cfg.Dialect))
	if cfg.PlaceholderStyle == "" {
		cfg.PlaceholderStyle = PlaceholderDollar
	} else {
		cfg.PlaceholderStyle = strings.ToLower(strings.TrimSpace(cfg.PlaceholderStyle))
	}
	if cfg.TimeoutSeconds <= 0 {
		cfg.TimeoutSeconds = sqlDefaultTimeout
	}

	if db == nil && cfg.DriverName != "" && cfg.DSN != "" {
		opened, err := sql.Open(cfg.DriverName, cfg.DSN)
		if err != nil {
			return nil, fmt.Errorf("sql_historian open failed: %w", err)
		}
		db = opened
	}

	return &SQLHistorianConnector{cfg: cfg, db: db}, nil
}

// Name returns "sql_historian".
func (c *SQLHistorianConnector) Name() string {
	return TypeSQLHistorian
}

// TestConnection pings the underlying SQL database.
func (c *SQLHistorianConnector) TestConnection(ctx context.Context) error {
	if c.db == nil {
		return fmt.Errorf("sql_historian database handle is not configured")
	}
	pingCtx, cancel := context.WithTimeout(ctx, time.Duration(c.cfg.TimeoutSeconds)*time.Second)
	defer cancel()
	if err := c.db.PingContext(pingCtx); err != nil {
		return fmt.Errorf("sql_historian ping failed: %w", err)
	}
	return nil
}

// BuildQuery compiles the configured template into a parameterized SQL statement and argument slice.
func (c *SQLHistorianConnector) BuildQuery(tags []string, from, to time.Time) (string, []any, error) {
	if len(tags) == 0 {
		return "", nil, fmt.Errorf("at least one tag is required")
	}

	tmpl := c.cfg.QueryTemplate
	table := c.cfg.TableName
	if preset, ok := presetDialectTemplates[c.cfg.Dialect]; ok {
		if tmpl == "" {
			tmpl = preset.template
		}
		if table == "" {
			table = preset.table
		}
	}

	query := strings.ReplaceAll(tmpl, "{{TABLE}}", table)

	// Walk placeholders in order of appearance so positional args ($1, @p1, ?) match template order.
	type tokenKind int
	const (
		tokTags tokenKind = iota + 1
		tokFrom
		tokTo
	)

	var out strings.Builder
	var args []any
	argIdx := 1

	nextPlaceholder := func() string {
		var p string
		switch c.cfg.PlaceholderStyle {
		case PlaceholderQuestion:
			p = "?"
		case PlaceholderAt:
			p = fmt.Sprintf("@p%d", argIdx)
		default:
			p = fmt.Sprintf("$%d", argIdx)
		}
		argIdx++
		return p
	}

	rest := query
	for len(rest) > 0 {
		idxTags := strings.Index(rest, "{{TAGS}}")
		idxFrom := strings.Index(rest, "{{FROM}}")
		idxTo := strings.Index(rest, "{{TO}}")

		minIdx := -1
		var kind tokenKind
		var tokLen int

		check := func(idx int, k tokenKind, l int) {
			if idx >= 0 && (minIdx == -1 || idx < minIdx) {
				minIdx = idx
				kind = k
				tokLen = l
			}
		}
		check(idxTags, tokTags, len("{{TAGS}}"))
		check(idxFrom, tokFrom, len("{{FROM}}"))
		check(idxTo, tokTo, len("{{TO}}"))

		if minIdx == -1 {
			out.WriteString(rest)
			break
		}

		out.WriteString(rest[:minIdx])
		switch kind {
		case tokTags:
			phs := make([]string, len(tags))
			for i, t := range tags {
				phs[i] = nextPlaceholder()
				args = append(args, t)
			}
			out.WriteString(strings.Join(phs, ", "))
		case tokFrom:
			out.WriteString(nextPlaceholder())
			args = append(args, from.UTC())
		case tokTo:
			out.WriteString(nextPlaceholder())
			args = append(args, to.UTC())
		}
		rest = rest[minIdx+tokLen:]
	}

	return out.String(), args, nil
}

// FetchReadings executes the parameterized historian query and scans rows into Reading values.
func (c *SQLHistorianConnector) FetchReadings(ctx context.Context, tags []string, from, to time.Time) ([]Reading, error) {
	if to.Before(from) {
		return nil, fmt.Errorf("invalid time range: to (%s) is before from (%s)", to, from)
	}
	if len(tags) == 0 {
		return []Reading{}, nil
	}
	if c.db == nil {
		return nil, fmt.Errorf("sql_historian database handle is not configured")
	}

	query, args, err := c.BuildQuery(tags, from, to)
	if err != nil {
		return nil, err
	}

	queryCtx, cancel := context.WithTimeout(ctx, time.Duration(c.cfg.TimeoutSeconds)*time.Second)
	defer cancel()

	rows, err := c.db.QueryContext(queryCtx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("sql_historian query failed: %w", err)
	}
	defer rows.Close()

	var readings []Reading
	for rows.Next() {
		var r Reading
		var quality sql.NullString
		if err := rows.Scan(&r.Tag, &r.Timestamp, &r.Value, &quality); err != nil {
			return nil, fmt.Errorf("sql_historian scan failed: %w", err)
		}
		if quality.Valid {
			r.Quality = quality.String
		} else {
			r.Quality = "Good"
		}
		readings = append(readings, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sql_historian rows error: %w", err)
	}
	return readings, nil
}
