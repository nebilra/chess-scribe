package main

import (
	"bytes"
	"github.com/patrix/chess-scribe/internal/config"
	"strings"
	"testing"
)

const startFEN = "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1"

func TestRunAccepted(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"--fen", startFEN, "e4"}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr %q)", code, stderr.String())
	}
	want := "outcome: exact\nclass: -\ncanonical: e4\nexplanation: Canonical.\n"
	if stdout.String() != want {
		t.Fatalf("stdout =\n%q\nwant\n%q", stdout.String(), want)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
}

func TestRunInexact(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"--fen", startFEN, "e2e4"}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr %q)", code, stderr.String())
	}
	lines := strings.Split(strings.TrimSpace(stdout.String()), "\n")
	if len(lines) != 4 {
		t.Fatalf("got %d lines, want 4: %q", len(lines), stdout.String())
	}
	if lines[0] != "outcome: inexact" {
		t.Fatalf("outcome line = %q", lines[0])
	}
	if lines[1] != "class: long_algebraic" {
		t.Fatalf("class line = %q", lines[1])
	}
	if lines[2] != "canonical: e4" {
		t.Fatalf("canonical line = %q", lines[2])
	}
	if !strings.HasPrefix(lines[3], "explanation: ") {
		t.Fatalf("explanation line = %q", lines[3])
	}
}

func TestRunCorrected(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"--fen", startFEN, "Nf4"}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr %q)", code, stderr.String())
	}
	lines := strings.Split(strings.TrimSpace(stdout.String()), "\n")
	if len(lines) != 4 {
		t.Fatalf("got %d lines, want 4: %q", len(lines), stdout.String())
	}
	if lines[0] != "outcome: corrected" {
		t.Fatalf("outcome line = %q", lines[0])
	}
	if lines[1] != "class: fuzzy_typo" {
		t.Fatalf("class line = %q", lines[1])
	}
	if lines[2] != "canonical: Nf3" {
		t.Fatalf("canonical line = %q", lines[2])
	}
}

func TestRunRejected(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"--fen", startFEN, "hello"}, strings.NewReader(""), &stdout, &stderr)
	if code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
	want := "outcome: rejected\nclass: unknown\ncanonical: -\nexplanation: That is not standard algebraic notation.\n"
	if stdout.String() != want {
		t.Fatalf("stdout =\n%q\nwant\n%q", stdout.String(), want)
	}
}

func TestRunInvalidFEN(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"--fen", "not a fen", "e4"}, strings.NewReader(""), &stdout, &stderr)
	if code != 2 {
		t.Fatalf("exit code = %d, want 2", code)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", stdout.String())
	}
	if !strings.HasPrefix(stderr.String(), "invalid FEN:") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestRunMissingInput(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"--fen", startFEN}, strings.NewReader(""), &stdout, &stderr)
	if code != 2 {
		t.Fatalf("exit code = %d, want 2", code)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", stdout.String())
	}
	if !strings.Contains(stderr.String(), "usage:") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestRunNoArgsPrintsUsage(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run(nil, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}
	if !strings.Contains(stdout.String(), "scribe") || !strings.Contains(stdout.String(), "scribe play") {
		t.Fatalf("usage missing commands:\n%s", stdout.String())
	}
}

func TestParseMode(t *testing.T) {
	cases := map[string]bool{
		"free":        true,
		"free-play":   true,
		"score-sheet": true,
		"sheet":       true,
		"strict":      true,
		"nonsense":    false,
	}
	for value, want := range cases {
		if _, err := config.ParseMode(value); (err == nil) != want {
			t.Errorf("ParseMode(%q) err = %v, want ok=%v", value, err, want)
		}
	}
}
