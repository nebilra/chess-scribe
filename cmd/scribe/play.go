package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/board"
	"github.com/patrix/chess-scribe/internal/engine"
	"github.com/patrix/chess-scribe/internal/game"
	"github.com/patrix/chess-scribe/internal/san"
	"github.com/patrix/chess-scribe/internal/tui"
)

func runPlay(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("scribe play", flag.ContinueOnError)
	flags.SetOutput(stderr)
	enginePath := flags.String("engine", engine.DefaultPath, "path to a UCI engine")
	colorFlag := flags.String("color", "white", "player colour: white or black")
	fenFlag := flags.String("fen", "", "starting FEN (default: standard)")
	lineMode := flags.Bool("line", false, "force the line-based loop")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if flags.NArg() != 0 {
		fmt.Fprintln(stderr, `usage: scribe play [--engine PATH] [--color white|black] [--fen FEN] [--line]`)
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

	if !*lineMode && tui.Available(stdin, stdout) {
		in, _ := stdin.(*os.File)
		code, err := tui.Play(g, in, stdout, playerColor, eng.BestMove)
		if err != nil {
			fmt.Fprintf(stderr, "tui: %v\n", err)
			return 1
		}
		return code
	}

	scanner := bufio.NewScanner(stdin)
	for !g.IsOver() {
		printPosition(stdout, g)

		if g.Turn() != playerColor {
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
		if !scanner.Scan() {
			fmt.Fprintln(stdout)
			return 0
		}
		line := strings.TrimSpace(scanner.Text())
		switch line {
		case "":
			continue
		case "q", "quit":
			return 0
		case "?", "help":
			fmt.Fprintln(stdout, "Type SAN moves. q quits, ? shows this help.")
			continue
		}

		result := g.Resolve(line)
		switch result.Outcome {
		case san.Rejected:
			fmt.Fprintf(stdout, "✗ %s\n", result.Explanation)
			continue
		case san.Corrected:
			fmt.Fprintf(stdout, "Did you mean %s? [y/N] ", result.Suggestion)
			if !scanner.Scan() {
				fmt.Fprintln(stdout)
				return 0
			}
			answer := strings.ToLower(strings.TrimSpace(scanner.Text()))
			if answer != "y" && answer != "yes" {
				fmt.Fprintln(stdout, "Not played.")
				continue
			}
		}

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
