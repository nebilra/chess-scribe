package board

import (
	"strconv"
	"strings"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/game"
)

// Overlay names the single tint role that wins on a square. Precedence is
// owned here so every renderer picks the same highlight for the same state.
type Overlay uint8

const (
	OverlayNone Overlay = iota
	OverlayMark
	OverlaySelected
	OverlayLastMove
	OverlayHint
	OverlayCheck
)

func (o Overlay) String() string {
	switch o {
	case OverlayMark:
		return "mark"
	case OverlaySelected:
		return "selected"
	case OverlayLastMove:
		return "lastMove"
	case OverlayHint:
		return "hint"
	case OverlayCheck:
		return "check"
	default:
		return "none"
	}
}

// OverlayFor picks the visible highlight role for a square.
func OverlayFor(check, hint, lastMove, selected, mark bool) Overlay {
	switch {
	case check:
		return OverlayCheck
	case hint:
		return OverlayHint
	case lastMove:
		return OverlayLastMove
	case selected:
		return OverlaySelected
	case mark:
		return OverlayMark
	default:
		return OverlayNone
	}
}

// Marks are the UI highlights supplied to a board presentation.
type Marks struct {
	LastFrom chess.Square
	LastTo   chess.Square
	HintFrom chess.Square
	HintTo   chess.Square
	Mark     chess.Square
	Selected chess.Square
}

// NewMarks returns an empty mark set. Callers that build marks incrementally
// must start here because chess.Square's zero value is a1, not NoSquare.
func NewMarks() Marks {
	return Marks{
		LastFrom: chess.NoSquare,
		LastTo:   chess.NoSquare,
		HintFrom: chess.NoSquare,
		HintTo:   chess.NoSquare,
		Mark:     chess.NoSquare,
		Selected: chess.NoSquare,
	}
}

// Square is one square of the orientation-ordered presentation.
type Square struct {
	Square   chess.Square
	File     int // 0..7
	Rank     int // 0..7
	Piece    chess.Piece
	Dark     bool
	LastMove bool
	Hint     bool
	Mark     bool
	Selected bool
	Check    bool
	Overlay  Overlay
}

// View is the render-neutral board presentation shared by all front ends.
// Squares are in display order, top-left to bottom-right for the requested
// orientation.
type View struct {
	FEN           string
	Flipped       bool
	Turn          chess.Color
	Check         CheckState
	InCheck       bool
	King          chess.Square
	Marks         Marks
	Squares       []Square
	Captured      Captured
	Material      int
	MaterialLabel string
}

// Build derives the presentation for a game and set of marks. When no last
// move is supplied, it is taken from the game's history.
func Build(g *game.Game, flipped bool, marks Marks) View {
	if g == nil {
		return View{}
	}
	pos := g.Position()
	if (marks.LastFrom == chess.NoSquare || marks.LastFrom == 0) &&
		(marks.LastTo == chess.NoSquare || marks.LastTo == 0) {
		marks.LastFrom, marks.LastTo = LastMoveSquares(g)
	}
	if marks.HintFrom == 0 && marks.HintTo == 0 {
		marks.HintFrom, marks.HintTo = chess.NoSquare, chess.NoSquare
	}
	check := CheckStatus(pos)
	king := KingSquare(pos)
	captured := Captures(g.StartFEN(), pos)
	material := MaterialBalance(pos)
	view := View{
		FEN:           g.FEN(),
		Flipped:       flipped,
		Turn:          pos.Turn(),
		Check:         check,
		InCheck:       check != NoCheck,
		King:          king,
		Marks:         marks,
		Captured:      captured,
		Material:      material,
		MaterialLabel: MaterialLabel(material),
		Squares:       make([]Square, 0, 64),
	}
	board := pos.Board()
	for row := 0; row < 8; row++ {
		rank := 7 - row
		if flipped {
			rank = row
		}
		for col := 0; col < 8; col++ {
			file := col
			if flipped {
				file = 7 - col
			}
			square := chess.NewSquare(chess.File(file), chess.Rank(rank))
			last := square == marks.LastFrom || square == marks.LastTo
			hint := square == marks.HintFrom || square == marks.HintTo
			mark := square == marks.Mark
			selected := square == marks.Selected
			checked := square == king && check != NoCheck
			view.Squares = append(view.Squares, Square{
				Square:   square,
				File:     file,
				Rank:     rank,
				Piece:    board.Piece(square),
				Dark:     (file+rank)%2 == 0,
				LastMove: last,
				Hint:     hint,
				Mark:     mark,
				Selected: selected,
				Check:    checked,
				Overlay:  OverlayFor(checked, hint, last, selected, mark),
			})
		}
	}
	return view
}

// LastMoveSquares extracts the from/to squares of the final move in history.
func LastMoveSquares(g *game.Game) (chess.Square, chess.Square) {
	if g == nil {
		return chess.NoSquare, chess.NoSquare
	}
	history := g.History()
	if len(history) == 0 {
		return chess.NoSquare, chess.NoSquare
	}
	uci := history[len(history)-1].UCI
	if len(uci) < 4 {
		return chess.NoSquare, chess.NoSquare
	}
	return chess.SquareFromString(uci[:2]), chess.SquareFromString(uci[2:4])
}

// PieceLetter returns the uppercase SAN piece letter.
func PieceLetter(pieceType chess.PieceType) string {
	switch pieceType {
	case chess.Pawn:
		return "P"
	case chess.Knight:
		return "N"
	case chess.Bishop:
		return "B"
	case chess.Rook:
		return "R"
	case chess.Queen:
		return "Q"
	case chess.King:
		return "K"
	}
	return ""
}

// MaterialLabel formats the material balance for display.
func MaterialLabel(balance int) string {
	switch {
	case balance > 0:
		return "W +" + strconv.Itoa(balance)
	case balance < 0:
		return "B +" + strconv.Itoa(-balance)
	default:
		return "even"
	}
}

// CapturedLetters formats the pieces captured by one side as a compact strip.
func CapturedLetters(color chess.Color, captured Captured) string {
	types := captured.ByWhite
	if color == chess.Black {
		types = captured.ByBlack
	}
	var b strings.Builder
	for _, pieceType := range types {
		letter := PieceLetter(pieceType)
		if color == chess.White {
			letter = strings.ToLower(letter)
		}
		b.WriteString(letter)
	}
	return b.String()
}

// CapturedText formats all captured pieces in display order.
func CapturedText(captured Captured) string {
	var parts []string
	for _, pieceType := range captured.ByWhite {
		parts = append(parts, strings.ToLower(PieceLetter(pieceType)))
	}
	for _, pieceType := range captured.ByBlack {
		parts = append(parts, PieceLetter(pieceType))
	}
	return strings.Join(parts, " ")
}

// FileOf returns a square's file index, or -1 for NoSquare.
func FileOf(square chess.Square) int {
	if square == chess.NoSquare || square > chess.H8 {
		return -1
	}
	return int(square.File())
}

// RankOf returns a square's rank index, or -1 for NoSquare.
func RankOf(square chess.Square) int {
	if square == chess.NoSquare || square > chess.H8 {
		return -1
	}
	return int(square.Rank())
}
