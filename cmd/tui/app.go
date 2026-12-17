package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/engine"
	"github.com/patrix/chess-scribe/internal/progress"
	"github.com/patrix/chess-scribe/internal/store"
	"github.com/patrix/chess-scribe/internal/ui/tui"
	"github.com/patrix/chess-scribe/internal/ui/tui/themes"
)

const themeSettingKey = "theme"

type appStart int

const (
	startHome appStart = iota
	startPlay
	startSprint
	startDaily
)

type appOptions struct {
	enginePath string
	dbPath     string
	level      int
	color      chess.Color
	mode       tui.GameMode
	start      appStart
	noPixel    bool
	theme      string
	fen        string
	pgnPath    string
	stdin      io.Reader
	stdout     io.Writer
	stderr     io.Writer
}

type appState int

const (
	stateHome appState = iota
	stateSetup
	stateSprint
	stateDaily
	stateDrill
	stateProgress
	stateTheme
)

// applyTheme selects an explicit override, the persisted preference, or the
// default scheme, in that order. A stale saved theme falls back to default.
func applyTheme(st *store.Store, override string) error {
	name := override
	if name == "" {
		stored, err := st.Setting(themeSettingKey)
		if err != nil {
			return err
		}
		name = stored
	}
	if name != "" && tui.SetTheme(name) {
		return nil
	}
	if override != "" {
		return fmt.Errorf("unknown theme %q", override)
	}
	tui.SetTheme(themes.Default().ID)
	return nil
}

// runApp owns one terminal session and one database for the whole visit.
func runApp(opts appOptions) int {
	in, ok := opts.stdin.(*os.File)
	if !ok {
		fmt.Fprintln(opts.stderr, "scribe: the full-screen UI needs a terminal; use --line for scripts")
		return 2
	}
	session, err := tui.OpenSession(in, opts.stdout)
	if err != nil {
		fmt.Fprintf(opts.stderr, "tui: %v\n", err)
		return 1
	}

	tui.Loading(session, "OPENING YOUR LIBRARY", "local database · no account needed")
	st, err := openAppStore(opts.dbPath)
	if err != nil {
		_ = session.Close()
		fmt.Fprintf(opts.stderr, "database: %v\n", err)
		return 1
	}
	defer func() { _ = st.Close() }()
	defer func() { _ = session.Close() }()

	if err := applyTheme(st, opts.theme); err != nil {
		fmt.Fprintf(opts.stderr, "theme: %v\n", err)
		return 1
	}

	engineReady := engineAvailable(opts.enginePath)
	settings := tui.GameSettings{
		Mode:        opts.mode,
		Level:       opts.level,
		PlayerColor: opts.color,
	}
	state := stateHome
	drillPreselect := false
	switch opts.start {
	case startPlay:
		state = stateSetup
	case startSprint:
		state = stateSprint
	case startDaily:
		state = stateDaily
	}

	for {
		switch state {
		case stateHome:
			choice, err := tui.Home(session, homeOptions(st, engineReady, opts.enginePath, settings.Level))
			if err != nil {
				fmt.Fprintf(opts.stderr, "tui: %v\n", err)
				return 1
			}
			switch choice {
			case tui.ChoiceFreePlay:
				settings.Mode = tui.ModeFreePlay
				state = stateSetup
			case tui.ChoiceScoreSheet:
				settings.Mode = tui.ModeScoreSheet
				state = stateSetup
			case tui.ChoiceSprint:
				state = stateSprint
			case tui.ChoiceDaily:
				state = stateDaily
			case tui.ChoiceDrill:
				drillPreselect = false
				state = stateDrill
			case tui.ChoiceProgress:
				state = stateProgress
			case tui.ChoiceTheme:
				state = stateTheme
			case tui.ChoiceQuit:
				return 0
			}

		case stateSetup:
			chosen, start, err := tui.Setup(session, tui.SetupOptions{
				Mode:        settings.Mode,
				Level:       settings.Level,
				PlayerColor: settings.PlayerColor,
				EngineReady: engineReady,
				EnginePath:  opts.enginePath,
			})
			if errors.Is(err, tui.ErrQuit) {
				return 0
			}
			if err != nil {
				fmt.Fprintf(opts.stderr, "tui: %v\n", err)
				return 1
			}
			if !start {
				state = stateHome
				continue
			}
			settings = chosen
			action, updated, err := runGameLoop(session, st, settings, opts)
			settings = updated
			if err != nil {
				fmt.Fprintf(opts.stderr, "game: %v\n", err)
				return 1
			}
			switch action {
			case tui.GameOverSetup:
				state = stateSetup
			case tui.GameOverDrill:
				drillPreselect = true
				state = stateDrill
			case tui.GameOverHome:
				state = stateHome
			case tui.GameOverQuit:
				return 0
			default:
				state = stateHome
			}

		case stateSprint:
			action, err := runSprintApp(session, st, opts)
			if err != nil {
				fmt.Fprintf(opts.stderr, "sprint: %v\n", err)
				return 1
			}
			if action == tui.SprintQuit {
				return 0
			}
			state = stateHome

		case stateDaily:
			action, err := runDailyApp(session, st, opts)
			if err != nil {
				fmt.Fprintf(opts.stderr, "daily: %v\n", err)
				return 1
			}
			if action == tui.DailyQuit {
				return 0
			}
			state = stateHome

		case stateDrill:
			if err := runDrillApp(session, st, opts, drillPreselect); err != nil {
				if errors.Is(err, tui.ErrQuit) {
					return 0
				}
				fmt.Fprintf(opts.stderr, "drill: %v\n", err)
				return 1
			}
			drillPreselect = false
			state = stateHome

		case stateProgress:
			stats, err := st.Progress(time.Now())
			if err != nil {
				_ = tui.Notice(session, "PROGRESS UNAVAILABLE", err.Error())
			} else if err := tui.ProgressScreen(session, progress.Build(stats)); err != nil {
				fmt.Fprintf(opts.stderr, "tui: %v\n", err)
				return 1
			}
			state = stateHome

		case stateTheme:
			previous := tui.CurrentTheme()
			chosen, err := tui.ThemePicker(session, previous)
			if err != nil {
				if errors.Is(err, tui.ErrQuit) {
					return 0
				}
				fmt.Fprintf(opts.stderr, "tui: %v\n", err)
				return 1
			}
			if chosen != previous {
				if err := st.SetSetting(themeSettingKey, chosen); err != nil {
					_ = tui.Notice(session, "THEME NOT SAVED", err.Error())
				}
			}
			state = stateHome
		}
	}
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func openAppStore(path string) (*store.Store, error) {
	if path == "" {
		var err error
		path, err = store.DefaultPath()
		if err != nil {
			return nil, err
		}
	}
	return store.Open(path)
}

func homeOptions(st *store.Store, engineReady bool, enginePath string, level int) tui.HomeOptions {
	stats := ""
	newPlayer := true
	if p, err := st.Progress(time.Now()); err == nil {
		if p.Current.Accepted > 0 || p.Current.GamesCompleted > 0 || p.Current.DrillSessions > 0 {
			parts := make([]string, 0, 3)
			if p.Current.Accepted > 0 {
				parts = append(parts, fmt.Sprintf("30d exact %.0f%%", p.Current.ExactRate()*100))
			}
			if p.Current.GamesCompleted > 0 {
				parts = append(parts, fmt.Sprintf("%d %s", p.Current.GamesCompleted, plural(p.Current.GamesCompleted, "game", "games")))
			}
			if p.Current.DrillSessions > 0 {
				parts = append(parts, fmt.Sprintf("%d %s", p.Current.DrillSessions, plural(p.Current.DrillSessions, "drill", "drills")))
			}
			stats = strings.Join(parts, " · ")
			newPlayer = false
		}
	}
	if best, err := st.SprintBest(); err == nil && best > 0 {
		if stats != "" {
			stats += " · "
		}
		stats += fmt.Sprintf("sprint best %d", best)
		newPlayer = false
	}
	if streak, err := st.DailyStreak(time.Now().Format("2006-01-02")); err == nil && streak > 0 {
		if stats != "" {
			stats += " · "
		}
		stats += fmt.Sprintf("daily %dd streak", streak)
		newPlayer = false
	}
	if stats == "" {
		stats = "No games yet"
	}

	engineLine := "Stockfish ready"
	if engineReady {
		engineLine = fmt.Sprintf("Stockfish ready · next game level %d", level)
	} else {
		if enginePath == "" {
			enginePath = engine.DefaultPath
		}
		engineLine = "Stockfish missing at " + enginePath + " — Free Play needs it."
	}
	return tui.HomeOptions{Stats: stats, Engine: engineLine, NewPlayer: newPlayer}
}

func engineAvailable(path string) bool {
	if path == "" {
		path = engine.DefaultPath
	}
	if strings.ContainsAny(path, `/\`) {
		info, err := os.Stat(path)
		return err == nil && !info.IsDir()
	}
	_, err := exec.LookPath(path)
	return err == nil
}
