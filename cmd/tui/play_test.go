package main

import (
	"bufio"
	"bytes"
	"database/sql"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/engine"
	"github.com/patrix/chess-scribe/internal/game"
	"github.com/patrix/chess-scribe/internal/san"
)

func TestRunPlayIntegration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping engine integration test in short mode")
	}
	if _, err := exec.LookPath(engine.DefaultPath); err != nil {
		t.Skipf("%s not found: %v", engine.DefaultPath, err)
	}

	var stdout, stderr bytes.Buffer
	dbPath := filepath.Join(t.TempDir(), "test.db")
	code := runPlay([]string{"--engine", engine.DefaultPath, "--db", dbPath}, strings.NewReader("e4\nq\n"), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr %q)", code, stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{
		"✓ e4",
		"1. e4",
		"Session summary",
		"accepted moves   1",
		"exact rate       100.0%",
		"errors / 100     0.0",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("output missing %q:\n%s", want, out)
		}
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
}

func TestRunPlayLineSummaryCounts(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping engine integration test in short mode")
	}
	if _, err := exec.LookPath(engine.DefaultPath); err != nil {
		t.Skipf("%s not found: %v", engine.DefaultPath, err)
	}

	var stdout, stderr bytes.Buffer
	dbPath := filepath.Join(t.TempDir(), "test.db")
	code := runPlay(
		[]string{"--engine", engine.DefaultPath, "--db", dbPath, "--line"},
		strings.NewReader("e5\ne4\nq\n"),
		&stdout, &stderr,
	)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr %q)", code, stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{
		"✗ No legal pawn move to e5",
		"level 4",
		"accepted moves   1",
		"exact rate       100.0%",
		"errors / 100     100.0",
		"worst class      chess_error (1)",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("output missing %q:\n%s", want, out)
		}
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
}

func TestRunPlayRecordsSelectedLevel(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping engine integration test in short mode")
	}
	if _, err := exec.LookPath(engine.DefaultPath); err != nil {
		t.Skipf("%s not found: %v", engine.DefaultPath, err)
	}

	var stdout, stderr bytes.Buffer
	dbPath := filepath.Join(t.TempDir(), "test.db")
	code := runPlay(
		[]string{"--engine", engine.DefaultPath, "--db", dbPath, "--line", "--level", "1"},
		strings.NewReader("e4\nq\n"),
		&stdout,
		&stderr,
	)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr %q)", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "level 1") {
		t.Fatalf("output missing selected level:\n%s", stdout.String())
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	defer func() { _ = db.Close() }()

	var level int
	if err := db.QueryRow("SELECT level FROM session ORDER BY id DESC LIMIT 1").Scan(&level); err != nil {
		t.Fatalf("read session level: %v", err)
	}
	if level != 1 {
		t.Fatalf("session level = %d, want 1", level)
	}
}

func TestChooseAmbiguous(t *testing.T) {
	pawn := san.Result{Outcome: san.Exact, CanonicalSAN: "bxc3"}
	bishop := san.Result{Outcome: san.Inexact, Class: san.PieceLetter, CanonicalSAN: "Bxc3"}
	result := san.Result{
		Outcome:      san.Ambiguous,
		Explanation:  "Both bxc3 and Bxc3 are legal — play the b-pawn? [y/N]",
		Alternatives: []san.Result{pawn, bishop},
	}

	tests := []struct {
		answer string
		want   string
	}{
		{"y\n", "bxc3"},
		{"yes\n", "bxc3"},
		{"n\n", "Bxc3"},
		{"\n", "Bxc3"},
	}
	for _, tc := range tests {
		var out bytes.Buffer
		got, ok := chooseAmbiguous(bufio.NewScanner(strings.NewReader(tc.answer)), &out, result)
		if !ok {
			t.Fatalf("chooseAmbiguous(%q) returned no choice", tc.answer)
		}
		if got.CanonicalSAN != tc.want {
			t.Fatalf("chooseAmbiguous(%q) = %q, want %q", tc.answer, got.CanonicalSAN, tc.want)
		}
		if !strings.Contains(out.String(), "play the b-pawn?") {
			t.Fatalf("prompt = %q, want the b-pawn question", out.String())
		}
	}
}

func TestRunPlayInvalidLevel(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := runPlay([]string{"--level", "13"}, strings.NewReader(""), &stdout, &stderr)
	if code != 2 {
		t.Fatalf("exit code = %d, want 2", code)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", stdout.String())
	}
	if !strings.Contains(stderr.String(), "invalid level 13") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestWritePGNCheckmate(t *testing.T) {
	g, err := game.New("7k/6pp/8/8/8/8/8/RK6 w - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	if err := g.Apply(g.Resolve("Ra8#")); err != nil {
		t.Fatalf("apply mate: %v", err)
	}

	path := filepath.Join(t.TempDir(), "game.pgn")
	if err := writePGN(path, g, chess.White, 12, sessionResult(g, chess.White)); err != nil {
		t.Fatalf("writePGN: %v", err)
	}

	parsed := parsePGNFile(t, path)
	if parsed.Outcome() != chess.WhiteWon {
		t.Fatalf("outcome = %q, want 1-0", parsed.Outcome())
	}
	if got := parsed.GetTagPair("Result"); got != "1-0" {
		t.Fatalf("Result tag = %q, want 1-0", got)
	}
	if got := parsed.GetTagPair("Level"); got != "12" {
		t.Fatalf("Level tag = %q, want 12", got)
	}
}

func TestWritePGNAbandoned(t *testing.T) {
	g := game.NewStandard()
	if err := g.Apply(g.Resolve("e4")); err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(t.TempDir(), "game.pgn")
	if err := writePGN(path, g, chess.White, 4, "abandoned"); err != nil {
		t.Fatalf("writePGN: %v", err)
	}

	parsed := parsePGNFile(t, path)
	if parsed.Outcome() != chess.NoOutcome {
		t.Fatalf("outcome = %q, want unfinished", parsed.Outcome())
	}
	if got := parsed.GetTagPair("Result"); got != "*" {
		t.Fatalf("Result tag = %q, want *", got)
	}
	if got := parsed.GetTagPair("Termination"); got != "abandoned" {
		t.Fatalf("Termination tag = %q, want abandoned", got)
	}
	if len(parsed.Moves()) != 1 {
		t.Fatalf("moves = %d, want 1", len(parsed.Moves()))
	}
}

func TestRunPlayWritesPGN(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping engine integration test in short mode")
	}
	if _, err := exec.LookPath(engine.DefaultPath); err != nil {
		t.Skipf("%s not found: %v", engine.DefaultPath, err)
	}

	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")
	pgnPath := filepath.Join(dir, "game.pgn")
	var stdout, stderr bytes.Buffer
	code := runPlay(
		[]string{"--engine", engine.DefaultPath, "--db", dbPath, "--pgn", pgnPath, "--line", "--level", "1"},
		strings.NewReader("e4\nq\n"),
		&stdout,
		&stderr,
	)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr %q)", code, stderr.String())
	}

	parsed := parsePGNFile(t, pgnPath)
	if parsed.Outcome() != chess.NoOutcome {
		t.Fatalf("outcome = %q, want unfinished", parsed.Outcome())
	}
	if len(parsed.Moves()) != 2 {
		t.Fatalf("moves = %d, want 2", len(parsed.Moves()))
	}
	if got := parsed.GetTagPair("Level"); got != "1" {
		t.Fatalf("Level tag = %q, want 1", got)
	}
}

func parsePGNFile(t *testing.T, path string) *chess.Game {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read PGN: %v", err)
	}
	parsed := chess.NewGame()
	if err := parsed.UnmarshalText(data); err != nil {
		t.Fatalf("parse PGN: %v\n%s", err, data)
	}
	return parsed
}

func TestRunPlayLineTakeback(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping engine integration test in short mode")
	}
	if _, err := exec.LookPath(engine.DefaultPath); err != nil {
		t.Skipf("%s not found: %v", engine.DefaultPath, err)
	}

	var stdout, stderr bytes.Buffer
	dbPath := filepath.Join(t.TempDir(), "test.db")
	code := runPlay(
		[]string{"--engine", engine.DefaultPath, "--db", dbPath, "--line", "--level", "1"},
		strings.NewReader("e4\nu\nq\n"),
		&stdout,
		&stderr,
	)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr %q)", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "Takeback — 2 plies removed.") {
		t.Fatalf("output missing takeback:\n%s", stdout.String())
	}
	if !strings.Contains(stdout.String(), "accepted moves   1") {
		t.Fatalf("summary missing the original submission:\n%s", stdout.String())
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	defer func() { _ = db.Close() }()

	var count, ply int
	if err := db.QueryRow(`SELECT COUNT(*), MIN(ply) FROM takeback`).Scan(&count, &ply); err != nil {
		t.Fatalf("read takebacks: %v", err)
	}
	if count != 1 || ply != 3 {
		t.Fatalf("takebacks = %d at ply %d, want 1 at ply 3", count, ply)
	}
	var submissions int
	if err := db.QueryRow(`SELECT COUNT(*) FROM submission`).Scan(&submissions); err != nil {
		t.Fatalf("count submissions: %v", err)
	}
	if submissions != 1 {
		t.Fatalf("submissions = %d, want 1", submissions)
	}
}

func TestRunPlayTakebackWithoutMove(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping engine integration test in short mode")
	}
	if _, err := exec.LookPath(engine.DefaultPath); err != nil {
		t.Skipf("%s not found: %v", engine.DefaultPath, err)
	}

	var stdout, stderr bytes.Buffer
	dbPath := filepath.Join(t.TempDir(), "test.db")
	code := runPlay(
		[]string{"--engine", engine.DefaultPath, "--db", dbPath, "--line", "--level", "1"},
		strings.NewReader("u\nq\n"),
		&stdout,
		&stderr,
	)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr %q)", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "Nothing to take back.") {
		t.Fatalf("output missing takeback refusal:\n%s", stdout.String())
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	defer func() { _ = db.Close() }()

	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM takeback`).Scan(&count); err != nil {
		t.Fatalf("count takebacks: %v", err)
	}
	if count != 0 {
		t.Fatalf("takebacks = %d, want 0", count)
	}
}

func TestRunPlayLineHintsAndLogging(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping engine integration test in short mode")
	}
	if _, err := exec.LookPath(engine.DefaultPath); err != nil {
		t.Skipf("%s not found: %v", engine.DefaultPath, err)
	}

	var stdout, stderr bytes.Buffer
	dbPath := filepath.Join(t.TempDir(), "test.db")
	code := runPlay(
		[]string{"--engine", engine.DefaultPath, "--db", dbPath, "--line", "--level", "1"},
		strings.NewReader("?\n?\n?\n?\ne4\nq\n"),
		&stdout,
		&stderr,
	)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr %q)", code, stderr.String())
	}
	for _, want := range []string{"The piece is a ", "It starts on ", "Write ", "No more hints."} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("output missing %q:\n%s", want, stdout.String())
		}
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	defer func() { _ = db.Close() }()

	var hintLevel, submissions int
	if err := db.QueryRow(`SELECT hint_level FROM submission WHERE typed = 'e4'`).Scan(&hintLevel); err != nil {
		t.Fatalf("read hint level: %v", err)
	}
	if hintLevel != 3 {
		t.Fatalf("hint_level = %d, want 3", hintLevel)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM submission`).Scan(&submissions); err != nil {
		t.Fatalf("count submissions: %v", err)
	}
	if submissions != 1 {
		t.Fatalf("submissions = %d, want 1", submissions)
	}
}

func TestRunPlayLineHIsNormalInput(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping engine integration test in short mode")
	}
	if _, err := exec.LookPath(engine.DefaultPath); err != nil {
		t.Skipf("%s not found: %v", engine.DefaultPath, err)
	}

	var stdout, stderr bytes.Buffer
	dbPath := filepath.Join(t.TempDir(), "test.db")
	code := runPlay(
		[]string{"--engine", engine.DefaultPath, "--db", dbPath, "--line", "--level", "1"},
		strings.NewReader("h\nq\n"),
		&stdout,
		&stderr,
	)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr %q)", code, stderr.String())
	}
	if strings.Contains(stdout.String(), "The piece is a ") {
		t.Fatalf("h triggered a hint:\n%s", stdout.String())
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	defer func() { _ = db.Close() }()

	var typed string
	var hintLevel int
	if err := db.QueryRow(`SELECT typed, hint_level FROM submission`).Scan(&typed, &hintLevel); err != nil {
		t.Fatalf("read submission: %v", err)
	}
	if typed != "h" || hintLevel != 0 {
		t.Fatalf("submission = %q with hint level %d, want h/0", typed, hintLevel)
	}
}

func TestRunPlayDeclinedCorrection(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping engine integration test in short mode")
	}
	if _, err := exec.LookPath(engine.DefaultPath); err != nil {
		t.Skipf("%s not found: %v", engine.DefaultPath, err)
	}

	var stdout, stderr bytes.Buffer
	dbPath := filepath.Join(t.TempDir(), "test.db")
	code := runPlay(
		[]string{"--engine", engine.DefaultPath, "--db", dbPath, "--line"},
		strings.NewReader("Nf4\nn\nq\n"),
		&stdout, &stderr,
	)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr %q)", code, stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{
		"Did you mean Nf3? [y/N]",
		"Not played.",
		"accepted moves   0",
		"errors / 100     0.0",
		"worst class      fuzzy_typo (1)",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("output missing %q:\n%s", want, out)
		}
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
}

func TestRunPlayInvalidColour(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := runPlay([]string{"--color", "purple"}, strings.NewReader(""), &stdout, &stderr)
	if code != 2 {
		t.Fatalf("exit code = %d, want 2", code)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", stdout.String())
	}
	if !strings.Contains(stderr.String(), "invalid colour") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestRunPlayMissingEngine(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := runPlay([]string{"--engine", "/definitely/not/a/chess/engine"}, strings.NewReader(""), &stdout, &stderr)
	if code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "engine:") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestPrintFinalCheckmate(t *testing.T) {
	g, err := game.New("7k/6pp/8/8/8/8/8/RK6 w - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	if err := g.Apply(g.Resolve("Ra8#")); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	printFinal(&out, g)
	if !strings.Contains(out.String(), "White wins") {
		t.Fatalf("output = %q, want White wins", out.String())
	}
}

func TestRunPlayInvalidFEN(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := runPlay([]string{"--fen", "not a fen"}, strings.NewReader(""), &stdout, &stderr)
	if code != 2 {
		t.Fatalf("exit code = %d, want 2", code)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", stdout.String())
	}
	if !strings.Contains(stderr.String(), "invalid FEN") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestSessionResult(t *testing.T) {
	start := game.NewStandard()
	if got := sessionResult(start, chess.White); got != "abandoned" {
		t.Fatalf("start result = %q, want abandoned", got)
	}

	mate, err := game.New("7k/6pp/8/8/8/8/8/RK6 w - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	if err := mate.Apply(mate.Resolve("Ra8#")); err != nil {
		t.Fatal(err)
	}
	if got := sessionResult(mate, chess.White); got != "win" {
		t.Fatalf("white mate result = %q, want win", got)
	}
	if got := sessionResult(mate, chess.Black); got != "loss" {
		t.Fatalf("black mate result = %q, want loss", got)
	}

	stale, err := game.New("7k/5Q2/6K1/8/8/8/8/8 b - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	if got := sessionResult(stale, chess.White); got != "draw" {
		t.Fatalf("stalemate result = %q, want draw", got)
	}
}

func TestParseColor(t *testing.T) {
	tests := []struct {
		input string
		want  chess.Color
		ok    bool
	}{
		{"white", chess.White, true},
		{"W", chess.White, true},
		{"black", chess.Black, true},
		{"B", chess.Black, true},
		{"purple", chess.NoColor, false},
	}
	for _, tc := range tests {
		got, ok := parseColor(tc.input)
		if got != tc.want || ok != tc.ok {
			t.Errorf("parseColor(%q) = %v, %v; want %v, %v", tc.input, got, ok, tc.want, tc.ok)
		}
	}
}
