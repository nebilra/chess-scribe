package hint

import (
	"testing"

	"github.com/corentings/chess/v2"
)

func TestMoveHints(t *testing.T) {
	pos := chess.StartingPosition()
	move, err := (chess.UCINotation{}).Decode(pos, "g1f3")
	if err != nil {
		t.Fatal(err)
	}
	san := (chess.AlgebraicNotation{}).Encode(pos, move)

	want := []string{
		"The piece is a knight.",
		"It starts on g1.",
		"Write Nf3.",
	}
	for level, wantText := range want {
		got, ok := Move(pos, move, san, level+1)
		if !ok || got != wantText {
			t.Errorf("level %d = %q, want %q", level+1, got, wantText)
		}
	}
}

func TestMoveHintsRejectInvalidInput(t *testing.T) {
	pos := chess.StartingPosition()
	move, err := (chess.UCINotation{}).Decode(pos, "e2e4")
	if err != nil {
		t.Fatal(err)
	}
	for _, level := range []int{0, Levels + 1} {
		if _, ok := Move(pos, move, "e4", level); ok {
			t.Errorf("Move accepted level %d", level)
		}
	}
	if _, ok := Move(nil, move, "e4", 1); ok {
		t.Error("Move accepted a nil position")
	}
	if _, ok := Move(pos, nil, "e4", 1); ok {
		t.Error("Move accepted a nil move")
	}
}

func TestSquareHints(t *testing.T) {
	square := chess.E4
	want := []string{
		"The file is e.",
		"The rank is 4.",
		"The square is e4.",
	}
	for level, wantText := range want {
		got, ok := Square(square, level+1)
		if !ok || got != wantText {
			t.Errorf("level %d = %q, want %q", level+1, got, wantText)
		}
	}
	for _, level := range []int{0, Levels + 1} {
		if _, ok := Square(square, level); ok {
			t.Errorf("Square accepted level %d", level)
		}
	}
}
