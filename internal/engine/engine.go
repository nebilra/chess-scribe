// Package engine wraps the Stockfish UCI process. It has no UI dependencies.
package engine

import (
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/corentings/chess/v2"
	"github.com/corentings/chess/v2/uci"
)

const (
	DefaultPath  = "stockfish"
	DefaultLevel = 4
	LevelMin     = 1
	LevelMax     = 12
)

// Profile is one rung of the level ladder. Levels without depth or node caps
// use a move time so the engine always finishes its search.
type Profile struct {
	Level         int
	Skill         int
	Depth         int
	Nodes         int
	MoveTime      time.Duration
	LimitStrength bool
	Elo           int
}

// levelProfiles is the calibrated ladder from TUNING.md.
var levelProfiles = [...]Profile{
	{Level: 1, Skill: 0, Depth: 1, Nodes: 2000},
	{Level: 2, Skill: 0, Depth: 1, Nodes: 2000},
	{Level: 3, Skill: 2, Depth: 1, Nodes: 5000},
	{Level: 4, Skill: 2, Depth: 2, Nodes: 5000},
	{Level: 5, Skill: 3, Depth: 2, Nodes: 20000},
	{Level: 6, Skill: 4, Depth: 3, Nodes: 20000},
	{Level: 7, Skill: 5, Depth: 4},
	{Level: 8, Skill: 7, Depth: 4},
	{Level: 9, Skill: 20, MoveTime: time.Second, LimitStrength: true, Elo: 1800},
	{Level: 10, Skill: 20, MoveTime: time.Second, LimitStrength: true, Elo: 1900},
	{Level: 11, Skill: 20, MoveTime: time.Second, LimitStrength: true, Elo: 1950},
	{Level: 12, Skill: 20, MoveTime: time.Second, LimitStrength: true, Elo: 2000},
}

// ProfileForLevel returns the profile for a level from 1 to 12.
func ProfileForLevel(level int) (Profile, bool) {
	if level < LevelMin || level > LevelMax {
		return Profile{}, false
	}
	return levelProfiles[level-1], true
}

type Engine struct {
	uci     *uci.Engine
	profile Profile
}

func New(path string, level int) (*Engine, error) {
	profile, ok := ProfileForLevel(level)
	if !ok {
		return nil, fmt.Errorf("engine: level %d out of range %d-%d", level, LevelMin, LevelMax)
	}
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

	options := []uci.Cmd{
		uci.CmdSetOption{Name: "Skill Level", Value: strconv.Itoa(profile.Skill)},
	}
	if profile.LimitStrength {
		options = append(options,
			uci.CmdSetOption{Name: "UCI_LimitStrength", Value: "true"},
			uci.CmdSetOption{Name: "UCI_Elo", Value: strconv.Itoa(profile.Elo)},
		)
	}
	options = append(options, uci.CmdIsReady, uci.CmdUCINewGame, uci.CmdIsReady)
	if err := u.Run(options...); err != nil {
		_ = u.Close()
		return nil, err
	}
	return &Engine{uci: u, profile: profile}, nil
}

func (e *Engine) BestMove(pos *chess.Position) (*chess.Move, error) {
	if pos == nil {
		return nil, errors.New("engine: nil position")
	}
	if err := e.uci.Run(
		uci.CmdPosition{Position: pos},
		uci.CmdGo{
			Depth:    e.profile.Depth,
			Nodes:    e.profile.Nodes,
			MoveTime: e.profile.MoveTime,
		},
	); err != nil {
		return nil, err
	}
	best := e.uci.SearchResults().BestMove
	if best == nil {
		return nil, errors.New("engine: no best move")
	}
	return best, nil
}

// NewGame clears game-specific engine state such as the transposition table.
func (e *Engine) NewGame() error {
	return e.uci.Run(uci.CmdUCINewGame, uci.CmdIsReady)
}

func (e *Engine) Close() error {
	return e.uci.Close()
}
