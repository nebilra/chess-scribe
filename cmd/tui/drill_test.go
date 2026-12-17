package main

import (
	"bytes"
	"database/sql"
	"math/rand"
	"path/filepath"
	"strings"
	"testing"

	"github.com/patrix/chess-scribe/internal/drill"
	"github.com/patrix/chess-scribe/internal/san"
	"github.com/patrix/chess-scribe/internal/store"
)

func TestRunDrillCoordinate(t *testing.T) {
	generated, err := drill.Generate(drill.Coordinate, rand.New(rand.NewSource(1)), 1, nil)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	target := generated[0].Square.String()

	var stdout, stderr bytes.Buffer
	dbPath := filepath.Join(t.TempDir(), "drills.db")
	code := runDrill(
		[]string{"--type", "coordinate", "--count", "1", "--seed", "1", "--db", dbPath},
		strings.NewReader(target+"\n"),
		&stdout, &stderr,
	)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr %q)", code, stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{
		"Drill 1/1 · coordinate",
		"✓ " + target,
		"Drill summary",
		"drills           1",
		"exact            1",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("output missing %q:\n%s", want, out)
		}
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
}

func TestRunDrillCoordinateHint(t *testing.T) {
	generated, err := drill.Generate(drill.Coordinate, rand.New(rand.NewSource(1)), 1, nil)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	target := generated[0].Square

	var stdout, stderr bytes.Buffer
	dbPath := filepath.Join(t.TempDir(), "drills.db")
	code := runDrill(
		[]string{"--type", "coordinate", "--count", "1", "--seed", "1", "--db", dbPath},
		strings.NewReader("?\n"+target.String()+"\n"),
		&stdout, &stderr,
	)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr %q)", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "The file is "+target.File().String()+".") {
		t.Fatalf("output missing file hint:\n%s", stdout.String())
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	defer func() { _ = db.Close() }()

	var hintLevel, submissions int
	if err := db.QueryRow(`SELECT hint_level FROM submission`).Scan(&hintLevel); err != nil {
		t.Fatalf("read hint level: %v", err)
	}
	if hintLevel != 1 {
		t.Fatalf("hint_level = %d, want 1", hintLevel)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM submission`).Scan(&submissions); err != nil {
		t.Fatalf("count submissions: %v", err)
	}
	if submissions != 1 {
		t.Fatalf("submissions = %d, want 1", submissions)
	}
}

func TestRunDrillMoveHint(t *testing.T) {
	generated, err := drill.Generate(drill.Transcribe, rand.New(rand.NewSource(2)), 1, nil)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	target := generated[0].SAN

	var stdout, stderr bytes.Buffer
	dbPath := filepath.Join(t.TempDir(), "drills.db")
	code := runDrill(
		[]string{"--type", "transcribe", "--count", "1", "--seed", "2", "--db", dbPath},
		strings.NewReader("?\n?\n"+target+"\n"),
		&stdout, &stderr,
	)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr %q)", code, stderr.String())
	}
	for _, want := range []string{"The piece is a ", "It starts on "} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("output missing %q:\n%s", want, stdout.String())
		}
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	defer func() { _ = db.Close() }()

	var hintLevel int
	if err := db.QueryRow(`SELECT hint_level FROM submission`).Scan(&hintLevel); err != nil {
		t.Fatalf("read hint level: %v", err)
	}
	if hintLevel != 2 {
		t.Fatalf("hint_level = %d, want 2", hintLevel)
	}
}

func TestRunDrillErrorReplayWithoutErrors(t *testing.T) {
	var stdout, stderr bytes.Buffer
	dbPath := filepath.Join(t.TempDir(), "drills.db")
	code := runDrill(
		[]string{"--type", "error-replay", "--db", dbPath},
		strings.NewReader(""),
		&stdout, &stderr,
	)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr %q)", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "No replayable errors yet") {
		t.Fatalf("stdout = %q", stdout.String())
	}
}

func TestRunDrillTranscribe(t *testing.T) {
	generated, err := drill.Generate(drill.Transcribe, rand.New(rand.NewSource(2)), 1, nil)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	target := generated[0].SAN

	var stdout, stderr bytes.Buffer
	dbPath := filepath.Join(t.TempDir(), "drills.db")
	code := runDrill(
		[]string{"--type", "transcribe", "--count", "1", "--seed", "2", "--db", dbPath},
		strings.NewReader(target+"\n"),
		&stdout, &stderr,
	)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr %q)", code, stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{"Drill 1/1 · transcribe", "✓ " + target, "exact            1"} {
		if !strings.Contains(out, want) {
			t.Fatalf("output missing %q:\n%s", want, out)
		}
	}
}

func TestRunDrillErrorReplay(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "errors.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	sessionID, err := st.StartSession(store.Session{
		Mode:        "play",
		PlayerColor: "white",
		Level:       2,
		StartFEN:    "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1",
	})
	if err != nil {
		t.Fatalf("StartSession: %v", err)
	}
	if err := st.Record(sessionID, store.Submission{
		Ply:        1,
		FENBefore:  "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1",
		Typed:      "e5",
		Outcome:    san.Rejected,
		ErrorClass: san.ChessError,
	}); err != nil {
		t.Fatalf("Record rejected: %v", err)
	}
	if err := st.Record(sessionID, store.Submission{
		Ply:          1,
		FENBefore:    "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1",
		Typed:        "e4",
		ResolvedUCI:  "e2e4",
		CanonicalSAN: "e4",
		Outcome:      san.Exact,
	}); err != nil {
		t.Fatalf("Record accepted: %v", err)
	}
	if err := st.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	var stdout, stderr bytes.Buffer
	code := runDrill(
		[]string{"--type", "error-replay", "--count", "1", "--db", dbPath},
		strings.NewReader("e4\n"),
		&stdout, &stderr,
	)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr %q)", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "✓ e4") {
		t.Fatalf("stdout = %q", stdout.String())
	}
}

func TestRunProgressEmpty(t *testing.T) {
	var stdout, stderr bytes.Buffer
	dbPath := filepath.Join(t.TempDir(), "progress.db")
	code := runProgress([]string{"--db", dbPath}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr %q)", code, stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{"Notation — last 30 days", "games completed   0"} {
		if !strings.Contains(out, want) {
			t.Fatalf("output missing %q:\n%s", want, out)
		}
	}
}

func TestRunDrillInvalidType(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := runDrill([]string{"--type", "puzzles"}, strings.NewReader(""), &stdout, &stderr)
	if code != 2 {
		t.Fatalf("exit code = %d, want 2", code)
	}
	if !strings.Contains(stderr.String(), "invalid drill type") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}
