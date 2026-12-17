// Package game owns the position and move history. It has no UI or engine
// dependencies; a TUI, GUI, or bot can drive it.
package game

import (
	"errors"
	"fmt"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/san"
)

type Move struct {
	Number int
	Color  chess.Color
	SAN    string
	UCI    string
}

type Game struct {
	pos      *chess.Position
	startFEN string
	history  []Move
}

func New(fen string) (*Game, error) {
	var pos chess.Position
	if err := pos.UnmarshalText([]byte(fen)); err != nil {
		return nil, err
	}
	return &Game{pos: &pos, startFEN: pos.String()}, nil
}

func NewStandard() *Game {
	pos := chess.StartingPosition()
	return &Game{pos: pos, startFEN: pos.String()}
}

func (g *Game) Position() *chess.Position {
	return g.pos
}

// PositionSnapshot returns an independent copy of the current position for
// background engine calls; chess.Position lazily mutates internal caches when
// queried, so sharing g.pos across goroutines races with game state reads.
func (g *Game) PositionSnapshot() *chess.Position {
	var pos chess.Position
	if err := pos.UnmarshalText([]byte(g.pos.String())); err != nil {
		panic(fmt.Sprintf("game: snapshot position: %v", err))
	}
	return &pos
}

func (g *Game) FEN() string {
	return g.pos.String()
}

func (g *Game) StartFEN() string {
	return g.startFEN
}

func (g *Game) Turn() chess.Color {
	return g.pos.Turn()
}

func (g *Game) Status() chess.Method {
	return g.pos.Status()
}

func (g *Game) IsOver() bool {
	return g.Status() != chess.NoMethod
}

func (g *Game) History() []Move {
	return append([]Move(nil), g.history...)
}

func (g *Game) Resolve(typed string) san.Result {
	return san.Resolve(g.pos, typed)
}

func (g *Game) Apply(res san.Result) error {
	if res.Outcome == san.Rejected || res.Move == nil {
		return errors.New("game: cannot apply a rejected move")
	}
	_, err := g.ApplyUCI((chess.UCINotation{}).Encode(g.pos, res.Move))
	return err
}

func (g *Game) ApplyUCI(uci string) (san.Result, error) {
	for _, m := range g.pos.ValidMoves() {
		if (chess.UCINotation{}).Encode(g.pos, &m) != uci {
			continue
		}
		move := m
		sanText := (chess.AlgebraicNotation{}).Encode(g.pos, &move)
		number := (g.pos.Ply() + 1) / 2
		color := g.pos.Turn()
		g.history = append(g.history, Move{
			Number: number,
			Color:  color,
			SAN:    sanText,
			UCI:    uci,
		})
		g.pos = g.pos.Update(&move)
		return san.Result{
			Outcome:      san.Exact,
			Move:         &move,
			CanonicalSAN: sanText,
			Explanation:  "Engine move.",
		}, nil
	}
	return san.Result{}, fmt.Errorf("game: illegal move %q in %s", uci, g.pos.String())
}

func (g *Game) ApplyMove(m *chess.Move) (san.Result, error) {
	return g.ApplyUCI((chess.UCINotation{}).Encode(g.pos, m))
}

// TakeBack removes the player's last move and everything after it, returning
// the number of plies removed. The position is rebuilt from the start FEN so
// history and board state stay consistent.
func (g *Game) TakeBack(player chess.Color) (int, error) {
	last := -1
	for i := len(g.history) - 1; i >= 0; i-- {
		if g.history[i].Color == player {
			last = i
			break
		}
	}
	if last < 0 {
		return 0, errors.New("game: no player move to take back")
	}

	remaining := g.history[:last]
	fresh, err := New(g.startFEN)
	if err != nil {
		return 0, err
	}
	for _, move := range remaining {
		if _, err := fresh.ApplyUCI(move.UCI); err != nil {
			return 0, err
		}
	}

	removed := len(g.history) - last
	g.pos = fresh.pos
	g.history = fresh.history
	return removed, nil
}
