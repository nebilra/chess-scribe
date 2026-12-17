//go:build gui

package main

import (
	"embed"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/corentings/chess/v2"
	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/patrix/chess-scribe/internal/engine"
	"github.com/patrix/chess-scribe/internal/ui/gui"
	"github.com/patrix/chess-scribe/internal/ui/tui/themes"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	opts, err := parseOptions(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}

	var app *application.App
	core, err := gui.New(gui.Options{
		EnginePath: opts.enginePath,
		DBPath:     opts.dbPath,
		PGNPath:    opts.pgnPath,
		FEN:        opts.fen,
		Level:      opts.level,
		Color:      opts.color,
		Mode:       opts.mode,
		Theme:      opts.theme,
		Start:      opts.start,
		Emit: func(state gui.State) {
			if app != nil {
				app.Event.Emit("scribe:state", state)
			}
		},
		Quit: func() {
			if app != nil {
				app.Quit()
			}
		},
	})
	if err != nil {
		log.Fatalf("chess-scribe: %v", err)
	}

	svc := &ScribeService{core: core}
	app = application.New(application.Options{
		Name:        "Chess Scribe",
		Description: "Type the moves. Learn the notation.",
		Services: []application.Service{
			application.NewService(svc),
		},
		Assets: application.AssetOptions{
			Handler:        application.AssetFileServerFS(assets),
			DisableLogging: true,
		},
		Server: application.ServerOptions{
			Host: "127.0.0.1",
			Port: 8080,
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
		OnShutdown: func() {
			core.Close()
		},
	})
	svc.quit = app.Quit

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             "main",
		Title:            "Chess Scribe",
		Width:            1280,
		Height:           840,
		MinWidth:         960,
		MinHeight:        680,
		BackgroundColour: application.NewRGB(0x15, 0x19, 0x1e),
		URL:              "/",
	})

	if err := app.Run(); err != nil {
		log.Fatalf("chess-scribe: %v", err)
	}
}

type cliOptions struct {
	enginePath string
	dbPath     string
	pgnPath    string
	fen        string
	level      int
	color      chess.Color
	mode       string
	theme      string
	start      string
}

func parseOptions(args []string) (cliOptions, error) {
	opts := cliOptions{
		enginePath: engine.DefaultPath,
		level:      engine.DefaultLevel,
		color:      chess.White,
		mode:       gui.ModeFreePlay,
	}
	if len(args) > 0 {
		switch args[0] {
		case "play", "sprint", "daily", "drill", "progress", "theme":
			opts.start = args[0]
			args = args[1:]
		}
	}

	flags := flag.NewFlagSet("scribe-gui", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	enginePath := flags.String("engine", engine.DefaultPath, "path to a UCI engine")
	dbFlag := flags.String("db", "", "SQLite database path")
	pgnFlag := flags.String("pgn", "", "write finished games as PGN to this path")
	fenFlag := flags.String("fen", "", "starting FEN (default: standard)")
	levelFlag := flags.Int("level", engine.DefaultLevel, "engine level 1-12")
	colorFlag := flags.String("color", "white", "player colour: white or black")
	modeFlag := flags.String("mode", "free", "game mode: free or score-sheet")
	themeFlag := flags.String("theme", "", "colour theme")
	startFlag := flags.String("start", "", "initial screen: play, sprint, daily, drill, progress, theme")
	flags.Usage = func() { printUsage(os.Stderr) }
	if err := flags.Parse(args); err != nil {
		return opts, err
	}
	if flags.NArg() != 0 {
		printUsage(os.Stderr)
		return opts, fmt.Errorf("scribe-gui: unexpected arguments: %s", strings.Join(flags.Args(), " "))
	}
	if _, ok := engine.ProfileForLevel(*levelFlag); !ok {
		return opts, fmt.Errorf("invalid level %d: use 1 through 12", *levelFlag)
	}
	playerColor, ok := parseColor(*colorFlag)
	if !ok {
		return opts, fmt.Errorf("invalid colour %q: use white or black", *colorFlag)
	}
	mode, ok := parseMode(*modeFlag)
	if !ok {
		return opts, fmt.Errorf("invalid mode %q: use free or score-sheet", *modeFlag)
	}
	themeID := ""
	if strings.TrimSpace(*themeFlag) != "" {
		item, ok := themes.Lookup(*themeFlag)
		if !ok {
			return opts, fmt.Errorf("invalid theme %q", *themeFlag)
		}
		themeID = item.ID
	}
	start := opts.start
	if strings.TrimSpace(*startFlag) != "" {
		start = strings.ToLower(strings.TrimSpace(*startFlag))
	}
	switch start {
	case "", "home", "play", "sprint", "daily", "drill", "progress", "theme":
	default:
		return opts, fmt.Errorf("invalid start screen %q", start)
	}
	if start == "home" {
		start = ""
	}

	opts.enginePath = *enginePath
	opts.dbPath = *dbFlag
	opts.pgnPath = *pgnFlag
	opts.fen = *fenFlag
	opts.level = *levelFlag
	opts.color = playerColor
	opts.mode = mode
	opts.theme = themeID
	opts.start = start
	return opts, nil
}

func parseColor(value string) (chess.Color, bool) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "white", "w":
		return chess.White, true
	case "black", "b":
		return chess.Black, true
	}
	return chess.NoColor, false
}

func parseMode(value string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "free", "free-play", "freeplay":
		return gui.ModeFreePlay, true
	case "score-sheet", "score_sheet", "sheet", "strict":
		return gui.ModeScoreSheet, true
	}
	return gui.ModeFreePlay, false
}

func printUsage(w *os.File) {
	fmt.Fprintln(w, "scribe-gui — chess-scribe desktop app")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "  scribe-gui [play|sprint|daily|drill|progress|theme] [flags]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Flags: --engine PATH, --db PATH, --pgn PATH, --fen FEN,")
	fmt.Fprintln(w, "       --level 1-12, --color white|black, --mode free|score-sheet,")
	fmt.Fprintln(w, "       --theme NAME, --start SCREEN")
}
