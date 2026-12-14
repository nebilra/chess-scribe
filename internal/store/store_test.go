package store

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/patrix/chess-scribe/internal/san"
)

func testSession(t *testing.T, st *Store) int64 {
	t.Helper()
	id, err := st.StartSession(Session{
		Mode:        "play",
		PlayerColor: "white",
		Level:       2,
		StartFEN:    "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1",
	})
	if err != nil {
		t.Fatalf("StartSession: %v", err)
	}
	return id
}

func record(t *testing.T, st *Store, sessionID int64, outcome san.Outcome, class san.ErrorClass, resolved, canonical string) {
	t.Helper()
	err := st.Record(sessionID, Submission{
		Ply:          1,
		FENBefore:    "fen",
		Typed:        "typed",
		Normalized:   "normalized",
		ResolvedUCI:  resolved,
		CanonicalSAN: canonical,
		Outcome:      outcome,
		ErrorClass:   class,
		Keystrokes:   3,
		Backspaces:   1,
		MSFirstKey:   120,
		MSTotal:      800,
	})
	if err != nil {
		t.Fatalf("Record: %v", err)
	}
}

func TestSummary(t *testing.T) {
	path := filepath.Join(t.TempDir(), "scribe.db")
	st, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = st.Close() }()

	sessionID := testSession(t, st)
	record(t, st, sessionID, san.Exact, "", "e2e4", "e4")
	record(t, st, sessionID, san.Inexact, san.LongAlgebraic, "e2e4", "e4")
	record(t, st, sessionID, san.Rejected, san.ChessError, "", "")
	record(t, st, sessionID, san.Corrected, san.FuzzyTypo, "g1f3", "Nf3")
	record(t, st, sessionID, san.Rejected, san.DisambiguationMissing, "", "")
	record(t, st, sessionID, san.Exact, "", "b1c3", "Nc3")

	summary, err := st.Summary(sessionID)
	if err != nil {
		t.Fatalf("Summary: %v", err)
	}
	if summary.Accepted != 4 {
		t.Errorf("Accepted = %d, want 4", summary.Accepted)
	}
	if summary.Exact != 2 {
		t.Errorf("Exact = %d, want 2", summary.Exact)
	}
	if summary.Errors != 4 {
		t.Errorf("Errors = %d, want 4", summary.Errors)
	}
	if summary.ExactRate() != 0.5 {
		t.Errorf("ExactRate = %v, want 0.5", summary.ExactRate())
	}
	if summary.ErrorsPer100() != 100 {
		t.Errorf("ErrorsPer100 = %v, want 100", summary.ErrorsPer100())
	}

	wantClasses := []ClassCount{
		{Class: san.ChessError, Count: 1},
		{Class: san.DisambiguationMissing, Count: 1},
		{Class: san.FuzzyTypo, Count: 1},
		{Class: san.LongAlgebraic, Count: 1},
	}
	if len(summary.Classes) != len(wantClasses) {
		t.Fatalf("Classes = %+v, want %+v", summary.Classes, wantClasses)
	}
	for i := range wantClasses {
		if summary.Classes[i] != wantClasses[i] {
			t.Errorf("Classes[%d] = %+v, want %+v", i, summary.Classes[i], wantClasses[i])
		}
	}

	if err := st.EndSession(sessionID, "win"); err != nil {
		t.Fatalf("EndSession: %v", err)
	}
	var result, ended sql.NullString
	if err := st.db.QueryRow(`SELECT result, ended_at FROM session WHERE id = ?`, sessionID).Scan(&result, &ended); err != nil {
		t.Fatalf("query session: %v", err)
	}
	if !result.Valid || result.String != "win" {
		t.Errorf("result = %+v, want win", result)
	}
	if !ended.Valid || ended.String == "" {
		t.Errorf("ended_at = %+v, want a timestamp", ended)
	}

	if err := st.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	reopened, err := Open(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer func() { _ = reopened.Close() }()
	persisted, err := reopened.Summary(sessionID)
	if err != nil {
		t.Fatalf("Summary after reopen: %v", err)
	}
	if persisted.Accepted != 4 || persisted.Exact != 2 || persisted.Errors != 4 {
		t.Fatalf("persisted summary = %+v", persisted)
	}
}

func TestEmptySummary(t *testing.T) {
	path := filepath.Join(t.TempDir(), "scribe.db")
	st, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = st.Close() }()

	sessionID := testSession(t, st)
	summary, err := st.Summary(sessionID)
	if err != nil {
		t.Fatalf("Summary: %v", err)
	}
	if summary.Accepted != 0 || summary.Exact != 0 || summary.Errors != 0 {
		t.Fatalf("summary = %+v, want zeroes", summary)
	}
	if summary.ExactRate() != 0 || summary.ErrorsPer100() != 0 {
		t.Fatalf("rates = %v/%v, want zeroes", summary.ExactRate(), summary.ErrorsPer100())
	}
	if len(summary.Classes) != 0 {
		t.Fatalf("Classes = %+v, want empty", summary.Classes)
	}
}

func TestOpenRejectsEmptyPath(t *testing.T) {
	if _, err := Open(""); err == nil {
		t.Fatal("Open accepted an empty path")
	}
}

func TestStartSessionRejectsInvalidMode(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "scribe.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = st.Close() }()
	if _, err := st.StartSession(Session{Mode: "analysis", StartFEN: "fen"}); err == nil {
		t.Fatal("StartSession accepted an invalid mode")
	}
}

func TestRecordRejectsEmptyOutcome(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "scribe.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = st.Close() }()
	sessionID := testSession(t, st)
	if err := st.Record(sessionID, Submission{Outcome: ""}); err == nil {
		t.Fatal("Record accepted an empty outcome")
	}
}

func TestRecordNullability(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "scribe.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = st.Close() }()
	sessionID := testSession(t, st)

	if err := st.Record(sessionID, Submission{
		Ply:          1,
		FENBefore:    "fen",
		Typed:        "exact",
		Outcome:      san.Exact,
		ResolvedUCI:  "e2e4",
		CanonicalSAN: "e4",
	}); err != nil {
		t.Fatalf("Record exact: %v", err)
	}
	if err := st.Record(sessionID, Submission{
		Ply:        1,
		FENBefore:  "fen",
		Typed:      "rejected",
		Outcome:    san.Rejected,
		ErrorClass: san.ChessError,
	}); err != nil {
		t.Fatalf("Record rejected: %v", err)
	}

	var class, resolved, canonical sql.NullString
	if err := st.db.QueryRow(
		`SELECT error_class, resolved_uci, canonical_san FROM submission WHERE typed = 'exact'`,
	).Scan(&class, &resolved, &canonical); err != nil {
		t.Fatalf("query exact: %v", err)
	}
	if class.Valid {
		t.Errorf("exact class = %+v, want NULL", class)
	}
	if !resolved.Valid || !canonical.Valid {
		t.Errorf("exact resolved/canonical = %+v/%+v, want values", resolved, canonical)
	}

	if err := st.db.QueryRow(
		`SELECT error_class, resolved_uci, canonical_san FROM submission WHERE typed = 'rejected'`,
	).Scan(&class, &resolved, &canonical); err != nil {
		t.Fatalf("query rejected: %v", err)
	}
	if !class.Valid || class.String != string(san.ChessError) {
		t.Errorf("rejected class = %+v, want chess_error", class)
	}
	if resolved.Valid || canonical.Valid {
		t.Errorf("rejected resolved/canonical = %+v/%+v, want NULL", resolved, canonical)
	}
}

func TestRecordTakebackDoesNotAffectSummary(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "scribe.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = st.Close() }()

	sessionID := testSession(t, st)
	record(t, st, sessionID, san.Exact, "", "e2e4", "e4")

	if err := st.RecordTakeback(sessionID, 2); err != nil {
		t.Fatalf("RecordTakeback: %v", err)
	}

	summary, err := st.Summary(sessionID)
	if err != nil {
		t.Fatalf("Summary after takeback: %v", err)
	}
	if summary.Accepted != 1 || summary.Exact != 1 || summary.Errors != 0 || len(summary.Classes) != 0 {
		t.Fatalf("summary = %+v, want the single accepted move only", summary)
	}

	var sessionIDRead, ply int
	var createdAt string
	if err := st.db.QueryRow(`SELECT session_id, ply, created_at FROM takeback`).Scan(&sessionIDRead, &ply, &createdAt); err != nil {
		t.Fatalf("query takeback: %v", err)
	}
	if sessionIDRead != int(sessionID) || ply != 2 || createdAt == "" {
		t.Fatalf("takeback row = %d/%d/%q", sessionIDRead, ply, createdAt)
	}
}

func TestMigrationAddsTakebackTable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	st, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	sessionID := testSession(t, st)
	record(t, st, sessionID, san.Exact, "", "e2e4", "e4")
	if _, err := st.db.Exec(`DROP TABLE takeback`); err != nil {
		t.Fatalf("drop takeback: %v", err)
	}
	if err := st.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	reopened, err := Open(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer func() { _ = reopened.Close() }()

	summary, err := reopened.Summary(sessionID)
	if err != nil {
		t.Fatalf("Summary: %v", err)
	}
	if summary.Accepted != 1 || summary.Exact != 1 {
		t.Fatalf("summary = %+v, want the existing submission", summary)
	}
	if err := reopened.RecordTakeback(sessionID, 3); err != nil {
		t.Fatalf("RecordTakeback after migration: %v", err)
	}
}

func TestDefaultPath(t *testing.T) {
	path, err := DefaultPath()
	if err != nil {
		t.Fatalf("DefaultPath: %v", err)
	}
	if path == "" {
		t.Fatal("DefaultPath returned an empty path")
	}
}

func TestMigrationAddsDrillType(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	if _, err := db.Exec(`CREATE TABLE session (
		id           INTEGER PRIMARY KEY,
		mode         TEXT NOT NULL CHECK (mode IN ('play','drill')),
		started_at   TEXT NOT NULL,
		ended_at     TEXT,
		player_color TEXT,
		level        INTEGER,
		start_fen    TEXT NOT NULL,
		result       TEXT
	)`); err != nil {
		t.Fatalf("create old session: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close old db: %v", err)
	}

	st, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = st.Close() }()

	rows, err := st.db.Query(`PRAGMA table_info(session)`)
	if err != nil {
		t.Fatalf("table_info: %v", err)
	}
	defer rows.Close()
	found := false
	for rows.Next() {
		var cid, notNull, primaryKey int
		var name, columnType string
		var defaultValue sql.NullString
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &primaryKey); err != nil {
			t.Fatalf("scan: %v", err)
		}
		if name == "drill_type" {
			found = true
		}
	}
	if !found {
		t.Fatal("drill_type column was not added")
	}
}

func TestSessionVariant(t *testing.T) {
	path := filepath.Join(t.TempDir(), "scribe.db")
	st, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = st.Close() }()

	id, err := st.StartSession(Session{
		Mode:     "play",
		Variant:  "score-sheet",
		Level:    4,
		StartFEN: "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1",
	})
	if err != nil {
		t.Fatalf("StartSession: %v", err)
	}
	var variant sql.NullString
	if err := st.db.QueryRow(`SELECT variant FROM session WHERE id = ?`, id).Scan(&variant); err != nil {
		t.Fatalf("query variant: %v", err)
	}
	if !variant.Valid || variant.String != "score-sheet" {
		t.Fatalf("variant = %+v, want score-sheet", variant)
	}
}

func TestSprintRuns(t *testing.T) {
	path := filepath.Join(t.TempDir(), "scribe.db")
	st, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = st.Close() }()

	at := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	runs := []SprintRun{
		{StartedAt: at, Duration: 60, Score: 1200, Exact: 12, Misses: 2, BestStreak: 5},
		{StartedAt: at.Add(time.Minute), Duration: 60, Score: 2400, Exact: 20, Misses: 1, BestStreak: 9},
		{StartedAt: at.Add(2 * time.Minute), Duration: 60, Score: 2400, Exact: 22, Misses: 0, BestStreak: 11},
		{StartedAt: at.Add(3 * time.Minute), Duration: 60, Score: 800, Exact: 8, Misses: 3, BestStreak: 2},
	}
	for i, run := range runs {
		recorded, err := st.RecordSprint(run)
		if err != nil {
			t.Fatalf("RecordSprint %d: %v", i, err)
		}
		if recorded.ID == 0 {
			t.Fatalf("RecordSprint %d returned no id", i)
		}
	}

	top, err := st.SprintTop(3)
	if err != nil {
		t.Fatalf("SprintTop: %v", err)
	}
	if len(top) != 3 {
		t.Fatalf("SprintTop returned %d runs, want 3", len(top))
	}
	if top[0].Score != 2400 || top[0].Exact != 22 {
		t.Fatalf("top run = %+v, want score 2400 with 22 exact", top[0])
	}
	if top[1].Score != 2400 || top[1].Exact != 20 {
		t.Fatalf("second run = %+v, want score 2400 with 20 exact", top[1])
	}
	best, err := st.SprintBest()
	if err != nil {
		t.Fatalf("SprintBest: %v", err)
	}
	if best != 2400 {
		t.Fatalf("SprintBest = %d, want 2400", best)
	}
	if _, err := st.RecordSprint(SprintRun{Duration: 0}); err == nil {
		t.Fatal("RecordSprint accepted a zero duration")
	}
}

func TestMigrateLegacyGameColumns(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	stmts := []string{
		`CREATE TABLE session (
			id INTEGER PRIMARY KEY,
			mode TEXT NOT NULL CHECK (mode IN ('play','drill')),
			started_at TEXT NOT NULL,
			ended_at TEXT,
			player_color TEXT,
			level INTEGER,
			start_fen TEXT NOT NULL,
			result TEXT
		)`,
		`CREATE TABLE sprint_run (
			id INTEGER PRIMARY KEY,
			started_at TEXT NOT NULL,
			duration_seconds INTEGER NOT NULL,
			score INTEGER NOT NULL,
			exact INTEGER NOT NULL,
			misses INTEGER NOT NULL,
			best_streak INTEGER NOT NULL
		)`,
	}
	for _, stmt := range stmts {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("legacy schema: %v", err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close legacy: %v", err)
	}

	st, err := Open(path)
	if err != nil {
		t.Fatalf("Open legacy: %v", err)
	}
	defer func() { _ = st.Close() }()

	id, err := st.StartSession(Session{
		Mode:     "play",
		Variant:  "score-sheet",
		StartFEN: "fen",
	})
	if err != nil {
		t.Fatalf("StartSession: %v", err)
	}
	if err := st.EndGame(id, "win", 0); err != nil {
		t.Fatalf("EndGame: %v", err)
	}
	if _, err := st.RecordSprint(SprintRun{
		StartedAt: time.Now(),
		Duration:  60,
		Score:     100,
		Exact:     1,
		DailyDate: "2026-12-14",
	}); err != nil {
		t.Fatalf("RecordSprint daily: %v", err)
	}
	if run, err := st.DailyRun("2026-12-14"); err != nil || run == nil {
		t.Fatalf("DailyRun = %+v, %v", run, err)
	}
}
