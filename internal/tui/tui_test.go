package tui

import (
	"bytes"
	"strings"
	"testing"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/san"
)

func TestAvailableFalseWithoutTerminal(t *testing.T) {
	if Available(strings.NewReader(""), &bytes.Buffer{}) {
		t.Fatal("Available reported a terminal for non-file streams")
	}
}

func TestPlayRequiresGameAndInput(t *testing.T) {
	if _, err := Play(nil, nil, nil, chess.White, 4, nil, nil, nil, false); err == nil {
		t.Fatal("Play accepted a nil game and input")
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
		if got := verdict(tc.res); got != tc.want {
			t.Errorf("verdict(%+v) = %q, want %q", tc.res, got, tc.want)
		}
	}
}

func TestCRLF(t *testing.T) {
	if got, want := crlf("a\nb\n"), "a\r\nb\r\n"; got != want {
		t.Fatalf("crlf = %q, want %q", got, want)
	}
}
