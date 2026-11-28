package engine

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/corentings/chess/v2"
)

func TestLevelProfiles(t *testing.T) {
	for level := LevelMin; level <= LevelMax; level++ {
		p, ok := ProfileForLevel(level)
		if !ok {
			t.Fatalf("ProfileForLevel(%d) not found", level)
		}
		if p.Level != level {
			t.Errorf("profile %d has Level %d", level, p.Level)
		}
		if p.Skill < 0 || p.Skill > 20 {
			t.Errorf("level %d has Skill %d, want 0-20", level, p.Skill)
		}
		if level <= 6 && (p.Depth == 0 || p.Nodes == 0) {
			t.Errorf("level %d needs depth and node caps, got depth %d nodes %d", level, p.Depth, p.Nodes)
		}
		if level >= 7 && level <= 8 && p.Depth == 0 {
			t.Errorf("level %d needs a depth cap", level)
		}
		if level >= 9 && (!p.LimitStrength || p.Elo < 1320 || p.Elo > 2000 || p.MoveTime <= 0) {
			t.Errorf("level %d has invalid strength limit: %+v", level, p)
		}
	}
}

func TestDefaultProfileMatchesFixedStrength(t *testing.T) {
	p, ok := ProfileForLevel(DefaultLevel)
	if !ok {
		t.Fatalf("default level %d not found", DefaultLevel)
	}
	want := Profile{Level: 4, Skill: 2, Depth: 2, Nodes: 5000}
	if p != want {
		t.Fatalf("default profile = %+v, want %+v", p, want)
	}
}

func TestProfileForLevelRejectsOutOfRange(t *testing.T) {
	for _, level := range []int{0, -1, LevelMax + 1} {
		if _, ok := ProfileForLevel(level); ok {
			t.Errorf("ProfileForLevel(%d) accepted an out-of-range level", level)
		}
	}
}

func TestNewRejectsInvalidLevel(t *testing.T) {
	_, err := New(DefaultPath, 0)
	if err == nil || !strings.Contains(err.Error(), "level") {
		t.Fatalf("New with level 0 returned %v, want a level error", err)
	}
}

func TestBestMove(t *testing.T) {
	testBestMove(t, DefaultLevel)
}

func TestBestMoveLowLevel(t *testing.T) {
	testBestMove(t, LevelMin)
}

func testBestMove(t *testing.T, level int) {
	t.Helper()
	if testing.Short() {
		t.Skip("skipping engine integration test in short mode")
	}
	if _, err := exec.LookPath(DefaultPath); err != nil {
		t.Skipf("%s not found: %v", DefaultPath, err)
	}

	eng, err := New(DefaultPath, level)
	if err != nil {
		t.Fatalf("New(level %d): %v", level, err)
	}
	defer func() { _ = eng.Close() }()

	pos := chess.StartingPosition()
	move, err := eng.BestMove(pos)
	if err != nil {
		t.Fatalf("BestMove at level %d: %v", level, err)
	}
	if move == nil {
		t.Fatalf("BestMove at level %d returned nil", level)
	}
	uci := (chess.UCINotation{}).Encode(pos, move)
	legal := false
	for _, candidate := range pos.ValidMoves() {
		if (chess.UCINotation{}).Encode(pos, &candidate) == uci {
			legal = true
			break
		}
	}
	if !legal {
		t.Fatalf("engine at level %d returned illegal move %s", level, uci)
	}
	t.Logf("stockfish level %d played %s", level, uci)
}

func TestNewMissingEngine(t *testing.T) {
	if _, err := New("/definitely/not/a/chess/engine", DefaultLevel); err == nil {
		t.Fatal("New accepted a missing engine path")
	}
}
