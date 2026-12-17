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
	"github.com/patrix/chess-scribe/internal/session"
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

	sessionID, err := st.StartSession(store.Session{
		Mode:        "play",
		Variant:     session.ModeVariant(mode.SessionMode()),
		PlayerColor: session.PlayerColorName(playerColor),
		Level:       *levelFlag,
		StartFEN:    g.FEN(),
	})
	if err != nil {
		fmt.Fprintf(stderr, "session: %v\n", err)
		return 1
	}

	var recordErr error
	record := func(sub store.Submission) error {
		err := st.Record(sessionID, sub)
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

func runLine(g *game.Game, scanner *bufio.Scanner, stdout, stderr io.Writer, player chess.Color, level int, eng *engine.Engine, record session.Recorder, recordTakeback func(int) error) int {
	play := session.NewPlay(session.PlayConfig{
		Mode:             session.ModeFreePlay,
		Level:            level,
		PlayerColor:      player,
		Game:             g,
		EngineConfigured: true,
		Record:           record,
		RecordTakeback:   recordTakeback,
	})
	exitCode := 0

	handleHint := func() {
		play.Hint()
		if req, ok := play.PendingHint(); ok {
			move, err := eng.BestMove(req.Position)
			if err != nil {
				play.HintDone(req.ID, nil, err)
				fmt.Fprintf(stderr, "hint: %v\n", err)
				return
			}
			play.HintDone(req.ID, move, nil)
		}
		state := play.State()
		if state.HintText == "" {
			return
		}
		if strings.HasPrefix(state.HintText, "hint: ") {
			fmt.Fprintln(stderr, state.HintText)
			return
		}
		fmt.Fprintln(stdout, state.HintText)
	}

	for !g.IsOver() {
		if req, ok := play.PendingEngine(); ok {
			printPosition(stdout, g, level)
			move, err := eng.BestMove(req.Position)
			if err != nil {
				fmt.Fprintf(stderr, "engine: %v\n", err)
				return 1
			}
			play.EngineDone(req.ID, move, nil)
			if fatal := play.Fatal(); fatal != nil {
				fmt.Fprintln(stderr, fatal)
				return 1
			}
			fmt.Fprintln(stdout, play.State().EngineText)
			continue
		}
		state := play.State()
		if state.Over || state.Finished || state.Abandoned || play.Fatal() != nil {
			break
		}
		printPosition(stdout, g, level)
		fmt.Fprint(stdout, "> ")
		if !scanner.Scan() {
			fmt.Fprintln(stdout)
			play.Abandon()
			return exitCode
		}
		rawLine := strings.TrimSuffix(scanner.Text(), "\r")
		line := strings.TrimSpace(rawLine)
		switch line {
		case "":
			continue
		case "q", "quit":
			play.Abandon()
			return exitCode
		case "?":
			handleHint()
			continue
		case "help":
			fmt.Fprintln(stdout, "Type SAN moves. u takes back, ? hints, help shows this, q quits.")
			continue
		case "u", "takeback":
			play.TakeBack()
			msg := play.State().Message
			if strings.HasPrefix(msg, "Takeback — ") {
				msg = strings.TrimSuffix(msg, ".") + " removed."
			}
			if msg != "" {
				fmt.Fprintln(stdout, msg)
			}
			continue
		}
		play.SetBuffer(line)
		play.SubmitFinal()
		state = play.State()
		if fatal := play.Fatal(); fatal != nil {
			fmt.Fprintf(stderr, "%v\n", fatal)
			return 1
		}
		switch state.PendingKind {
		case "corrected":
			prompt := strings.Replace(state.Message, "[y/n]", "[y/N]", 1) + " "
			fmt.Fprint(stdout, prompt)
			if !scanner.Scan() {
				fmt.Fprintln(stdout)
				play.PendingAnswer(false)
				return exitCode
			}
			answer := strings.ToLower(strings.TrimSpace(scanner.Text()))
			play.PendingAnswer(answer == "y" || answer == "yes")
			if msg := play.State().Message; msg != "" {
				fmt.Fprintln(stdout, msg)
			}
		case "ambiguous":
			fmt.Fprintf(stdout, "%s ", state.Message)
			if !scanner.Scan() {
				fmt.Fprintln(stdout)
				play.Abandon()
				return exitCode
			}
			answer := strings.ToLower(strings.TrimSpace(scanner.Text()))
			play.PendingAnswer(answer == "y" || answer == "yes")
			if msg := play.State().Message; msg != "" {
				fmt.Fprintln(stdout, msg)
			}
		default:
			if state.Message != "" {
				fmt.Fprintln(stdout, state.Message)
			}
		}
	}
	printFinal(stdout, g)
	return exitCode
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
