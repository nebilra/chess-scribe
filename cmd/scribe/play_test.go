package main

import (
	"bytes"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/engine"
	"github.com/patrix/chess-scribe/internal/game"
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
