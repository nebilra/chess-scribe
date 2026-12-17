//go:build gui

package main

import (
	"embed"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/patrix/chess-scribe/internal/config"
	"github.com/patrix/chess-scribe/internal/ui/gui"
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
		EnginePath: opts.EnginePath,
		DBPath:     opts.DBPath,
		PGNPath:    opts.PGNPath,
		FEN:        opts.FEN,
		Level:      opts.Level,
		Color:      opts.Color,
		Mode:       opts.Mode,
		Theme:      opts.Theme,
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
	config.Options
	start string
}

func parseOptions(args []string) (cliOptions, error) {
	opts := cliOptions{Options: config.DefaultOptions()}
	if len(args) > 0 {
		switch args[0] {
		case "play", "sprint", "daily", "drill", "progress", "theme":
			opts.start = args[0]
			args = args[1:]
		}
	}

	flags := flag.NewFlagSet("scribe-gui", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	enginePath := flags.String("engine", opts.EnginePath, "path to a UCI engine")
	dbFlag := flags.String("db", "", "SQLite database path")
	pgnFlag := flags.String("pgn", "", "write finished games as PGN to this path")
	fenFlag := flags.String("fen", "", "starting FEN (default: standard)")
	levelFlag := flags.Int("level", opts.Level, "engine level 1-12")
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
	if err := config.ValidateLevel(*levelFlag); err != nil {
		return opts, err
	}
	color, err := config.ParseColor(*colorFlag)
	if err != nil {
		return opts, err
	}
	mode, err := config.ParseMode(*modeFlag)
	if err != nil {
		return opts, err
	}
	themeID, err := config.ParseTheme(*themeFlag)
	if err != nil {
		return opts, err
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

	opts.EnginePath = *enginePath
	opts.DBPath = *dbFlag
	opts.PGNPath = *pgnFlag
	opts.FEN = *fenFlag
	opts.Level = *levelFlag
	opts.Color = color
	opts.Mode = mode
	opts.Theme = themeID
	opts.start = start
	return opts, nil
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
