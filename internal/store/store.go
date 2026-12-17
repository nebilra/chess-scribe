// Package store persists sessions and submitted moves in SQLite.
package store

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"github.com/patrix/chess-scribe/internal/san"
)

const (
	schemaSession = `CREATE TABLE IF NOT EXISTS session (
		id           INTEGER PRIMARY KEY,
		mode         TEXT NOT NULL CHECK (mode IN ('play','drill')),
		started_at   TEXT NOT NULL,
		ended_at     TEXT,
		player_color TEXT,
		level        INTEGER,
		start_fen    TEXT NOT NULL,
		result       TEXT,
		drill_type   TEXT,
		variant      TEXT,
		strikes      INTEGER NOT NULL DEFAULT 0
	)`

	schemaSubmission = `CREATE TABLE IF NOT EXISTS submission (
		id            INTEGER PRIMARY KEY,
		session_id    INTEGER NOT NULL REFERENCES session(id),
		ply           INTEGER NOT NULL,
		fen_before    TEXT NOT NULL,
		typed         TEXT NOT NULL,
		normalized    TEXT,
		resolved_uci  TEXT,
		canonical_san TEXT,
		outcome       TEXT NOT NULL,
		error_class   TEXT,
		keystrokes    INTEGER NOT NULL DEFAULT 0,
		backspaces    INTEGER NOT NULL DEFAULT 0,
		ms_first_key  INTEGER,
		ms_total      INTEGER,
		hint_level    INTEGER NOT NULL DEFAULT 0,
		created_at    TEXT NOT NULL
	)`

	schemaIndex = `CREATE INDEX IF NOT EXISTS submission_session ON submission(session_id, ply)`

	schemaTakeback = `CREATE TABLE IF NOT EXISTS takeback (
		id         INTEGER PRIMARY KEY,
		session_id INTEGER NOT NULL REFERENCES session(id),
		ply        INTEGER NOT NULL,
		created_at TEXT NOT NULL
	)`

	schemaTakebackIndex = `CREATE INDEX IF NOT EXISTS takeback_session ON takeback(session_id)`

	schemaSprintRun = `CREATE TABLE IF NOT EXISTS sprint_run (
		id               INTEGER PRIMARY KEY,
		started_at       TEXT NOT NULL,
		duration_seconds INTEGER NOT NULL,
		score            INTEGER NOT NULL,
		exact            INTEGER NOT NULL,
		misses           INTEGER NOT NULL,
		best_streak      INTEGER NOT NULL,
		daily_date       TEXT
	)`

	schemaSprintIndex = `CREATE INDEX IF NOT EXISTS sprint_run_score ON sprint_run(score DESC, exact DESC, started_at)`

	schemaDailyIndex = `CREATE UNIQUE INDEX IF NOT EXISTS sprint_run_daily ON sprint_run(daily_date) WHERE daily_date IS NOT NULL`

	schemaSetting = `CREATE TABLE IF NOT EXISTS setting (
		key   TEXT PRIMARY KEY,
		value TEXT NOT NULL
	)`
)

type Store struct {
	db   *sql.DB
	path string
}

type queryer interface {
	QueryRow(query string, args ...any) *sql.Row
	Query(query string, args ...any) (*sql.Rows, error)
}

type execer interface {
	Exec(query string, args ...any) (sql.Result, error)
}

type Session struct {
	Mode        string
	PlayerColor string
	Level       int
	StartFEN    string
	DrillType   string
	Variant     string
}

type Submission struct {
	Ply          int
	FENBefore    string
	Typed        string
	Normalized   string
	ResolvedUCI  string
	CanonicalSAN string
	Outcome      san.Outcome
	ErrorClass   san.ErrorClass
	Keystrokes   int
	Backspaces   int
	MSFirstKey   int
	MSTotal      int
	HintLevel    int
}

type ClassCount struct {
	Class san.ErrorClass
	Count int
}

type Summary struct {
	Accepted int
	Exact    int
	Errors   int
	Classes  []ClassCount
}

func (s Summary) ExactRate() float64 {
	if s.Accepted == 0 {
		return 0
	}
	return float64(s.Exact) / float64(s.Accepted)
}

func (s Summary) ErrorsPer100() float64 {
	if s.Accepted == 0 {
		return 0
	}
	return float64(s.Errors) / float64(s.Accepted) * 100
}

func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "chess-scribe", "scribe.db"), nil
}

func Open(path string) (*Store, error) {
	if path == "" {
		return nil, errors.New("store: empty database path")
	}
	if path != ":memory:" && !strings.HasPrefix(path, "file:") {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return nil, fmt.Errorf("store: create database directory: %w", err)
		}
	}

	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("store: open database: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	if _, err := db.Exec("PRAGMA foreign_keys = ON"); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("store: enable foreign keys: %w", err)
	}
	if _, err := db.Exec("PRAGMA busy_timeout = 5000"); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("store: set busy timeout: %w", err)
	}
	if err := migrate(db); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("store: ping database: %w", err)
	}
	return &Store{db: db, path: path}, nil
}

func migrate(db *sql.DB) error {
	for _, stmt := range []string{
		schemaSession, schemaSubmission, schemaIndex, schemaTakeback, schemaTakebackIndex,
		schemaSprintRun, schemaSprintIndex, schemaSetting,
	} {
		if _, err := db.Exec(stmt); err != nil {
			return fmt.Errorf("store: migrate: %w", err)
		}
	}
	if err := ensureColumn(db, "session", "drill_type", "TEXT"); err != nil {
		return err
	}
	if err := ensureColumn(db, "session", "variant", "TEXT"); err != nil {
		return err
	}
	if err := ensureColumn(db, "session", "strikes", "INTEGER NOT NULL DEFAULT 0"); err != nil {
		return err
	}
	if err := ensureColumn(db, "sprint_run", "daily_date", "TEXT"); err != nil {
		return err
	}
	if _, err := db.Exec(schemaDailyIndex); err != nil {
		return fmt.Errorf("store: migrate daily index: %w", err)
	}
	return nil
}

func ensureColumn(db *sql.DB, table, column, columnType string) error {
	rows, err := db.Query("PRAGMA table_info(" + table + ")")
	if err != nil {
		return fmt.Errorf("store: inspect %s: %w", table, err)
	}
	defer rows.Close()
	for rows.Next() {
		var cid, notNull, primaryKey int
		var name, columnType string
		var defaultValue sql.NullString
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &primaryKey); err != nil {
			return fmt.Errorf("store: scan %s: %w", table, err)
		}
		if name == column {
			return nil
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("store: iterate %s: %w", table, err)
	}
	if _, err := db.Exec("ALTER TABLE " + table + " ADD COLUMN " + column + " " + columnType); err != nil {
		return fmt.Errorf("store: add %s.%s: %w", table, column, err)
	}
	return nil
}

func (s *Store) Path() string {
	return s.path
}

func (s *Store) Close() error {
	return s.db.Close()
}

// Setting returns a stored preference value, or an empty string when the key
// has never been set.
func (s *Store) Setting(key string) (string, error) {
	var value string
	err := s.db.QueryRow(`SELECT value FROM setting WHERE key = ?`, key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("store: read setting %s: %w", key, err)
	}
	return value, nil
}

// SetSetting stores or replaces one preference value.
func (s *Store) SetSetting(key, value string) error {
	if key == "" {
		return errors.New("store: empty setting key")
	}
	if _, err := s.db.Exec(
		`INSERT INTO setting (key, value) VALUES (?, ?)
		 ON CONFLICT(key) DO UPDATE SET value = excluded.value`,
		key, value,
	); err != nil {
		return fmt.Errorf("store: write setting %s: %w", key, err)
	}
	return nil
}

func (s *Store) StartSession(session Session) (int64, error) {
	result, err := s.db.Exec(
		`INSERT INTO session (mode, started_at, player_color, level, start_fen, drill_type, variant) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		session.Mode, now(), nullIfEmpty(session.PlayerColor), nullIfZero(session.Level), session.StartFEN,
		nullIfEmpty(session.DrillType), nullIfEmpty(session.Variant),
	)
	if err != nil {
		return 0, fmt.Errorf("store: start session: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("store: session id: %w", err)
	}
	return id, nil
}

func (s *Store) EndSession(sessionID int64, result string) error {
	return s.EndGame(sessionID, result, 0)
}

// EndGame closes a game session and stores its strike count for clean-sheet
// records. Non-game sessions use EndSession.
func (s *Store) EndGame(sessionID int64, result string, strikes int) error {
	if _, err := s.db.Exec(
		`UPDATE session SET ended_at = ?, result = ?, strikes = ? WHERE id = ?`,
		now(), nullIfEmpty(result), strikes, sessionID,
	); err != nil {
		return fmt.Errorf("store: end session: %w", err)
	}
	return nil
}

func (s *Store) Record(sessionID int64, sub Submission) error {
	if sub.Outcome == "" {
		return errors.New("store: empty outcome")
	}
	if _, err := s.db.Exec(
		`INSERT INTO submission (
			session_id, ply, fen_before, typed, normalized, resolved_uci, canonical_san,
			outcome, error_class, keystrokes, backspaces, ms_first_key, ms_total, hint_level, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		sessionID, sub.Ply, sub.FENBefore, sub.Typed, nullIfEmpty(sub.Normalized),
		nullIfEmpty(sub.ResolvedUCI), nullIfEmpty(sub.CanonicalSAN),
		string(sub.Outcome), nullIfEmpty(string(sub.ErrorClass)),
		sub.Keystrokes, sub.Backspaces, nullIfZero(sub.MSFirstKey), sub.MSTotal,
		sub.HintLevel, now(),
	); err != nil {
		return fmt.Errorf("store: record submission: %w", err)
	}
	return nil
}

// RecordTakeback stores a takeback event without touching the submission log.
func (s *Store) RecordTakeback(sessionID int64, ply int) error {
	if _, err := s.db.Exec(
		`INSERT INTO takeback (session_id, ply, created_at) VALUES (?, ?, ?)`,
		sessionID, ply, now(),
	); err != nil {
		return fmt.Errorf("store: record takeback: %w", err)
	}
	return nil
}

func (s *Store) Summary(sessionID int64) (Summary, error) {
	return summaryOf(s.db, sessionID)
}

func summaryOf(q queryer, sessionID int64) (Summary, error) {
	var summary Summary
	if err := q.QueryRow(
		`SELECT COUNT(*) FROM submission WHERE session_id = ? AND resolved_uci IS NOT NULL`,
		sessionID,
	).Scan(&summary.Accepted); err != nil {
		return Summary{}, fmt.Errorf("store: count accepted: %w", err)
	}
	if err := q.QueryRow(
		`SELECT COUNT(*) FROM submission WHERE session_id = ? AND outcome = 'exact'`,
		sessionID,
	).Scan(&summary.Exact); err != nil {
		return Summary{}, fmt.Errorf("store: count exact: %w", err)
	}
	if err := q.QueryRow(
		`SELECT COUNT(*) FROM submission WHERE session_id = ? AND outcome <> 'exact'`,
		sessionID,
	).Scan(&summary.Errors); err != nil {
		return Summary{}, fmt.Errorf("store: count errors: %w", err)
	}

	rows, err := q.Query(
		`SELECT error_class, COUNT(*) FROM submission
		 WHERE session_id = ? AND outcome <> 'exact' AND error_class IS NOT NULL
		 GROUP BY error_class ORDER BY COUNT(*) DESC, error_class`,
		sessionID,
	)
	if err != nil {
		return Summary{}, fmt.Errorf("store: query classes: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var class string
		var count int
		if err := rows.Scan(&class, &count); err != nil {
			return Summary{}, fmt.Errorf("store: scan class: %w", err)
		}
		summary.Classes = append(summary.Classes, ClassCount{Class: san.ErrorClass(class), Count: count})
	}
	if err := rows.Err(); err != nil {
		return Summary{}, fmt.Errorf("store: iterate classes: %w", err)
	}
	return summary, nil
}

// SprintRun is one completed 60-second notation sprint.
type SprintRun struct {
	ID         int64
	StartedAt  time.Time
	Duration   int
	Score      int
	Exact      int
	Misses     int
	BestStreak int
	DailyDate  string
}

// RecordSprint stores a completed sprint and returns it with its id and start
// time filled in.
func (s *Store) RecordSprint(run SprintRun) (SprintRun, error) {
	return recordSprint(s.db, run)
}

func recordSprint(e execer, run SprintRun) (SprintRun, error) {
	if run.Duration <= 0 {
		return SprintRun{}, errors.New("store: sprint duration must be positive")
	}
	if run.StartedAt.IsZero() {
		run.StartedAt = time.Now().UTC()
	}
	result, err := e.Exec(
		`INSERT INTO sprint_run (started_at, duration_seconds, score, exact, misses, best_streak, daily_date)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		run.StartedAt.UTC().Format(time.RFC3339Nano), run.Duration, run.Score, run.Exact, run.Misses,
		run.BestStreak, nullIfEmpty(run.DailyDate),
	)
	if err != nil {
		return SprintRun{}, fmt.Errorf("store: record sprint: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return SprintRun{}, fmt.Errorf("store: sprint id: %w", err)
	}
	run.ID = id
	return run, nil
}

// SprintTop returns the best sprint runs, highest score first.
func (s *Store) SprintTop(limit int) ([]SprintRun, error) {
	if limit <= 0 {
		limit = 5
	}
	rows, err := s.db.Query(
		`SELECT id, started_at, duration_seconds, score, exact, misses, best_streak
		 FROM sprint_run
		 WHERE daily_date IS NULL
		 ORDER BY score DESC, exact DESC, started_at ASC, id ASC
		 LIMIT ?`,
		limit,
	)
	if err != nil {
		return nil, fmt.Errorf("store: query sprints: %w", err)
	}
	defer rows.Close()

	var runs []SprintRun
	for rows.Next() {
		var run SprintRun
		var startedAt string
		if err := rows.Scan(&run.ID, &startedAt, &run.Duration, &run.Score, &run.Exact, &run.Misses, &run.BestStreak); err != nil {
			return nil, fmt.Errorf("store: scan sprint: %w", err)
		}
		if parsed, err := time.Parse(time.RFC3339Nano, startedAt); err == nil {
			run.StartedAt = parsed
		}
		runs = append(runs, run)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate sprints: %w", err)
	}
	return runs, nil
}

// SprintBest returns the highest recorded sprint score, or zero.
func (s *Store) SprintBest() (int, error) {
	var score int
	if err := s.db.QueryRow(`SELECT COALESCE(MAX(score), 0) FROM sprint_run WHERE daily_date IS NULL`).Scan(&score); err != nil {
		return 0, fmt.Errorf("store: sprint best: %w", err)
	}
	return score, nil
}

func now() string {
	return time.Now().UTC().Format(time.RFC3339Nano)
}

func nullIfEmpty(value string) any {
	if value == "" {
		return nil
	}
	return value
}

func nullIfZero(value int) any {
	if value == 0 {
		return nil
	}
	return value
}
