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
	pos     *chess.Position
	history []Move
}

func New(fen string) (*Game, error) {
	var pos chess.Position
	if err := pos.UnmarshalText([]byte(fen)); err != nil {
		return nil, err
	}
	return &Game{pos: &pos}, nil
}

func NewStandard() *Game {
	return &Game{pos: chess.StartingPosition()}
}

func (g *Game) Position() *chess.Position {
	return g.pos
}

func (g *Game) FEN() string {
	return g.pos.String()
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
