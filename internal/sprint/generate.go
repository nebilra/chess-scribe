package sprint

import (
	"fmt"
	"math/rand"
	"strconv"
	"strings"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/board"
	"github.com/patrix/chess-scribe/internal/san"
)

const generateAttempts = 300

func quietProblem(r *rand.Rand) (Problem, bool) {
	for attempt := 0; attempt < generateAttempts; attempt++ {
		pieces := make(map[chess.Square]chess.Piece)
		used := make(map[chess.Square]bool)
		placeKings(r, pieces, used)

		pieceType := pick(r, []chess.PieceType{chess.Pawn, chess.Knight, chess.Bishop, chess.Rook, chess.Queen})
		file := r.Intn(8)
		rank := 1
		if pieceType == chess.Pawn {
			rank = 1 + r.Intn(5) // ranks 2-6
		} else {
			rank = 1 + r.Intn(6) // ranks 2-7
		}
		square := chess.NewSquare(chess.File(file), chess.Rank(rank))
		if used[square] {
			continue
		}
		pieces[square] = chess.NewPiece(pieceType, chess.White)
		used[square] = true

		pos, fen, ok := validPosition(pieces, chess.White, "")
		if !ok {
			continue
		}
		var candidates []chess.Move
		for _, move := range pos.ValidMoves() {
			m := move
			if isQuiet(pos, &m) {
				candidates = append(candidates, m)
			}
		}
		if len(candidates) == 0 {
			continue
		}
		move := candidates[r.Intn(len(candidates))]
		if problem, ok := makeProblem(pos, fen, &move, Quiet); ok {
			return problem, true
		}
	}
	return Problem{}, false
}

func captureProblem(r *rand.Rand) (Problem, bool) {
	for attempt := 0; attempt < generateAttempts; attempt++ {
		pieces := make(map[chess.Square]chess.Piece)
		used := make(map[chess.Square]bool)
		placeKings(r, pieces, used)

		pieceType := pick(r, []chess.PieceType{chess.Pawn, chess.Knight, chess.Bishop, chess.Rook, chess.Queen})
		file := r.Intn(8)
		rank := 1 + r.Intn(4) // ranks 2-5
		if pieceType != chess.Pawn {
			rank = 1 + r.Intn(6) // ranks 2-7
		}
		whiteSquare := chess.NewSquare(chess.File(file), chess.Rank(rank))
		if used[whiteSquare] {
			continue
		}
		pieces[whiteSquare] = chess.NewPiece(pieceType, chess.White)
		used[whiteSquare] = true

		base, _, ok := validPosition(pieces, chess.White, "")
		if !ok {
			continue
		}
		destination, ok := captureDestination(r, base, whiteSquare, pieceType, used)
		if !ok {
			continue
		}

		blackTypes := []chess.PieceType{chess.Pawn, chess.Knight, chess.Bishop, chess.Rook, chess.Queen}
		if destination.Rank() == chess.Rank1 || destination.Rank() == chess.Rank8 {
			blackTypes = blackTypes[1:] // no pawns on the back ranks
		}
		blackType := pick(r, blackTypes)
		pieces[destination] = chess.NewPiece(blackType, chess.Black)
		used[destination] = true

		pos, fen, ok := validPosition(pieces, chess.White, "")
		if !ok {
			continue
		}
		var candidates []chess.Move
		for _, move := range pos.ValidMoves() {
			m := move
			if !m.HasTag(chess.Capture) || m.HasTag(chess.EnPassant) {
				continue
			}
			if m.Promo() != chess.NoPieceType || givesCheck(pos, &m) {
				continue
			}
			candidates = append(candidates, m)
		}
		if len(candidates) == 0 {
			continue
		}
		move := candidates[r.Intn(len(candidates))]
		if problem, ok := makeProblem(pos, fen, &move, Captures); ok {
			return problem, true
		}
	}
	return Problem{}, false
}

// captureDestination finds an empty square the chosen piece can move to. For a
// pawn it must be a diagonal attack square, because a pawn cannot capture
// straight ahead.
func captureDestination(r *rand.Rand, pos *chess.Position, from chess.Square, pieceType chess.PieceType, used map[chess.Square]bool) (chess.Square, bool) {
	if pieceType == chess.Pawn {
		dirs := []int{-1, 1}
		r.Shuffle(len(dirs), func(i, j int) { dirs[i], dirs[j] = dirs[j], dirs[i] })
		for _, df := range dirs {
			file := int(from.File()) + df
			rank := int(from.Rank()) + 1
			if file < 0 || file > 7 || rank > 7 {
				continue
			}
			square := chess.NewSquare(chess.File(file), chess.Rank(rank))
			if !used[square] {
				return square, true
			}
		}
		return chess.NoSquare, false
	}

	var candidates []chess.Square
	for _, move := range pos.ValidMoves() {
		m := move
		if m.S1() != from || m.HasTag(chess.Capture) {
			continue
		}
		if used[m.S2()] {
			continue
		}
		candidates = append(candidates, m.S2())
	}
	if len(candidates) == 0 {
		return chess.NoSquare, false
	}
	return candidates[r.Intn(len(candidates))], true
}

func specialProblem(r *rand.Rand) (Problem, bool) {
	roll := r.Intn(100)
	var order []func(*rand.Rand) (Problem, bool)
	switch {
	case roll < 55:
		order = []func(*rand.Rand) (Problem, bool){checkProblem, promotionProblem, castlingProblem}
	case roll < 80:
		order = []func(*rand.Rand) (Problem, bool){promotionProblem, checkProblem, castlingProblem}
	default:
		order = []func(*rand.Rand) (Problem, bool){castlingProblem, checkProblem, promotionProblem}
	}
	for _, generate := range order {
		if problem, ok := generate(r); ok {
			return problem, true
		}
	}
	return Problem{}, false
}

func checkProblem(r *rand.Rand) (Problem, bool) {
	for attempt := 0; attempt < generateAttempts; attempt++ {
		pieces := make(map[chess.Square]chess.Piece)
		used := make(map[chess.Square]bool)
		placeKings(r, pieces, used)

		pieceType := pick(r, []chess.PieceType{chess.Knight, chess.Bishop, chess.Rook, chess.Queen})
		file := r.Intn(8)
		rank := 1 + r.Intn(6)
		square := chess.NewSquare(chess.File(file), chess.Rank(rank))
		if used[square] {
			continue
		}
		pieces[square] = chess.NewPiece(pieceType, chess.White)
		used[square] = true

		pos, fen, ok := validPosition(pieces, chess.White, "")
		if !ok {
			continue
		}
		var candidates []chess.Move
		for _, move := range pos.ValidMoves() {
			m := move
			if m.HasTag(chess.Capture) || m.Promo() != chess.NoPieceType {
				continue
			}
			if m.HasTag(chess.KingSideCastle) || m.HasTag(chess.QueenSideCastle) {
				continue
			}
			if givesCheck(pos, &m) {
				candidates = append(candidates, m)
			}
		}
		if len(candidates) == 0 {
			continue
		}
		move := candidates[r.Intn(len(candidates))]
		if problem, ok := makeProblem(pos, fen, &move, Special); ok {
			return problem, true
		}
	}
	return Problem{}, false
}

func castlingProblem(r *rand.Rand) (Problem, bool) {
	pieces := map[chess.Square]chess.Piece{
		chess.NewSquare(chess.FileE, chess.Rank1): chess.WhiteKing,
		chess.NewSquare(chess.FileA, chess.Rank1): chess.WhiteRook,
		chess.NewSquare(chess.FileH, chess.Rank1): chess.WhiteRook,
		chess.NewSquare(chess.FileE, chess.Rank8): chess.BlackKing,
	}
	pos, fen, ok := validPosition(pieces, chess.White, "KQ")
	if !ok {
		return Problem{}, false
	}
	var candidates []chess.Move
	for _, move := range pos.ValidMoves() {
		m := move
		if m.HasTag(chess.KingSideCastle) || m.HasTag(chess.QueenSideCastle) {
			candidates = append(candidates, m)
		}
	}
	if len(candidates) == 0 {
		return Problem{}, false
	}
	move := candidates[r.Intn(len(candidates))]
	problem, ok := makeProblem(pos, fen, &move, Special)
	return problem, ok
}

func promotionProblem(r *rand.Rand) (Problem, bool) {
	for attempt := 0; attempt < 50; attempt++ {
		file := r.Intn(8)
		pawnSquare := chess.NewSquare(chess.File(file), chess.Rank(6))
		whiteKing := chess.NewSquare(chess.FileE, chess.Rank1)
		blackKing := chess.NewSquare(chess.File(r.Intn(8)), chess.Rank(3+r.Intn(3))) // ranks 4-6
		pieces := map[chess.Square]chess.Piece{
			whiteKing:  chess.WhiteKing,
			blackKing:  chess.BlackKing,
			pawnSquare: chess.WhitePawn,
		}

		pos, fen, ok := validPosition(pieces, chess.White, "")
		if !ok {
			continue
		}
		var candidates []chess.Move
		for _, move := range pos.ValidMoves() {
			m := move
			if m.Promo() == chess.Queen {
				candidates = append(candidates, m)
			}
		}
		if len(candidates) == 0 {
			continue
		}
		move := candidates[r.Intn(len(candidates))]
		if problem, ok := makeProblem(pos, fen, &move, Special); ok {
			return problem, true
		}
	}
	return Problem{}, false
}

func disambiguationProblem(r *rand.Rand) (Problem, bool) {
	for attempt := 0; attempt < generateAttempts; attempt++ {
		pieces := disambiguationTemplate(r)
		if pieces == nil {
			continue
		}
		pos, fen, ok := validPosition(pieces, chess.White, "")
		if !ok {
			continue
		}
		var candidates []chess.Move
		for _, move := range pos.ValidMoves() {
			m := move
			sanText := (chess.AlgebraicNotation{}).Encode(pos, &m)
			if HasDisambiguation(sanText) {
				candidates = append(candidates, m)
			}
		}
		if len(candidates) == 0 {
			continue
		}
		move := candidates[r.Intn(len(candidates))]
		if problem, ok := makeProblem(pos, fen, &move, Disambiguation); ok {
			return problem, true
		}
	}
	return Problem{}, false
}

func disambiguationTemplate(r *rand.Rand) map[chess.Square]chess.Piece {
	templates := []map[chess.Square]chess.Piece{
		{
			chess.NewSquare(chess.FileE, chess.Rank1): chess.WhiteKing,
			chess.NewSquare(chess.FileE, chess.Rank8): chess.BlackKing,
			chess.NewSquare(chess.FileB, chess.Rank1): chess.WhiteKnight,
			chess.NewSquare(chess.FileF, chess.Rank3): chess.WhiteKnight,
		},
		{
			chess.NewSquare(chess.FileE, chess.Rank4): chess.WhiteKing,
			chess.NewSquare(chess.FileE, chess.Rank8): chess.BlackKing,
			chess.NewSquare(chess.FileA, chess.Rank1): chess.WhiteRook,
			chess.NewSquare(chess.FileH, chess.Rank1): chess.WhiteRook,
		},
		{
			chess.NewSquare(chess.FileA, chess.Rank1): chess.WhiteKing,
			chess.NewSquare(chess.FileG, chess.Rank8): chess.BlackKing,
			chess.NewSquare(chess.FileD, chess.Rank1): chess.WhiteQueen,
			chess.NewSquare(chess.FileH, chess.Rank5): chess.WhiteQueen,
		},
		{
			chess.NewSquare(chess.FileE, chess.Rank1): chess.WhiteKing,
			chess.NewSquare(chess.FileH, chess.Rank4): chess.BlackKing,
			chess.NewSquare(chess.FileA, chess.Rank1): chess.WhiteRook,
			chess.NewSquare(chess.FileA, chess.Rank8): chess.WhiteRook,
		},
		{
			chess.NewSquare(chess.FileE, chess.Rank1): chess.WhiteKing,
			chess.NewSquare(chess.FileE, chess.Rank8): chess.BlackKing,
			chess.NewSquare(chess.FileC, chess.Rank1): chess.WhiteBishop,
			chess.NewSquare(chess.FileC, chess.Rank3): chess.WhiteBishop,
		},
	}
	template := templates[r.Intn(len(templates))]
	horizontal := r.Intn(2) == 1
	vertical := r.Intn(2) == 1
	mirrored := make(map[chess.Square]chess.Piece, len(template))
	for square, piece := range template {
		file, rank := square.File(), square.Rank()
		if horizontal {
			file = chess.File(7 - int(file))
		}
		if vertical {
			rank = chess.Rank(7 - int(rank))
		}
		mirrored[chess.NewSquare(file, rank)] = piece
	}
	return mirrored
}

func placeKings(r *rand.Rand, pieces map[chess.Square]chess.Piece, used map[chess.Square]bool) {
	white := chess.NewSquare(chess.File(r.Intn(8)), chess.Rank(r.Intn(2)))
	black := chess.NewSquare(chess.File(r.Intn(8)), chess.Rank(6+r.Intn(2)))
	if white == black {
		black = chess.NewSquare(chess.File(r.Intn(8)), chess.Rank(7))
	}
	pieces[white] = chess.WhiteKing
	pieces[black] = chess.BlackKing
	used[white] = true
	used[black] = true
}

func pick[T any](r *rand.Rand, values []T) T {
	return values[r.Intn(len(values))]
}

func validPosition(pieces map[chess.Square]chess.Piece, turn chess.Color, castling string) (*chess.Position, string, bool) {
	if !hasBothKings(pieces) {
		return nil, "", false
	}
	fen := fenFromPieces(pieces, turn, castling)
	var pos chess.Position
	if err := pos.UnmarshalText([]byte(fen)); err != nil {
		return nil, "", false
	}
	if pos.Status() != chess.NoMethod || board.CheckStatus(&pos) != board.NoCheck {
		return nil, "", false
	}

	otherTurn := chess.Black
	if turn == chess.Black {
		otherTurn = chess.White
	}
	otherFEN := fenFromPieces(pieces, otherTurn, castling)
	var other chess.Position
	if err := other.UnmarshalText([]byte(otherFEN)); err != nil {
		return nil, "", false
	}
	if other.Status() != chess.NoMethod || board.CheckStatus(&other) != board.NoCheck {
		return nil, "", false
	}
	return &pos, fen, true
}

func hasBothKings(pieces map[chess.Square]chess.Piece) bool {
	var white, black int
	for _, piece := range pieces {
		if piece.Type() == chess.King {
			if piece.Color() == chess.White {
				white++
			} else {
				black++
			}
		}
	}
	return white == 1 && black == 1
}

func fenFromPieces(pieces map[chess.Square]chess.Piece, turn chess.Color, castling string) string {
	var b strings.Builder
	for rank := 7; rank >= 0; rank-- {
		empty := 0
		for file := 0; file < 8; file++ {
			piece := pieces[chess.NewSquare(chess.File(file), chess.Rank(rank))]
			if piece == chess.NoPiece {
				empty++
				continue
			}
			if empty > 0 {
				b.WriteString(strconv.Itoa(empty))
				empty = 0
			}
			b.WriteByte(pieceFENChar(piece))
		}
		if empty > 0 {
			b.WriteString(strconv.Itoa(empty))
		}
		if rank > 0 {
			b.WriteByte('/')
		}
	}
	turnChar := "w"
	if turn == chess.Black {
		turnChar = "b"
	}
	if castling == "" {
		castling = "-"
	}
	fmt.Fprintf(&b, " %s %s - 0 1", turnChar, castling)
	return b.String()
}

func pieceFENChar(piece chess.Piece) byte {
	var c byte
	switch piece.Type() {
	case chess.King:
		c = 'K'
	case chess.Queen:
		c = 'Q'
	case chess.Rook:
		c = 'R'
	case chess.Bishop:
		c = 'B'
	case chess.Knight:
		c = 'N'
	case chess.Pawn:
		c = 'P'
	default:
		return '.'
	}
	if piece.Color() == chess.Black {
		c += 'a' - 'A'
	}
	return c
}

func isQuiet(pos *chess.Position, move *chess.Move) bool {
	if move.HasTag(chess.Capture) || move.HasTag(chess.KingSideCastle) || move.HasTag(chess.QueenSideCastle) {
		return false
	}
	if move.Promo() != chess.NoPieceType || givesCheck(pos, move) {
		return false
	}
	return true
}

func givesCheck(pos *chess.Position, move *chess.Move) bool {
	if move.HasTag(chess.Check) {
		return true
	}
	return board.CheckStatus(pos.Update(move)) != board.NoCheck
}

func makeProblem(pos *chess.Position, fen string, move *chess.Move, stage Stage) (Problem, bool) {
	uci := (chess.UCINotation{}).Encode(pos, move)
	sanText := (chess.AlgebraicNotation{}).Encode(pos, move)
	result := san.Resolve(pos, sanText)
	if result.Outcome != san.Exact || result.Move == nil {
		return Problem{}, false
	}
	if (chess.UCINotation{}).Encode(pos, result.Move) != uci {
		return Problem{}, false
	}
	return Problem{FEN: fen, UCI: uci, SAN: sanText, Stage: stage}, true
}
