package main

import (
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/engine"
	"github.com/patrix/chess-scribe/internal/game"
	"github.com/patrix/chess-scribe/internal/session"
)

// defaultTuneReference is the fixed opponent used when --reference is omitted.
const defaultTuneReference = 8

type tuneMover func(*chess.Position) (*chess.Move, error)

type tuneOutcome uint8

const (
	tuneWin tuneOutcome = iota
	tuneLoss
	tuneDraw
)

type tuneGame struct {
	LevelColor  chess.Color
	Outcome     tuneOutcome
	Plies       int
	Reason      string
	Adjudicated bool
}

type tuneStats struct {
	Wins        int
	Losses      int
	Draws       int
	Adjudicated int
}

func (s *tuneStats) add(g tuneGame) {
	switch g.Outcome {
	case tuneWin:
		s.Wins++
	case tuneLoss:
		s.Losses++
	default:
		s.Draws++
	}
	if g.Adjudicated {
		s.Adjudicated++
	}
}

func (s tuneStats) Games() int {
	return s.Wins + s.Losses + s.Draws
}

func (s tuneStats) WinRate() float64 {
	if s.Games() == 0 {
		return 0
	}
	return float64(s.Wins) / float64(s.Games())
}

func runTune(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("scribe tune", flag.ContinueOnError)
	flags.SetOutput(stderr)
	enginePath := flags.String("engine", engine.DefaultPath, "path to a UCI engine")
	levelFlag := flags.Int("level", 0, "level to test (1-12)")
	referenceFlag := flags.Int("reference", defaultTuneReference, "fixed reference level (1-12)")
	gamesFlag := flags.Int("games", 20, "games to play")
	maxPliesFlag := flags.Int("max-plies", 400, "adjudicate a draw after this many plies")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if flags.NArg() != 0 {
		fmt.Fprintln(stderr, "usage: scribe tune --level 1-12 [--reference 1-12] [--games N] [--max-plies N] [--engine PATH]")
		return 2
	}
	if _, ok := engine.ProfileForLevel(*levelFlag); !ok {
		fmt.Fprintln(stderr, "level must be 1 through 12")
		return 2
	}
	if _, ok := engine.ProfileForLevel(*referenceFlag); !ok {
		fmt.Fprintln(stderr, "reference must be 1 through 12")
		return 2
	}
	if *gamesFlag <= 0 {
		fmt.Fprintln(stderr, "games must be positive")
		return 2
	}
	if *maxPliesFlag <= 0 {
		fmt.Fprintln(stderr, "max plies must be positive")
		return 2
	}

	levelEngine, err := engine.New(*enginePath, *levelFlag)
	if err != nil {
		fmt.Fprintf(stderr, "engine: %v\n", err)
		return 1
	}
	defer func() { _ = levelEngine.Close() }()

	referenceEngine, err := engine.New(*enginePath, *referenceFlag)
	if err != nil {
		fmt.Fprintf(stderr, "engine: %v\n", err)
		return 1
	}
	defer func() { _ = referenceEngine.Close() }()

	reset := func() error {
		if err := levelEngine.NewGame(); err != nil {
			return err
		}
		return referenceEngine.NewGame()
	}
	stats, err := playTuneMatch(*gamesFlag, *maxPliesFlag, levelEngine.BestMove, referenceEngine.BestMove, reset,
		func(number, total int, g tuneGame) {
			printTuneGame(stdout, number, total, *levelFlag, g)
		})
	if err != nil {
		fmt.Fprintf(stderr, "tune: %v\n", err)
		return 1
	}
	printTuneSummary(stdout, *levelFlag, *referenceFlag, stats)
	return 0
}

// playTuneMatch alternates the tested level between white and black so neither
// side gets a persistent colour advantage.
func playTuneMatch(games, maxPlies int, levelMove, referenceMove tuneMover, reset func() error, report func(int, int, tuneGame)) (tuneStats, error) {
	var stats tuneStats
	for index := 0; index < games; index++ {
		if reset != nil {
			if err := reset(); err != nil {
				return stats, fmt.Errorf("game %d: %w", index+1, err)
			}
		}
		color := chess.White
		if index%2 == 1 {
			color = chess.Black
		}
		g, err := playTuneGame(color, levelMove, referenceMove, maxPlies)
		if err != nil {
			return stats, fmt.Errorf("game %d: %w", index+1, err)
		}
		stats.add(g)
		if report != nil {
			report(index+1, games, g)
		}
	}
	return stats, nil
}

func playTuneGame(levelColor chess.Color, levelMove, referenceMove tuneMover, maxPlies int) (tuneGame, error) {
	g := game.NewStandard()
	for !g.IsOver() && len(g.History()) < maxPlies {
		move := referenceMove
		if g.Turn() == levelColor {
			move = levelMove
		}
		m, err := move(g.Position())
		if err != nil {
			return tuneGame{}, err
		}
		if m == nil {
			return tuneGame{}, errors.New("engine returned no move")
		}
		if _, err := g.ApplyMove(m); err != nil {
			return tuneGame{}, err
		}
	}

	result := tuneGame{LevelColor: levelColor, Plies: len(g.History())}
	switch g.Status() {
	case chess.Checkmate:
		winner := chess.White
		if g.Turn() == chess.White {
			winner = chess.Black
		}
		result.Reason = "checkmate"
		if winner == levelColor {
			result.Outcome = tuneWin
		} else {
			result.Outcome = tuneLoss
		}
	case chess.Stalemate:
		result.Outcome = tuneDraw
		result.Reason = "stalemate"
	default:
		result.Outcome = tuneDraw
		result.Reason = "move cap"
		result.Adjudicated = true
	}
	return result, nil
}

func printTuneGame(w io.Writer, number, total, level int, g tuneGame) {
	fmt.Fprintf(w, "game %d/%d · level %d as %s · %s (%d plies)\n",
		number, total, level, session.ColorName(g.LevelColor), tuneOutcomeLabel(g), g.Plies)
}

func tuneOutcomeLabel(g tuneGame) string {
	switch g.Outcome {
	case tuneWin:
		return "win by " + g.Reason
	case tuneLoss:
		return "loss by " + g.Reason
	default:
		if g.Adjudicated {
			return "draw at move cap"
		}
		return "draw by " + g.Reason
	}
}

func printTuneSummary(w io.Writer, level, reference int, stats tuneStats) {
	fmt.Fprintf(w, "Tuning level %d against reference level %d\n\n", level, reference)
	fmt.Fprintln(w, "level  games  wins  losses  draws  win rate")
	fmt.Fprintf(w, "%5d  %5d  %4d  %6d  %5d  %7.1f%%\n",
		level, stats.Games(), stats.Wins, stats.Losses, stats.Draws, stats.WinRate()*100)
	if stats.Adjudicated > 0 {
		fmt.Fprintf(w, "\n%d game(s) adjudicated as draws at the move cap.\n", stats.Adjudicated)
	}
}
