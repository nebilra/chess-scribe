package board

import (
	"testing"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/game"
)

func TestBuildPresentationAndOrientation(t *testing.T) {
	g := game.NewStandard()
	for _, uci := range []string{"e2e4", "d7d5", "e4d5"} {
		if _, err := g.ApplyUCI(uci); err != nil {
			t.Fatalf("ApplyUCI(%s): %v", uci, err)
		}
	}
	marks := NewMarks()
	marks.HintFrom, marks.HintTo = chess.E4, chess.A4
	marks.Selected = chess.D5
	marks.Mark = chess.A8
	view := Build(g, false, marks)
	if len(view.Squares) != 64 {
		t.Fatalf("squares = %d, want 64", len(view.Squares))
	}
	if view.Marks.LastFrom != chess.E4 || view.Marks.LastTo != chess.D5 {
		t.Fatalf("auto last move = %s-%s, want e4-d5", view.Marks.LastFrom, view.Marks.LastTo)
	}
	if view.Squares[0].Square != chess.A8 || view.Squares[0].File != 0 || view.Squares[0].Rank != 7 || view.Squares[0].Dark {
		t.Fatalf("first square = %+v", view.Squares[0])
	}
	if view.Turn != chess.Black || view.Captured.ByWhite[0] != chess.Pawn || view.Material != 1 || view.MaterialLabel != "W +1" {
		t.Fatalf("view metadata = turn %v captured %+v material %d label %q", view.Turn, view.Captured, view.Material, view.MaterialLabel)
	}
	bySquare := make(map[chess.Square]Square, len(view.Squares))
	for _, sq := range view.Squares {
		bySquare[sq.Square] = sq
	}
	if sq := bySquare[chess.D5]; !sq.LastMove || !sq.Selected || sq.Overlay != OverlayLastMove {
		t.Fatalf("d5 = %+v, want last-move overlay winning over selected", sq)
	}
	if sq := bySquare[chess.E4]; !sq.LastMove || !sq.Hint || sq.Overlay != OverlayHint {
		t.Fatalf("e4 = %+v, want hint overlay winning over last move", sq)
	}
	if sq := bySquare[chess.A4]; !sq.Hint || sq.Overlay != OverlayHint {
		t.Fatalf("a4 = %+v, want hint overlay", sq)
	}
	if view.Squares[63].Square != chess.H1 || view.Squares[63].Rank != 0 || view.Squares[63].File != 7 {
		t.Fatalf("last square = %+v", view.Squares[63])
	}

	flipped := Build(g, true, NewMarks())
	if flipped.Squares[0].Square != chess.H1 || flipped.Squares[63].Square != chess.A8 {
		t.Fatalf("flipped corners = %s / %s", flipped.Squares[0].Square, flipped.Squares[63].Square)
	}
}

func TestBuildCheckWinsOverOtherHighlights(t *testing.T) {
	g, err := game.New("4k3/8/8/8/8/8/4R3/4K3 b - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	marks := NewMarks()
	marks.Mark = chess.E8
	marks.Selected = chess.E8
	marks.HintFrom = chess.E8
	view := Build(g, false, marks)
	var king Square
	for _, sq := range view.Squares {
		if sq.Square == chess.E8 {
			king = sq
		}
	}
	if !king.Check || !king.Mark || !king.Selected || !king.Hint || king.Overlay != OverlayCheck {
		t.Fatalf("checked king square = %+v", king)
	}
	if !view.InCheck || view.Check != Check {
		t.Fatalf("check state = %v inCheck=%v", view.Check, view.InCheck)
	}
}

func TestBuildNilGameAndEmptyMarks(t *testing.T) {
	if view := Build(nil, false, NewMarks()); len(view.Squares) != 0 {
		t.Fatalf("nil game built %d squares", len(view.Squares))
	}
	g := game.NewStandard()
	view := Build(g, false, NewMarks())
	for _, sq := range view.Squares {
		if sq.Mark || sq.Selected || sq.Hint || sq.LastMove || sq.Overlay != OverlayNone {
			t.Fatalf("empty marks highlighted %s: %+v", sq.Square, sq)
		}
	}
}

func TestOverlayForPrecedence(t *testing.T) {
	cases := []struct {
		check, hint, last, selected, mark bool
		want                              Overlay
	}{
		{true, true, true, true, true, OverlayCheck},
		{false, true, true, true, true, OverlayHint},
		{false, false, true, true, true, OverlayLastMove},
		{false, false, false, true, true, OverlaySelected},
		{false, false, false, false, true, OverlayMark},
		{false, false, false, false, false, OverlayNone},
	}
	for _, tc := range cases {
		if got := OverlayFor(tc.check, tc.hint, tc.last, tc.selected, tc.mark); got != tc.want {
			t.Errorf("OverlayFor(%v,%v,%v,%v,%v) = %v, want %v",
				tc.check, tc.hint, tc.last, tc.selected, tc.mark, got, tc.want)
		}
	}
	if OverlayCheck.String() != "check" || OverlayLastMove.String() != "lastMove" || OverlayNone.String() != "none" {
		t.Fatalf("overlay names = %q %q %q", OverlayCheck, OverlayLastMove, OverlayNone)
	}
}

func TestCapturedLettersAndPieceHelpers(t *testing.T) {
	captured := Captured{
		ByWhite: []chess.PieceType{chess.Queen, chess.Pawn},
		ByBlack: []chess.PieceType{chess.Knight},
	}
	if got := CapturedText(captured); got != "q p N" {
		t.Fatalf("CapturedText = %q, want q p N", got)
	}
	if got := CapturedLetters(chess.White, captured); got != "qp" {
		t.Fatalf("CapturedLetters white = %q, want qp", got)
	}
	if got := CapturedLetters(chess.Black, captured); got != "N" {
		t.Fatalf("CapturedLetters black = %q, want N", got)
	}
	if PieceLetter(chess.Knight) != "N" || PieceLetter(chess.NoPieceType) != "" {
		t.Fatalf("PieceLetter kNight/no = %q/%q", PieceLetter(chess.Knight), PieceLetter(chess.NoPieceType))
	}
	for balance, want := range map[int]string{0: "even", 3: "W +3", -2: "B +2"} {
		if got := MaterialLabel(balance); got != want {
			t.Errorf("MaterialLabel(%d) = %q, want %q", balance, got, want)
		}
	}
	if FileOf(chess.NoSquare) != -1 || RankOf(chess.NoSquare) != -1 || FileOf(chess.C3) != 2 || RankOf(chess.C3) != 2 {
		t.Fatalf("FileOf/RankOf helpers wrong")
	}
}
