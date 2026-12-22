package storage

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/google/uuid"
	"github.com/raminfathi/railmotion/internal/domain"
	_ "modernc.org/sqlite"
)

// ScenarioRecord stores a persisted RailMotion simulation scenario and its summary KPIs.
type ScenarioRecord struct {
	ID           string                   `json:"id"`
	Name         string                   `json:"name"`
	CreatedAt    string                   `json:"created_at"`
	Train        domain.TrainConsist      `json:"train"`
	Route        domain.TrackRoute        `json:"route"`
	Environment  domain.EnvironmentConfig `json:"environment"`
	TimeSlackPct float64                  `json:"time_slack_pct"`
	Summary      domain.SimulationSummary `json:"summary"`
}

// ScenarioStore defines persistence operations for saved simulation scenarios.
type ScenarioStore interface {
	Save(rec ScenarioRecord) (ScenarioRecord, error)
	List() ([]ScenarioRecord, error)
	Delete(id string) error
	Close() error
}

// SQLiteStore implements ScenarioStore backed by Pure-Go SQLite (modernc.org/sqlite, CGO_ENABLED=0 safe).
type SQLiteStore struct {
	db *sql.DB
}

// NewSQLiteStore opens (or initializes) a SQLite database at dbPath (or ":memory:").
func NewSQLiteStore(dbPath string) (*SQLiteStore, error) {
	if dbPath == "" {
		dbPath = "./data/railmotion.db"
	}
	if dbPath != ":memory:" {
		if dir := filepath.Dir(dbPath); dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return nil, fmt.Errorf("create db directory: %w", err)
			}
		}
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open sqlite db: %w", err)
	}
	// Single writer pool avoids SQLITE_BUSY under concurrent HTTP writes
	db.SetMaxOpenConns(1)

	if dbPath != ":memory:" {
		_, _ = db.Exec(`PRAGMA journal_mode=WAL;`)
	}

	const schema = `
	CREATE TABLE IF NOT EXISTS scenarios (
		id TEXT PRIMARY KEY,
		name TEXT NOT NULL,
		created_at TEXT NOT NULL,
		train_json TEXT NOT NULL,
		route_json TEXT NOT NULL,
		env_json TEXT NOT NULL,
		time_slack_pct REAL NOT NULL,
		summary_json TEXT NOT NULL
	);
	CREATE INDEX IF NOT EXISTS idx_scenarios_created_at ON scenarios(created_at DESC);
	`
	if _, err := db.Exec(schema); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("init schema: %w", err)
	}

	return &SQLiteStore{db: db}, nil
}

// Save inserts or replaces a scenario record in SQLite.
func (s *SQLiteStore) Save(rec ScenarioRecord) (ScenarioRecord, error) {
	if rec.ID == "" {
		rec.ID = uuid.NewString()
	}
	if rec.Name == "" {
		rec.Name = fmt.Sprintf("%s @ %s", rec.Train.Name, rec.Route.Name)
	}
	if rec.CreatedAt == "" {
		rec.CreatedAt = time.Now().UTC().Format(time.RFC3339)
	}

	trainBytes, err := json.Marshal(rec.Train)
	if err != nil {
		return rec, err
	}
	routeBytes, err := json.Marshal(rec.Route)
	if err != nil {
		return rec, err
	}
	envBytes, err := json.Marshal(rec.Environment)
	if err != nil {
		return rec, err
	}
	sumBytes, err := json.Marshal(rec.Summary)
	if err != nil {
		return rec, err
	}

	_, err = s.db.Exec(`
		INSERT OR REPLACE INTO scenarios
			(id, name, created_at, train_json, route_json, env_json, time_slack_pct, summary_json)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, rec.ID, rec.Name, rec.CreatedAt, string(trainBytes), string(routeBytes), string(envBytes), rec.TimeSlackPct, string(sumBytes))
	if err != nil {
		return rec, fmt.Errorf("save scenario: %w", err)
	}
	return rec, nil
}

// List returns the most recent saved scenarios (newest first).
func (s *SQLiteStore) List() ([]ScenarioRecord, error) {
	rows, err := s.db.Query(`
		SELECT id, name, created_at, train_json, route_json, env_json, time_slack_pct, summary_json
		FROM scenarios
		ORDER BY created_at DESC
		LIMIT 100
	`)
	if err != nil {
		return nil, fmt.Errorf("list scenarios: %w", err)
	}
	defer rows.Close()

	out := make([]ScenarioRecord, 0)
	for rows.Next() {
		var rec ScenarioRecord
		var trainJSON, routeJSON, envJSON, sumJSON string
		if err := rows.Scan(&rec.ID, &rec.Name, &rec.CreatedAt, &trainJSON, &routeJSON, &envJSON, &rec.TimeSlackPct, &sumJSON); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(trainJSON), &rec.Train); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(routeJSON), &rec.Route); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(envJSON), &rec.Environment); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(sumJSON), &rec.Summary); err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

// Delete removes a scenario by ID.
func (s *SQLiteStore) Delete(id string) error {
	_, err := s.db.Exec(`DELETE FROM scenarios WHERE id = ?`, id)
	return err
}

// Close closes the underlying SQLite connection.
func (s *SQLiteStore) Close() error {
	return s.db.Close()
}
