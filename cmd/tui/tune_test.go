package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/engine"
)

type scriptedMover struct {
	moves []string
	index int
}

func (m *scriptedMover) move(pos *chess.Position) (*chess.Move, error) {
	if m.index >= len(m.moves) {
		return nil, errors.New("script exhausted")
	}
	uci := m.moves[m.index]
	m.index++
	return (chess.UCINotation{}).Decode(pos, uci)
}

func firstLegalMove(pos *chess.Position) (*chess.Move, error) {
	moves := pos.ValidMoves()
	if len(moves) == 0 {
		return nil, errors.New("no legal moves")
	}
	return &moves[0], nil
}

func TestPlayTuneGameClassifiesCheckmate(t *testing.T) {
	white := &scriptedMover{moves: []string{"f2f3", "g2g4"}}
	black := &scriptedMover{moves: []string{"e7e5", "d8h4"}}

	lost, err := playTuneGame(chess.White, white.move, black.move, 100)
	if err != nil {
		t.Fatal(err)
	}
	if lost.Outcome != tuneLoss || lost.Reason != "checkmate" || lost.Plies != 4 {
		t.Fatalf("white result = %+v, want a loss by checkmate in 4 plies", lost)
	}

	white = &scriptedMover{moves: []string{"f2f3", "g2g4"}}
	black = &scriptedMover{moves: []string{"e7e5", "d8h4"}}
	won, err := playTuneGame(chess.Black, black.move, white.move, 100)
	if err != nil {
		t.Fatal(err)
	}
	if won.Outcome != tuneWin || won.Reason != "checkmate" || won.Plies != 4 {
		t.Fatalf("black result = %+v, want a win by checkmate in 4 plies", won)
	}
	if won.LevelColor != chess.Black {
		t.Fatalf("level colour = %s, want black", won.LevelColor)
	}
}

func TestPlayTuneGameAdjudicatesAtMoveCap(t *testing.T) {
	g, err := playTuneGame(chess.White, firstLegalMove, firstLegalMove, 4)
	if err != nil {
		t.Fatal(err)
	}
	if g.Outcome != tuneDraw || !g.Adjudicated || g.Reason != "move cap" || g.Plies != 4 {
		t.Fatalf("result = %+v, want an adjudicated draw after 4 plies", g)
	}
}

func TestPlayTuneMatchAlternatesColours(t *testing.T) {
	var games []tuneGame
	stats, err := playTuneMatch(3, 4, firstLegalMove, firstLegalMove, nil, func(_, _ int, g tuneGame) {
		games = append(games, g)
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(games) != 3 {
		t.Fatalf("played %d games, want 3", len(games))
	}
	want := []chess.Color{chess.White, chess.Black, chess.White}
	for i, color := range want {
		if games[i].LevelColor != color {
			t.Errorf("game %d colour = %s, want %s", i+1, games[i].LevelColor, color)
		}
	}
	if stats.Games() != 3 || stats.Wins+stats.Losses+stats.Draws != 3 {
		t.Fatalf("stats = %+v, want three counted games", stats)
	}
}

func TestTuneStatsWinRate(t *testing.T) {
	if got := (tuneStats{}).WinRate(); got != 0 {
		t.Errorf("empty win rate = %v, want 0", got)
	}
	if got := (tuneStats{Wins: 1, Losses: 1}).WinRate(); got != 0.5 {
		t.Errorf("win rate = %v, want 0.5", got)
	}
	if got := (tuneStats{Wins: 1, Draws: 3}).WinRate(); got != 0.25 {
		t.Errorf("win rate = %v, want 0.25", got)
	}
}

func TestPrintTuneSummary(t *testing.T) {
	var out bytes.Buffer
	printTuneSummary(&out, 4, 8, tuneStats{Wins: 7, Losses: 11, Draws: 2, Adjudicated: 2})
	text := out.String()
	for _, want := range []string{
		"Tuning level 4 against reference level 8",
		"level  games  wins  losses  draws  win rate",
		"35.0%",
		"2 game(s) adjudicated as draws at the move cap.",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("summary missing %q:\n%s", want, text)
		}
	}
}

func TestRunTuneRejectsInvalidFlags(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"missing level", nil, "level must be 1 through 12"},
		{"high level", []string{"--level", "13"}, "level must be 1 through 12"},
		{"low reference", []string{"--level", "4", "--reference", "0"}, "reference must be 1 through 12"},
		{"zero games", []string{"--level", "4", "--games", "0"}, "games must be positive"},
		{"zero plies", []string{"--level", "4", "--max-plies", "0"}, "max plies must be positive"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := runTune(tc.args, &stdout, &stderr); code != 2 {
				t.Fatalf("exit code = %d, want 2", code)
			}
			if !strings.Contains(stderr.String(), tc.want) {
				t.Fatalf("stderr = %q, want %q", stderr.String(), tc.want)
			}
		})
	}
}

func TestRunTuneIntegration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping engine integration test in short mode")
	}
	if _, err := exec.LookPath(engine.DefaultPath); err != nil {
		t.Skipf("%s not found: %v", engine.DefaultPath, err)
	}

	configDir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configDir)

	var stdout, stderr bytes.Buffer
	code := runTune(
		[]string{"--level", "1", "--reference", "2", "--games", "2", "--max-plies", "20"},
		&stdout, &stderr,
	)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr %q)", code, stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{
		"game 1/2 · level 1 as White",
		"game 2/2 · level 1 as Black",
		"Tuning level 1 against reference level 2",
		"level  games  wins  losses  draws  win rate",
		"win rate",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
	if got := strings.Count(out, "game "); got != 2 {
		t.Errorf("printed %d game lines, want 2:\n%s", got, out)
	}
	if _, err := os.Stat(filepath.Join(configDir, "chess-scribe", "scribe.db")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("tune created a player database: %v", err)
	}
}
