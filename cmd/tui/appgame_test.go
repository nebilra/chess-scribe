package main

import (
	"testing"

	"github.com/patrix/chess-scribe/internal/ui/tui"
)

func TestLevelCoach(t *testing.T) {
	tests := []struct {
		name     string
		outcome  tui.PlayOutcome
		settings tui.GameSettings
		level    int
		coach    string
	}{
		{
			name: "clean score sheet win",
			outcome: tui.PlayOutcome{
				Result: "win",
				Stats:  tui.GameStats{Accepted: 8, Exact: 8, Strikes: 0},
			},
			settings: tui.GameSettings{Mode: tui.ModeScoreSheet, Level: 5},
			level:    6,
			coach:    "Clean sheet. Ready for level 6.",
		},
		{
			name: "error blocks the move",
			outcome: tui.PlayOutcome{
				Result: "win",
				Stats:  tui.GameStats{Accepted: 8, Exact: 7, Errors: 1, Strikes: 1},
			},
			settings: tui.GameSettings{Mode: tui.ModeScoreSheet, Level: 5},
			coach:    "",
		},
		{
			name: "short game is not enough",
			outcome: tui.PlayOutcome{
				Result: "win",
				Stats:  tui.GameStats{Accepted: 3, Exact: 3},
			},
			settings: tui.GameSettings{Mode: tui.ModeFreePlay, Level: 5},
			coach:    "",
		},
		{
			name: "top level has nowhere to go",
			outcome: tui.PlayOutcome{
				Result: "win",
				Stats:  tui.GameStats{Accepted: 10, Exact: 10},
			},
			settings: tui.GameSettings{Mode: tui.ModeFreePlay, Level: 12},
			coach:    "",
		},
		{
			name: "free play clean win",
			outcome: tui.PlayOutcome{
				Result: "win",
				Stats:  tui.GameStats{Accepted: 10, Exact: 10},
			},
			settings: tui.GameSettings{Mode: tui.ModeFreePlay, Level: 5},
			level:    6,
			coach:    "Ready for level 6.",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			level, coach := levelCoach(tc.outcome, tc.settings)
			if level != tc.level || coach != tc.coach {
				t.Fatalf("levelCoach = (%d, %q), want (%d, %q)", level, coach, tc.level, tc.coach)
			}
		})
	}
}
