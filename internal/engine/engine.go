// Package engine wraps the Stockfish UCI process. It has no UI dependencies.
package engine

import (
	"errors"
	"strconv"

	"github.com/corentings/chess/v2"
	"github.com/corentings/chess/v2/uci"
)

const (
	DefaultPath = "stockfish"
	Skill       = 2
	Depth       = 2
	Nodes       = 5000
)

type Engine struct {
	uci *uci.Engine
}

func New(path string) (*Engine, error) {
	if path == "" {
		path = DefaultPath
	}
	u, err := uci.New(path)
	if err != nil {
		return nil, err
	}
	if err := u.Run(uci.CmdUCI, uci.CmdIsReady); err != nil {
		_ = u.Close()
		return nil, err
	}
	if err := u.Run(
		uci.CmdSetOption{Name: "Skill Level", Value: strconv.Itoa(Skill)},
		uci.CmdIsReady,
		uci.CmdUCINewGame,
		uci.CmdIsReady,
	); err != nil {
		_ = u.Close()
		return nil, err
	}
	return &Engine{uci: u}, nil
}

func (e *Engine) BestMove(pos *chess.Position) (*chess.Move, error) {
	if pos == nil {
		return nil, errors.New("engine: nil position")
	}
	if err := e.uci.Run(
		uci.CmdPosition{Position: pos},
		uci.CmdGo{Depth: Depth, Nodes: Nodes},
	); err != nil {
		return nil, err
	}
	best := e.uci.SearchResults().BestMove
	if best == nil {
		return nil, errors.New("engine: no best move")
	}
	return best, nil
}

func (e *Engine) Close() error {
	return e.uci.Close()
}
