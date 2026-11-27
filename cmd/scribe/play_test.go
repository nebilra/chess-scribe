package main

import (
	"bytes"
	"os/exec"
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
	code := runPlay([]string{"--engine", engine.DefaultPath}, strings.NewReader("e4\nq\n"), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr %q)", code, stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{"✓ e4", "1. e4"} {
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
