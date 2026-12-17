package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/config"
	"github.com/patrix/chess-scribe/internal/engine"
	"github.com/patrix/chess-scribe/internal/san"
	"github.com/patrix/chess-scribe/internal/ui/tui"
)

func main() {
	os.Exit(dispatch(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func dispatch(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		switch args[0] {
		case "play":
			return runPlay(args[1:], stdin, stdout, stderr)
		case "drill":
			return runDrill(args[1:], stdin, stdout, stderr)
		case "progress":
			return runProgress(args[1:], stdin, stdout, stderr)
		case "sprint":
			return runSprint(args[1:], stdin, stdout, stderr)
		case "daily":
			return runDaily(args[1:], stdin, stdout, stderr)
		case "tune":
			return runTune(args[1:], stdout, stderr)
		case "help":
			printUsage(stdout)
			return 0
		}
	}
	return run(args, stdin, stdout, stderr)
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("scribe", flag.ContinueOnError)
	flags.SetOutput(stderr)
	fen := flags.String("fen", "", "position in FEN for a one-move check")
	enginePath := flags.String("engine", engine.DefaultPath, "path to a UCI engine")
	dbFlag := flags.String("db", "", "SQLite database path")
	levelFlag := flags.Int("level", engine.DefaultLevel, "engine level 1-12")
	colorFlag := flags.String("color", "white", "player colour: white or black")
	noPixel := flags.Bool("no-pixel", false, "use the text board instead of pixel sprites")
	themeFlag := flags.String("theme", "", "TUI colour theme")
	flags.Usage = func() { printUsage(stderr) }
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	if *fen != "" {
		if flags.NArg() != 1 {
			fmt.Fprintln(stderr, `usage: scribe --fen "<fen>" "<input>"`)
			return 2
		}
		var pos chess.Position
		if err := pos.UnmarshalText([]byte(strings.Join(strings.Fields(*fen), " "))); err != nil {
			fmt.Fprintf(stderr, "invalid FEN: %v\n", err)
			return 2
		}

		result := san.Resolve(&pos, flags.Arg(0))
		fmt.Fprintf(stdout, "outcome: %s\n", result.Outcome)
		fmt.Fprintf(stdout, "class: %s\n", display(string(result.Class)))
		fmt.Fprintf(stdout, "canonical: %s\n", display(result.CanonicalSAN))
		fmt.Fprintf(stdout, "explanation: %s\n", result.Explanation)

		if result.Outcome == san.Rejected || result.Outcome == san.Ambiguous {
			return 1
		}
		return 0
	}

	if flags.NArg() != 0 {
		fmt.Fprintln(stderr, "scribe takes no positional arguments without --fen")
		printUsage(stderr)
		return 2
	}
	if err := config.ValidateLevel(*levelFlag); err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	playerColor, err := config.ParseColor(*colorFlag)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	themeID, err := config.ParseTheme(*themeFlag)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if !tui.Available(stdin, stdout) {
		printUsage(stdout)
		return 0
	}
	return runApp(appOptions{
		enginePath: *enginePath,
		dbPath:     *dbFlag,
		level:      *levelFlag,
		color:      playerColor,
		mode:       tui.ModeFreePlay,
		start:      startHome,
		noPixel:    *noPixel,
		theme:      themeID,
		stdin:      stdin,
		stdout:     stdout,
		stderr:     stderr,
	})
}

func runSprint(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("scribe sprint", flag.ContinueOnError)
	flags.SetOutput(stderr)
	dbFlag := flags.String("db", "", "SQLite database path")
	noPixel := flags.Bool("no-pixel", false, "use the text board instead of pixel sprites")
	themeFlag := flags.String("theme", "", "TUI colour theme")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if flags.NArg() != 0 {
		fmt.Fprintln(stderr, "usage: scribe sprint [--db PATH] [--no-pixel] [--theme NAME]")
		return 2
	}
	themeID, err := config.ParseTheme(*themeFlag)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if !tui.Available(stdin, stdout) {
		fmt.Fprintln(stderr, "sprint needs a terminal")
		return 2
	}
	return runApp(appOptions{
		enginePath: engine.DefaultPath,
		dbPath:     *dbFlag,
		level:      engine.DefaultLevel,
		color:      chess.White,
		mode:       tui.ModeFreePlay,
		start:      startSprint,
		noPixel:    *noPixel,
		theme:      themeID,
		stdin:      stdin,
		stdout:     stdout,
		stderr:     stderr,
	})
}

func runDaily(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("scribe daily", flag.ContinueOnError)
	flags.SetOutput(stderr)
	dbFlag := flags.String("db", "", "SQLite database path")
	noPixel := flags.Bool("no-pixel", false, "use the text board instead of pixel sprites")
	themeFlag := flags.String("theme", "", "TUI colour theme")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if flags.NArg() != 0 {
		fmt.Fprintln(stderr, "usage: scribe daily [--db PATH] [--no-pixel] [--theme NAME]")
		return 2
	}
	themeID, err := config.ParseTheme(*themeFlag)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if !tui.Available(stdin, stdout) {
		fmt.Fprintln(stderr, "daily needs a terminal")
		return 2
	}
	return runApp(appOptions{
		enginePath: engine.DefaultPath,
		dbPath:     *dbFlag,
		level:      engine.DefaultLevel,
		color:      chess.White,
		mode:       tui.ModeFreePlay,
		start:      startDaily,
		noPixel:    *noPixel,
		theme:      themeID,
		stdin:      stdin,
		stdout:     stdout,
		stderr:     stderr,
	})
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "scribe — type the moves. learn the notation.")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "  scribe                 open the menu")
	fmt.Fprintln(w, "  scribe play            start a game setup")
	fmt.Fprintln(w, "  scribe sprint          60 seconds of notation")
	fmt.Fprintln(w, "  scribe daily           today's daily sheet")
	fmt.Fprintln(w, "  scribe drill           targeted practice")
	fmt.Fprintln(w, "  scribe progress        your last 30 days")
	fmt.Fprintln(w, `  scribe --fen "<fen>" "<move>"`)
	fmt.Fprintln(w, "                         check one move")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Menu flags: --level 1-12, --color white|black, --engine PATH, --db PATH,")
	fmt.Fprintln(w, "            --no-pixel, --theme NAME")
	fmt.Fprintln(w, "Themes: "+config.ThemeCatalog())
	fmt.Fprintln(w, "scribe play also takes --mode free|score-sheet, --pgn PATH, and --line.")
}

func display(value string) string {
	if value == "" {
		return "-"
	}
	return value
}
