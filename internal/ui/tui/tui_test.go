package tui

import (
	"bytes"
	"strings"
	"testing"

	"github.com/patrix/chess-scribe/internal/san"
	"github.com/patrix/chess-scribe/internal/session"
)

func TestAvailableFalseWithoutTerminal(t *testing.T) {
	if Available(strings.NewReader(""), &bytes.Buffer{}) {
		t.Fatal("Available reported a terminal for non-file streams")
	}
}

func TestPlayRequiresGameAndSession(t *testing.T) {
	if _, err := Play(nil, nil, PlayConfig{}); err == nil {
		t.Fatal("Play accepted a nil session and game")
	}
}

func TestVerdict(t *testing.T) {
	tests := []struct {
		res  san.Result
		want string
	}{
		{san.Result{Outcome: san.Exact, CanonicalSAN: "e4"}, "✓ e4"},
		{san.Result{Outcome: san.Inexact, CanonicalSAN: "O-O", Explanation: "write O-O"}, "✓ O-O — write O-O"},
		{san.Result{Outcome: san.Corrected, CanonicalSAN: "Nf3"}, "✓ Nf3 (corrected)"},
		{san.Result{Outcome: san.Rejected}, ""},
	}
	for _, tc := range tests {
		if got := session.Verdict(tc.res); got != tc.want {
			t.Errorf("session.Verdict(%+v) = %q, want %q", tc.res, got, tc.want)
		}
	}
}

func TestCRLF(t *testing.T) {
	if got, want := crlf("a\nb\n"), "a\r\nb\r\n"; got != want {
		t.Fatalf("crlf = %q, want %q", got, want)
	}
}
