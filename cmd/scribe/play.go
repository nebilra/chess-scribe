package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/board"
	"github.com/patrix/chess-scribe/internal/engine"
	"github.com/patrix/chess-scribe/internal/game"
	"github.com/patrix/chess-scribe/internal/san"
	"github.com/patrix/chess-scribe/internal/store"
	"github.com/patrix/chess-scribe/internal/tui"
)

func runPlay(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("scribe play", flag.ContinueOnError)
	flags.SetOutput(stderr)
	enginePath := flags.String("engine", engine.DefaultPath, "path to a UCI engine")
	colorFlag := flags.String("color", "white", "player colour: white or black")
	fenFlag := flags.String("fen", "", "starting FEN (default: standard)")
	dbFlag := flags.String("db", "", "SQLite database path")
	lineMode := flags.Bool("line", false, "force the line-based loop")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if flags.NArg() != 0 {
		fmt.Fprintln(stderr, `usage: scribe play [--engine PATH] [--color white|black] [--fen FEN] [--db PATH] [--line]`)
		return 2
	}
	playerColor, ok := parseColor(*colorFlag)
	if !ok {
		fmt.Fprintf(stderr, "invalid colour %q: use white or black\n", *colorFlag)
		return 2
	}

	g := game.NewStandard()
	if *fenFlag != "" {
		var err error
		g, err = game.New(strings.Join(strings.Fields(*fenFlag), " "))
		if err != nil {
			fmt.Fprintf(stderr, "invalid FEN: %v\n", err)
			return 2
		}
	}

	eng, err := engine.New(*enginePath)
	if err != nil {
		fmt.Fprintf(stderr, "engine: %v\n", err)
		return 1
	}
	defer func() { _ = eng.Close() }()

	dbPath := *dbFlag
	if dbPath == "" {
		dbPath, err = store.DefaultPath()
		if err != nil {
			fmt.Fprintf(stderr, "database: %v\n", err)
			return 1
		}
	}
	st, err := store.Open(dbPath)
	if err != nil {
		fmt.Fprintf(stderr, "database: %v\n", err)
		return 1
	}
	defer func() { _ = st.Close() }()

	sessionID, err := st.StartSession(store.Session{
		Mode:        "play",
		PlayerColor: strings.ToLower(colorName(playerColor)),
		Level:       engine.Skill,
		StartFEN:    g.FEN(),
	})
	if err != nil {
		fmt.Fprintf(stderr, "session: %v\n", err)
		return 1
	}

	var recordErr error
	record := func(a tui.Attempt) error {
		res := a.Result
		outcome := res.Outcome
		if a.Declined {
			outcome = san.Rejected
		}
		resolved, canonical := "", ""
		if outcome != san.Rejected && res.Move != nil {
			resolved = (chess.UCINotation{}).Encode(g.Position(), res.Move)
			canonical = res.CanonicalSAN
		}
		err := st.Record(sessionID, store.Submission{
			Ply:          g.Position().Ply(),
			FENBefore:    g.FEN(),
			Typed:        a.Typed,
			Normalized:   san.Normalize(a.Typed),
			ResolvedUCI:  resolved,
			CanonicalSAN: canonical,
			Outcome:      outcome,
			ErrorClass:   res.Class,
			Keystrokes:   a.Keystrokes,
			Backspaces:   a.Backspaces,
			MSFirstKey:   a.MSFirstKey,
			MSTotal:      a.MSTotal,
			HintLevel:    0,
		})
		if err != nil {
			recordErr = err
		}
		return err
	}

	exitCode := 0
	if !*lineMode && tui.Available(stdin, stdout) {
		in, _ := stdin.(*os.File)
		code, err := tui.Play(g, in, stdout, playerColor, eng.BestMove, record)
		if err != nil {
			fmt.Fprintf(stderr, "tui: %v\n", err)
			exitCode = 1
		} else {
			exitCode = code
		}
	} else {
		exitCode = runLine(g, bufio.NewScanner(stdin), stdout, stderr, playerColor, eng, record)
	}

	result := sessionResult(g, playerColor)
	if err := st.EndSession(sessionID, result); err != nil {
		fmt.Fprintf(stderr, "session: %v\n", err)
	}
	if recordErr != nil {
		fmt.Fprintf(stderr, "log: %v\n", recordErr)
	}
	summary, err := st.Summary(sessionID)
	if err != nil {
		fmt.Fprintf(stderr, "summary: %v\n", err)
	} else {
		printSummary(stdout, summary, result)
	}
	return exitCode
}

func runLine(g *game.Game, scanner *bufio.Scanner, stdout, stderr io.Writer, player chess.Color, eng *engine.Engine, record tui.Recorder) int {
	for !g.IsOver() {
		printPosition(stdout, g)

		if g.Turn() != player {
			move, err := eng.BestMove(g.Position())
			if err != nil {
				fmt.Fprintf(stderr, "engine: %v\n", err)
				return 1
			}
			result, err := g.ApplyMove(move)
			if err != nil {
				fmt.Fprintf(stderr, "engine: %v\n", err)
				return 1
			}
			fmt.Fprintf(stdout, "engine: %s\n", result.CanonicalSAN)
			continue
		}

		fmt.Fprint(stdout, "> ")
		attemptStart := time.Now()
		if !scanner.Scan() {
			fmt.Fprintln(stdout)
			return 0
		}
		rawLine := strings.TrimSuffix(scanner.Text(), "\r")
		line := strings.TrimSpace(rawLine)
		switch line {
		case "":
			continue
		case "q", "quit":
			return 0
		case "?", "help":
			fmt.Fprintln(stdout, "Type SAN moves. q quits, ? shows this help.")
			continue
		}
		msTotal := int(time.Since(attemptStart).Milliseconds())

		result := g.Resolve(line)
		if result.Outcome == san.Rejected {
			logLine(record, rawLine, result, false, msTotal)
			fmt.Fprintf(stdout, "✗ %s\n", result.Explanation)
			continue
		}

		if result.Outcome == san.Corrected {
			fmt.Fprintf(stdout, "Did you mean %s? [y/N] ", result.Suggestion)
			if !scanner.Scan() {
				fmt.Fprintln(stdout)
				logLine(record, rawLine, result, true, msTotal)
				return 0
			}
			answer := strings.ToLower(strings.TrimSpace(scanner.Text()))
			if answer != "y" && answer != "yes" {
				logLine(record, rawLine, result, true, msTotal)
				fmt.Fprintln(stdout, "Not played.")
				continue
			}
		}

		logLine(record, rawLine, result, false, msTotal)
		if err := g.Apply(result); err != nil {
			fmt.Fprintf(stderr, "apply: %v\n", err)
			return 1
		}
		switch result.Outcome {
		case san.Exact:
			fmt.Fprintf(stdout, "✓ %s\n", result.CanonicalSAN)
		case san.Inexact:
			fmt.Fprintf(stdout, "✓ %s — %s\n", result.CanonicalSAN, result.Explanation)
		default:
			fmt.Fprintf(stdout, "✓ %s (corrected)\n", result.CanonicalSAN)
		}
	}

	printFinal(stdout, g)
	return 0
}

func logLine(record tui.Recorder, typed string, result san.Result, declined bool, msTotal int) {
	if record == nil {
		return
	}
	_ = record(tui.Attempt{
		Typed:    typed,
		Result:   result,
		Declined: declined,
		MSTotal:  msTotal,
	})
}

func sessionResult(g *game.Game, player chess.Color) string {
	if !g.IsOver() {
		return "abandoned"
	}
	if g.Status() == chess.Checkmate {
		winner := chess.White
		if g.Turn() == chess.White {
			winner = chess.Black
		}
		if winner == player {
			return "win"
		}
		return "loss"
	}
	return "draw"
}

func printPosition(w io.Writer, g *game.Game) {
	fmt.Fprint(w, board.ASCII(g.Position()))
	fmt.Fprintf(w, "%s to move · move %d\n", colorName(g.Turn()), (g.Position().Ply()+1)/2)
	if history := g.History(); len(history) > 0 {
		fmt.Fprintln(w, board.History(history))
	}
}

func printFinal(w io.Writer, g *game.Game) {
	fmt.Fprint(w, board.ASCII(g.Position()))
	switch g.Status() {
	case chess.Checkmate:
		winner := "Black"
		if g.Turn() == chess.Black {
			winner = "White"
		}
		fmt.Fprintf(w, "Checkmate — %s wins.\n", winner)
	case chess.Stalemate:
		fmt.Fprintln(w, "Stalemate — draw.")
	default:
		fmt.Fprintln(w, "Draw.")
	}
}

func parseColor(s string) (chess.Color, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "white", "w":
		return chess.White, true
	case "black", "b":
		return chess.Black, true
	}
	return chess.NoColor, false
}

func colorName(c chess.Color) string {
	if c == chess.Black {
		return "Black"
	}
	return "White"
}
