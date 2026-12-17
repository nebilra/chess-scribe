package main

import (
	"fmt"
	"strings"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/engine"
	"github.com/patrix/chess-scribe/internal/game"
	"github.com/patrix/chess-scribe/internal/progress"
	"github.com/patrix/chess-scribe/internal/session"
	"github.com/patrix/chess-scribe/internal/store"
	"github.com/patrix/chess-scribe/internal/ui/tui"
)

func runGameLoop(session *tui.Session, st *store.Store, settings tui.GameSettings, opts appOptions) (tui.GameOverAction, tui.GameSettings, error) {
	for {
		action, err := runOneGame(session, st, settings, opts)
		if err != nil {
			return tui.GameOverHome, settings, err
		}
		if action == tui.GameOverLevel {
			if settings.Level < 12 {
				settings.Level++
			}
			continue
		}
		if action != tui.GameOverRematch {
			return action, settings, nil
		}
	}
}

func runOneGame(session *tui.Session, st *store.Store, settings tui.GameSettings, opts appOptions) (tui.GameOverAction, error) {
	g := game.NewStandard()
	if opts.fen != "" {
		var err error
		g, err = game.New(strings.Join(strings.Fields(opts.fen), " "))
		if err != nil {
			_ = tui.Notice(session, "INVALID POSITION", err.Error())
			return tui.GameOverHome, nil
		}
	}
	player := settings.PlayerColor

	tui.Loading(session, "STARTING STOCKFISH", fmt.Sprintf("level %d · preparing a game", settings.Level))
	eng, err := engine.New(opts.enginePath, settings.Level)
	if err != nil {
		_ = tui.Notice(session, "STOCKFISH UNAVAILABLE", err.Error())
		return tui.GameOverHome, nil
	}
	defer func() { _ = eng.Close() }()

	variant := "free"
	if settings.Mode == tui.ModeScoreSheet {
		variant = "score-sheet"
	}
	sessionID, err := st.StartSession(store.Session{
		Mode:        "play",
		Variant:     variant,
		PlayerColor: strings.ToLower(colorName(player)),
		Level:       settings.Level,
		StartFEN:    g.FEN(),
	})
	if err != nil {
		return tui.GameOverHome, err
	}

	var recordErr error
	record := func(sub store.Submission) error {
		err := st.Record(sessionID, sub)
		if err != nil {
			recordErr = err
		}
		return err
	}

	outcome, playErr := tui.Play(session, g, tui.PlayConfig{
		Mode:           settings.Mode,
		Level:          settings.Level,
		PlayerColor:    player,
		NoPixel:        opts.noPixel,
		BestMove:       eng.BestMove,
		Record:         record,
		RecordTakeback: func(ply int) error { return st.RecordTakeback(sessionID, ply) },
	})
	note := ""
	result := outcome.Result
	if result == "" {
		result = "abandoned"
	}
	if err := st.EndGame(sessionID, result, outcome.Stats.Strikes); err != nil {
		note = "log: " + err.Error()
	}
	if recordErr != nil {
		note = "log: " + recordErr.Error()
	}
	if playErr != nil {
		_ = tui.Notice(session, "GAME STOPPED", playErr.Error())
		return tui.GameOverHome, nil
	}
	switch outcome.Action {
	case tui.PlayHome:
		return tui.GameOverHome, nil
	case tui.PlayQuit:
		return tui.GameOverQuit, nil
	}

	pgnPath, pgnErr := "", ""
	if opts.pgnPath != "" && len(g.History()) > 0 && outcome.Result != "abandoned" {
		if err := writePGN(opts.pgnPath, g, player, settings.Level, outcome.Result); err != nil {
			pgnErr = err.Error()
		} else {
			pgnPath = opts.pgnPath
		}
	}

	summary, err := st.Summary(sessionID)
	if err != nil {
		summary = store.Summary{}
	}
	classes := make([]tui.ClassCount, 0, len(summary.Classes))
	for _, class := range summary.Classes {
		classes = append(classes, tui.ClassCount{
			Label: progress.ClassLabel(class.Class),
			Count: class.Count,
		})
	}

	replayable, err := st.SessionReplayable(sessionID)
	if err != nil {
		replayable = false
	}
	nextLevel, coach := levelCoach(outcome, settings)
	title, subtitle := gameOverText(outcome, settings, player)
	return tui.GameOver(session, tui.GameOverOptions{
		Game:           g,
		Mode:           settings.Mode,
		Level:          settings.Level,
		Pixel:          tui.PixelEnabled(opts.noPixel),
		Flipped:        outcome.Flipped,
		Player:         player,
		Title:          title,
		Subtitle:       subtitle,
		Stats:          outcome.Stats,
		Mistakes:       outcome.Mistakes,
		Classes:        classes,
		DrillAvailable: replayable,
		NextLevel:      nextLevel,
		Coach:          coach,
		PGNPath:        pgnPath,
		PGNErr:         pgnErr,
		Note:           note,
	})
}

func levelCoach(outcome tui.PlayOutcome, settings tui.GameSettings) (int, string) {
	return session.LevelCoach(settings.Mode.SessionMode(), outcome.Result,
		outcome.Stats.Accepted, outcome.Stats.Errors, outcome.Stats.Strikes,
		outcome.Stats.Hints, settings.Level)
}

func gameOverText(outcome tui.PlayOutcome, settings tui.GameSettings, player chess.Color) (string, string) {
	return session.GameOverText(outcome.Reason, outcome.Result, settings.Mode.SessionMode(), settings.Level, player)
}
