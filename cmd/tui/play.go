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
	"github.com/patrix/chess-scribe/internal/hint"
	"github.com/patrix/chess-scribe/internal/san"
	"github.com/patrix/chess-scribe/internal/store"
	"github.com/patrix/chess-scribe/internal/ui/tui"
)

func runPlay(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("scribe play", flag.ContinueOnError)
	flags.SetOutput(stderr)
	enginePath := flags.String("engine", engine.DefaultPath, "path to a UCI engine")
	levelFlag := flags.Int("level", engine.DefaultLevel, "engine level 1-12")
	colorFlag := flags.String("color", "white", "player colour: white or black")
	modeFlag := flags.String("mode", "free", "game mode: free or score-sheet")
	fenFlag := flags.String("fen", "", "starting FEN (default: standard)")
	dbFlag := flags.String("db", "", "SQLite database path")
	pgnFlag := flags.String("pgn", "", "write the game as PGN to this path")
	lineMode := flags.Bool("line", false, "force the line-based loop")
	noPixel := flags.Bool("no-pixel", false, "use the text board instead of pixel sprites")
	themeFlag := flags.String("theme", "", "TUI colour theme")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if flags.NArg() != 0 {
		fmt.Fprintln(stderr, `usage: scribe play [--engine PATH] [--level 1-12] [--color white|black] [--mode free|score-sheet] [--fen FEN] [--db PATH] [--pgn PATH] [--line] [--no-pixel] [--theme NAME]`)
		return 2
	}
	if _, ok := engine.ProfileForLevel(*levelFlag); !ok {
		fmt.Fprintf(stderr, "invalid level %d: use 1 through 12\n", *levelFlag)
		return 2
	}
	playerColor, ok := parseColor(*colorFlag)
	if !ok {
		fmt.Fprintf(stderr, "invalid colour %q: use white or black\n", *colorFlag)
		return 2
	}
	mode, ok := parseMode(*modeFlag)
	if !ok {
		fmt.Fprintf(stderr, "invalid mode %q: use free or score-sheet\n", *modeFlag)
		return 2
	}
	themeID, ok := parseTheme(*themeFlag)
	if !ok {
		fmt.Fprintf(stderr, "invalid theme %q: choose %s\n", *themeFlag, themeCatalog())
		return 2
	}

	if (*lineMode || !tui.Available(stdin, stdout)) && mode == tui.ModeScoreSheet {
		fmt.Fprintln(stderr, "score-sheet mode needs the full-screen UI")
		return 2
	}
	if !*lineMode && tui.Available(stdin, stdout) {
		return runApp(appOptions{
			enginePath: *enginePath,
			dbPath:     *dbFlag,
			level:      *levelFlag,
			color:      playerColor,
			mode:       mode,
			start:      startPlay,
			noPixel:    *noPixel,
			theme:      themeID,
			fen:        *fenFlag,
			pgnPath:    *pgnFlag,
			stdin:      stdin,
			stdout:     stdout,
			stderr:     stderr,
		})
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

	eng, err := engine.New(*enginePath, *levelFlag)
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

	variant := "free"
	if mode == tui.ModeScoreSheet {
		variant = "score-sheet"
	}
	sessionID, err := st.StartSession(store.Session{
		Mode:        "play",
		Variant:     variant,
		PlayerColor: strings.ToLower(colorName(playerColor)),
		Level:       *levelFlag,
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
			HintLevel:    a.HintLevel,
		})
		if err != nil {
			recordErr = err
		}
		return err
	}

	recordTakeBack := func(ply int) error {
		return st.RecordTakeback(sessionID, ply)
	}

	exitCode := runLine(g, bufio.NewScanner(stdin), stdout, stderr, playerColor, *levelFlag, eng, record, recordTakeBack)

	result := sessionResult(g, playerColor)
	if err := st.EndSession(sessionID, result); err != nil {
		fmt.Fprintf(stderr, "session: %v\n", err)
	}
	if recordErr != nil {
		fmt.Fprintf(stderr, "log: %v\n", recordErr)
	}
	if *pgnFlag != "" {
		if err := writePGN(*pgnFlag, g, playerColor, *levelFlag, result); err != nil {
			fmt.Fprintf(stderr, "pgn: %v\n", err)
			if exitCode == 0 {
				exitCode = 1
			}
		}
	}
	summary, err := st.Summary(sessionID)
	if err != nil {
		fmt.Fprintf(stderr, "summary: %v\n", err)
	} else {
		printSummary(stdout, summary, result)
	}
	return exitCode
}

func runLine(g *game.Game, scanner *bufio.Scanner, stdout, stderr io.Writer, player chess.Color, level int, eng *engine.Engine, record tui.Recorder, recordTakeback func(int) error) int {
	exitCode := 0
	hintLevel := 0
	var hintMove *chess.Move
	hintSAN := ""
	resetHints := func() {
		hintLevel = 0
		hintMove = nil
		hintSAN = ""
	}

	for !g.IsOver() {
		printPosition(stdout, g, level)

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
			resetHints()
			continue
		}

		fmt.Fprint(stdout, "> ")
		attemptStart := time.Now()
		if !scanner.Scan() {
			fmt.Fprintln(stdout)
			return exitCode
		}
		rawLine := strings.TrimSuffix(scanner.Text(), "\r")
		line := strings.TrimSpace(rawLine)
		switch line {
		case "":
			continue
		case "q", "quit":
			return exitCode
		case "?":
			if hintLevel >= hint.Levels {
				fmt.Fprintln(stdout, "No more hints.")
				continue
			}
			if hintMove == nil {
				move, err := eng.BestMove(g.Position())
				if err != nil {
					fmt.Fprintf(stderr, "hint: %v\n", err)
					continue
				}
				hintMove = move
				hintSAN = (chess.AlgebraicNotation{}).Encode(g.Position(), move)
			}
			hintLevel++
			if text, ok := hint.Move(g.Position(), hintMove, hintSAN, hintLevel); ok {
				fmt.Fprintln(stdout, text)
			}
			continue
		case "help":
			fmt.Fprintln(stdout, "Type SAN moves. u takes back, ? hints, help shows this, q quits.")
			continue
		case "u", "takeback":
			ply := g.Position().Ply()
			removed, err := g.TakeBack(player)
			if err != nil {
				fmt.Fprintln(stdout, "Nothing to take back.")
				continue
			}
			if recordTakeback != nil {
				if err := recordTakeback(ply); err != nil {
					fmt.Fprintf(stderr, "takeback: %v\n", err)
					exitCode = 1
				}
			}
			resetHints()
			if removed == 1 {
				fmt.Fprintln(stdout, "Takeback — 1 ply removed.")
			} else {
				fmt.Fprintf(stdout, "Takeback — %d plies removed.\n", removed)
			}
			continue
		}
		msTotal := int(time.Since(attemptStart).Milliseconds())

		result := g.Resolve(line)
		if result.Outcome == san.Ambiguous {
			chosen, ok := chooseAmbiguous(scanner, stdout, result)
			if !ok {
				logLine(record, rawLine, result, true, msTotal, hintLevel)
				return exitCode
			}
			result = chosen
		}
		if result.Outcome == san.Rejected {
			logLine(record, rawLine, result, false, msTotal, hintLevel)
			fmt.Fprintf(stdout, "✗ %s\n", result.Explanation)
			continue
		}

		if result.Outcome == san.Corrected {
			fmt.Fprintf(stdout, "Did you mean %s? [y/N] ", result.Suggestion)
			if !scanner.Scan() {
				fmt.Fprintln(stdout)
				logLine(record, rawLine, result, true, msTotal, hintLevel)
				return exitCode
			}
			answer := strings.ToLower(strings.TrimSpace(scanner.Text()))
			if answer != "y" && answer != "yes" {
				logLine(record, rawLine, result, true, msTotal, hintLevel)
				fmt.Fprintln(stdout, "Not played.")
				continue
			}
		}

		logLine(record, rawLine, result, false, msTotal, hintLevel)
		if err := g.Apply(result); err != nil {
			fmt.Fprintf(stderr, "apply: %v\n", err)
			return 1
		}
		resetHints()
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
	return exitCode
}

// chooseAmbiguous asks which reading of an ambiguous move was meant. The
// first alternative is the b-pawn, the second the bishop.
func chooseAmbiguous(scanner *bufio.Scanner, stdout io.Writer, result san.Result) (san.Result, bool) {
	if len(result.Alternatives) != 2 {
		return result, false
	}
	fmt.Fprintf(stdout, "%s ", result.Explanation)
	if !scanner.Scan() {
		fmt.Fprintln(stdout)
		return result, false
	}
	answer := strings.ToLower(strings.TrimSpace(scanner.Text()))
	if answer == "y" || answer == "yes" {
		return result.Alternatives[0], true
	}
	return result.Alternatives[1], true
}

func logLine(record tui.Recorder, typed string, result san.Result, declined bool, msTotal, hintLevel int) {
	if record == nil {
		return
	}
	_ = record(tui.Attempt{
		Typed:     typed,
		Result:    result,
		Declined:  declined,
		MSTotal:   msTotal,
		HintLevel: hintLevel,
	})
}

func writePGN(path string, g *game.Game, player chess.Color, level int, result string) error {
	text, err := g.PGN(game.PGNInfo{
		PlayerColor: player,
		Level:       level,
		Result:      result,
	})
	if err != nil {
		return err
	}
	return os.WriteFile(path, []byte(text), 0o644)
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

func printPosition(w io.Writer, g *game.Game, level int) {
	fmt.Fprint(w, board.ASCII(g.Position()))
	fmt.Fprintf(w, "%s to move · move %d · level %d\n", colorName(g.Turn()), (g.Position().Ply()+1)/2, level)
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
