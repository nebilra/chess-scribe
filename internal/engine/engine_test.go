package engine

import (
	"os/exec"
	"testing"

	"github.com/corentings/chess/v2"
)

func TestBestMove(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping engine integration test in short mode")
	}
	if _, err := exec.LookPath(DefaultPath); err != nil {
		t.Skipf("%s not found: %v", DefaultPath, err)
	}

	eng, err := New(DefaultPath)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer func() { _ = eng.Close() }()

	pos := chess.StartingPosition()
	move, err := eng.BestMove(pos)
	if err != nil {
		t.Fatalf("BestMove: %v", err)
	}
	if move == nil {
		t.Fatal("BestMove returned nil")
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
		t.Fatalf("engine returned illegal move %s", uci)
	}
	t.Logf("stockfish played %s", uci)
}

func TestNewMissingEngine(t *testing.T) {
	if _, err := New("/definitely/not/a/chess/engine"); err == nil {
		t.Fatal("New accepted a missing engine path")
	}
}
