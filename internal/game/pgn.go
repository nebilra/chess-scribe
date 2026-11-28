package game

import (
	"fmt"
	"strconv"
	"time"

	"github.com/corentings/chess/v2"
)

// PGNInfo is the metadata written alongside a game's moves.
type PGNInfo struct {
	PlayerColor chess.Color
	Level       int
	Result      string // win, loss, draw, or abandoned
}

// PGN renders the game as standard PGN. The start position is included when
// the game did not begin from the standard position.
func (g *Game) PGN(info PGNInfo) (string, error) {
	token, ok := pgnResult(info.Result, info.PlayerColor)
	if !ok {
		return "", fmt.Errorf("pgn: unknown result %q", info.Result)
	}

	options := []func(*chess.Game){
		chess.IgnoreFivefoldRepetitionDraw(),
		chess.IgnoreSeventyFiveMoveRuleDraw(),
		chess.IgnoreInsufficientMaterialDraw(),
	}
	if standard := chess.StartingPosition().String(); g.startFEN != standard {
		fenOption, err := chess.FEN(g.startFEN)
		if err != nil {
			return "", fmt.Errorf("pgn: start position: %w", err)
		}
		options = append(options, fenOption)
	}

	pgnGame := chess.NewGame(options...)
	for _, move := range g.history {
		if err := pgnGame.PushNotationMove(move.UCI, chess.UCINotation{}, nil); err != nil {
			return "", fmt.Errorf("pgn: replay %s: %w", move.UCI, err)
		}
	}
	switch token {
	case "1/2-1/2":
		if err := pgnGame.Draw(chess.DrawOffer); err != nil {
			return "", fmt.Errorf("pgn: set draw: %w", err)
		}
	case "1-0":
		pgnGame.Resign(chess.Black)
	case "0-1":
		pgnGame.Resign(chess.White)
	}

	white, black := "Player", fmt.Sprintf("Stockfish level %d", info.Level)
	if info.PlayerColor == chess.Black {
		white, black = black, white
	}
	termination := "normal"
	if info.Result == "abandoned" {
		termination = "abandoned"
	}

	pgnGame.AddTagPair("Event", "Chess Scribe")
	pgnGame.AddTagPair("Site", "?")
	pgnGame.AddTagPair("Date", time.Now().Format("2006.01.02"))
	pgnGame.AddTagPair("Round", "-")
	pgnGame.AddTagPair("White", white)
	pgnGame.AddTagPair("Black", black)
	pgnGame.AddTagPair("Result", token)
	pgnGame.AddTagPair("Termination", termination)
	pgnGame.AddTagPair("PlayerColor", colorWord(info.PlayerColor))
	pgnGame.AddTagPair("Level", strconv.Itoa(info.Level))
	if g.startFEN != chess.StartingPosition().String() {
		pgnGame.AddTagPair("SetUp", "1")
		pgnGame.AddTagPair("FEN", g.startFEN)
	}

	return pgnGame.String() + "\n", nil
}

func pgnResult(result string, player chess.Color) (string, bool) {
	switch result {
	case "win":
		if player == chess.White {
			return "1-0", true
		}
		return "0-1", true
	case "loss":
		if player == chess.White {
			return "0-1", true
		}
		return "1-0", true
	case "draw":
		return "1/2-1/2", true
	case "abandoned":
		return "*", true
	default:
		return "", false
	}
}

func colorWord(color chess.Color) string {
	if color == chess.Black {
		return "black"
	}
	return "white"
}
