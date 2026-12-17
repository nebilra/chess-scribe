package gui

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/engine"
	"github.com/patrix/chess-scribe/internal/game"
	"github.com/patrix/chess-scribe/internal/progress"
	"github.com/patrix/chess-scribe/internal/session"
	"github.com/patrix/chess-scribe/internal/store"
)

type gameSession struct {
	token     int
	play      *session.Play
	engine    EngineClient
	engineMu  chan struct{}
	engineWG  sync.WaitGroup
	sessionID int64
	settle    settleBinding
	closed    bool
}

func (a *App) nextTokenLocked() int {
	a.tokenSeq++
	return a.tokenSeq
}

func (a *App) stopGameSettleLocked(gs *gameSession) {
	gs.settle.stop()
}

func (a *App) syncGameSettleLocked(gs *gameSession, settle session.SettleState) {
	gs.settle.sync(gs.token, settle, a.gameSettleExpired)
}

func (a *App) gameSettleExpired(token int, gen uint64) {
	a.mu.Lock()
	if a.closed {
		a.mu.Unlock()
		return
	}
	gs := a.game
	if gs == nil || gs.token != token || gs.closed || a.screen != ScreenGame {
		a.mu.Unlock()
		return
	}
	handled := gs.play.Settle(gen)
	if handled {
		a.syncGameLocked(gs)
	}
	a.mu.Unlock()
	if handled {
		a.publish()
	}
}

func (a *App) cleanupGame(gs *gameSession) {
	if gs == nil {
		return
	}
	a.bgWG.Add(1)
	go func() {
		defer a.bgWG.Done()
		gs.engineWG.Wait()
		if gs.engine != nil {
			_ = gs.engine.Close()
		}
	}()
}

// SetupStart begins a game using the current setup choices.
func (a *App) SetupStart() State {
	a.mu.Lock()
	if !a.engineReady {
		a.setupMessage = "Stockfish is required for games. Install it or pass --engine PATH."
		a.mu.Unlock()
		return a.publish()
	}
	a.setupMessage = ""
	a.startGameLocked(a.settings)
	a.mu.Unlock()
	return a.publish()
}

func (a *App) startGameLocked(settings gameSettings) *gameSession {
	if _, ok := engine.ProfileForLevel(settings.Level); !ok {
		settings.Level = engine.DefaultLevel
	}
	if settings.Mode != ModeScoreSheet {
		settings.Mode = ModeFreePlay
	}
	if settings.Color != chess.Black {
		settings.Color = chess.White
	}
	a.settings = settings

	g := game.NewStandard()
	if strings.TrimSpace(a.opts.FEN) != "" {
		var err error
		g, err = game.New(strings.Join(strings.Fields(a.opts.FEN), " "))
		if err != nil {
			a.notice = &NoticeView{Title: "INVALID POSITION", Message: err.Error()}
			a.screen = ScreenHome
			return nil
		}
	}

	eng, err := a.opts.EngineFactory(a.enginePath, settings.Level)
	if err != nil {
		a.notice = &NoticeView{Title: "STOCKFISH UNAVAILABLE", Message: err.Error()}
		a.screen = ScreenHome
		return nil
	}

	sessionID, err := a.st.StartSession(store.Session{
		Mode:        "play",
		Variant:     session.ModeVariant(settings.Mode),
		PlayerColor: session.PlayerColorName(settings.Color),
		Level:       settings.Level,
		StartFEN:    g.FEN(),
	})
	if err != nil {
		_ = eng.Close()
		a.notice = &NoticeView{Title: "GAME UNAVAILABLE", Message: err.Error()}
		a.screen = ScreenHome
		return nil
	}

	gs := &gameSession{
		token:     a.nextTokenLocked(),
		engine:    eng,
		engineMu:  make(chan struct{}, 1),
		sessionID: sessionID,
	}
	gs.play = session.NewPlay(session.PlayConfig{
		Mode:             settings.Mode,
		Level:            settings.Level,
		PlayerColor:      settings.Color,
		Game:             g,
		EngineConfigured: eng != nil,
		Record:           func(sub store.Submission) error { return a.st.Record(sessionID, sub) },
		RecordTakeback:   func(ply int) error { return a.st.RecordTakeback(sessionID, ply) },
		Now:              func() time.Time { return a.now() },
	})
	a.game = gs
	a.gameOver = nil
	a.notice = nil
	a.screen = ScreenGame
	a.syncGameLocked(gs)
	return gs
}

// syncGameLocked reconciles adapter work (settle timer, engine requests) with
// the session's state and finishes the game when it has ended.
func (a *App) syncGameLocked(gs *gameSession) {
	if gs == nil || gs.closed || a.game != gs {
		return
	}
	if err := gs.play.Fatal(); err != nil {
		a.fatalGameLocked(gs, err)
		return
	}
	if gs.play.Abandoned() {
		a.abandonGameToHomeLocked(gs)
		return
	}
	if gs.play.Finished() {
		a.showGameOverLocked(gs)
		return
	}
	state := gs.play.State()
	a.syncGameSettleLocked(gs, state.Settle)
	if req, ok := gs.play.PendingEngine(); ok {
		a.spawnEngineRequestLocked(gs, false, req.ID, 0, req.Position)
	}
	if req, ok := gs.play.PendingHint(); ok {
		a.spawnEngineRequestLocked(gs, true, req.ID, req.Ply, req.Position)
	}
}

func (a *App) spawnEngineRequestLocked(gs *gameSession, hint bool, id, ply int, pos *chess.Position) {
	if gs.engine == nil {
		a.handleEngineResult(gs.token, hint, id, ply, nil, errors.New("engine: not configured"))
		return
	}
	token := gs.token
	gs.engineWG.Add(1)
	go func() {
		defer gs.engineWG.Done()
		gs.engineMu <- struct{}{}
		move, err := gs.engine.BestMove(pos)
		<-gs.engineMu
		a.handleEngineResult(token, hint, id, ply, move, err)
	}()
}

func (a *App) handleEngineResult(token int, hint bool, id, ply int, move *chess.Move, err error) {
	a.mu.Lock()
	if a.closed || a.screen != ScreenGame || a.game == nil || a.game.token != token || a.game.closed {
		a.mu.Unlock()
		return
	}
	gs := a.game
	if hint {
		gs.play.HintDone(id, move, err)
	} else {
		gs.play.EngineDone(id, move, err)
	}
	a.syncGameLocked(gs)
	a.mu.Unlock()
	a.publish()
}

// GameSetBuffer accepts the current text in the input box.
func (a *App) GameSetBuffer(text string) State {
	a.mu.Lock()
	if gs := a.game; gs != nil && !gs.closed && a.screen == ScreenGame {
		gs.play.SetBuffer(text)
		a.syncGameLocked(gs)
	}
	a.mu.Unlock()
	return a.publish()
}

// GameSubmit submits the current buffer immediately.
func (a *App) GameSubmit() State {
	a.mu.Lock()
	if gs := a.game; gs != nil && a.screen == ScreenGame && !gs.closed {
		gs.play.Submit()
		a.syncGameLocked(gs)
	}
	a.mu.Unlock()
	return a.publish()
}

// GamePendingAnswer answers a correction or ambiguity prompt.
func (a *App) GamePendingAnswer(yes bool) State {
	a.mu.Lock()
	if gs := a.game; gs != nil && a.screen == ScreenGame && !gs.closed {
		gs.play.PendingAnswer(yes)
		a.syncGameLocked(gs)
	}
	a.mu.Unlock()
	return a.publish()
}

// GameHint asks for the next hint level in Free Play.
func (a *App) GameHint() State {
	a.mu.Lock()
	if gs := a.game; gs != nil && a.screen == ScreenGame && !gs.closed {
		gs.play.Hint()
		a.syncGameLocked(gs)
	}
	a.mu.Unlock()
	return a.publish()
}

// GameTakeBack reverts the player's last move in Free Play.
func (a *App) GameTakeBack() State {
	a.mu.Lock()
	if gs := a.game; gs != nil && a.screen == ScreenGame && !gs.closed {
		gs.play.TakeBack()
		a.syncGameLocked(gs)
	}
	a.mu.Unlock()
	return a.publish()
}

// GameRecall recalls the previous input when the buffer is empty.
func (a *App) GameRecall() State {
	a.mu.Lock()
	if gs := a.game; gs != nil && a.screen == ScreenGame && !gs.closed {
		gs.play.Recall()
		a.syncGameLocked(gs)
	}
	a.mu.Unlock()
	return a.publish()
}

// GamePause opens the pause menu.
func (a *App) GamePause() State {
	a.mu.Lock()
	if gs := a.game; gs != nil && a.screen == ScreenGame && !gs.closed {
		gs.play.Pause()
		a.syncGameLocked(gs)
	}
	a.mu.Unlock()
	return a.publish()
}

func pauseOptions(play *session.Play) []PauseOption {
	options := play.PauseOptions()
	out := make([]PauseOption, 0, len(options))
	for _, option := range options {
		out = append(out, PauseOption{
			Action:  option.Action,
			Label:   option.Label,
			Enabled: option.Enabled,
			Danger:  option.Danger,
		})
	}
	return out
}

// GamePauseAction invokes one action from the pause menu.
func (a *App) GamePauseAction(action string) State {
	a.mu.Lock()
	if gs := a.game; gs != nil && a.screen == ScreenGame && !gs.closed {
		gs.play.PauseAction(action)
		a.syncGameLocked(gs)
	}
	a.mu.Unlock()
	return a.publish()
}

// GameConfirm answers the resign or quit confirmation prompt.
func (a *App) GameConfirm(yes bool) State {
	a.mu.Lock()
	if gs := a.game; gs != nil && a.screen == ScreenGame && !gs.closed {
		gs.play.Confirm(yes)
		a.syncGameLocked(gs)
	}
	a.mu.Unlock()
	return a.publish()
}

func (a *App) gameViewLocked(gs *gameSession) *GameView {
	state := gs.play.State()
	stats := StatsView{
		Accepted:   state.Stats.Accepted,
		Exact:      state.Stats.Exact,
		Errors:     state.Stats.Errors,
		BestStreak: state.Stats.BestStreak,
		Strikes:    state.Strikes,
		Hints:      state.HintsUsed,
	}
	view := &GameView{
		Mode:         state.Mode,
		ModeLabel:    session.ModeLabel(state.Mode),
		Level:        state.Level,
		PlayerColor:  colorWord(state.PlayerColor),
		Flipped:      state.Flipped,
		Board:        gameBoard(gs.play.Game(), state.Flipped, state.HintFrom, state.HintTo),
		History:      historyView(gs.play.Game()),
		Input:        state.Buffer,
		Message:      state.Message,
		MessageStyle: string(state.MessageStyle),
		HintText:     state.HintText,
		EngineText:   state.EngineText,
		Thinking:     state.Thinking,
		Strikes:      state.Strikes,
		MaxStrikes:   state.MaxStrikes,
		Stats:        stats,
		Paused:       state.Paused,
		Confirm:      state.Confirm,
		PauseOptions: pauseOptions(gs.play),
		Over:         state.Over,
		HintLevel:    state.HintLevel,
		MaxHints:     state.MaxHints,
		PlayerTurn:   state.PlayerTurn,
		CanAct:       state.CanAct,
	}
	if state.PendingKind != "" {
		view.Pending = &PendingView{Kind: state.PendingKind}
	}
	return view
}

func (a *App) fatalGameLocked(gs *gameSession, err error) {
	if gs == nil || gs.closed {
		return
	}
	gs.play.Abandon()
	state := gs.play.State()
	if gs.sessionID != 0 {
		_ = a.st.EndGame(gs.sessionID, "abandoned", state.Strikes)
	}
	a.stopGameSettleLocked(gs)
	gs.closed = true
	if a.game == gs {
		a.game = nil
	}
	a.cleanupGame(gs)
	a.notice = &NoticeView{Title: "GAME STOPPED", Message: err.Error()}
	a.screen = ScreenHome
	a.gameOver = nil
}

func (a *App) abandonGameToHomeLocked(gs *gameSession) {
	if gs == nil || gs.closed {
		return
	}
	gs.play.Abandon()
	state := gs.play.State()
	if gs.sessionID != 0 {
		_ = a.st.EndGame(gs.sessionID, "abandoned", state.Strikes)
	}
	a.stopGameSettleLocked(gs)
	gs.closed = true
	if a.game == gs {
		a.game = nil
	}
	a.cleanupGame(gs)
	a.screen = ScreenHome
	a.gameOver = nil
}

func (a *App) showGameOverLocked(gs *gameSession) {
	if gs == nil || gs.closed {
		return
	}
	state := gs.play.State()
	reason := state.FinishReason
	result := state.FinishResult
	finalResult := result
	if finalResult == "" {
		finalResult = "abandoned"
	}
	a.stopGameSettleLocked(gs)

	note := ""
	if err := a.st.EndGame(gs.sessionID, finalResult, state.Strikes); err != nil {
		note = "log: " + err.Error()
	}
	if err := gs.play.RecordError(); err != nil {
		note = "log: " + err.Error()
	}

	g := gs.play.Game()
	pgnPath, pgnErr := "", ""
	if a.opts.PGNPath != "" && len(g.History()) > 0 && finalResult != "abandoned" {
		text, err := g.PGN(game.PGNInfo{PlayerColor: state.PlayerColor, Level: state.Level, Result: finalResult})
		if err != nil {
			pgnErr = err.Error()
		} else if err := os.WriteFile(a.opts.PGNPath, []byte(text), 0o644); err != nil {
			pgnErr = err.Error()
		} else {
			pgnPath = a.opts.PGNPath
		}
	}

	summary, err := a.st.Summary(gs.sessionID)
	if err != nil {
		summary = store.Summary{}
	}
	classes := make([]ClassCount, 0, len(summary.Classes))
	for _, class := range summary.Classes {
		classes = append(classes, ClassCount{Label: progress.ClassLabel(class.Class), Count: class.Count})
	}
	replayable, err := a.st.SessionReplayable(gs.sessionID)
	if err != nil {
		replayable = false
	}

	stats := StatsView{
		Accepted:   state.Stats.Accepted,
		Exact:      state.Stats.Exact,
		Errors:     state.Stats.Errors,
		BestStreak: state.Stats.BestStreak,
		Strikes:    state.Strikes,
		Hints:      state.HintsUsed,
	}
	nextLevel, coach := session.LevelCoach(state.Mode, finalResult, stats.Accepted, stats.Errors, stats.Strikes, stats.Hints, state.Level)
	title, subtitle := session.GameOverText(reason, finalResult, state.Mode, state.Level, state.PlayerColor)
	headline, resultWord := title, ""
	if idx := strings.Index(title, " — "); idx >= 0 {
		headline = title[:idx]
		resultWord = title[idx+len(" — "):]
	}

	sharedMistakes := session.GroupMistakes(state.Mistakes)
	grouped := make([]GroupedMistake, 0, len(sharedMistakes))
	for _, item := range sharedMistakes {
		grouped = append(grouped, GroupedMistake{Typed: item.Typed, Correct: item.Correct, Note: item.Note, Count: item.Count})
	}
	actions := []ActionView{
		{Action: "rematch", Label: "Rematch", Hint: "Enter", Primary: true},
	}
	if replayable {
		actions = append(actions, ActionView{Action: "drill", Label: "Error replay drills", Hint: "d"})
	}
	if nextLevel > 0 {
		actions = append(actions, ActionView{Action: "level", Label: fmt.Sprintf("Level %d", nextLevel), Hint: "l"})
	}
	actions = append(actions,
		ActionView{Action: "setup", Label: "New setup", Hint: "n"},
		ActionView{Action: "home", Label: "Home", Hint: "h"},
		ActionView{Action: "quit", Label: "Quit", Hint: "q", Danger: true},
	)

	a.gameOver = &GameOverView{
		Mode:           state.Mode,
		ModeLabel:      session.ModeLabel(state.Mode),
		Level:          state.Level,
		PlayerColor:    colorWord(state.PlayerColor),
		Flipped:        state.Flipped,
		Board:          gameBoard(g, state.Flipped, chess.NoSquare, chess.NoSquare),
		Title:          title,
		Headline:       headline,
		Result:         resultWord,
		Subtitle:       subtitle,
		Stats:          stats,
		Mistakes:       grouped,
		Classes:        classes,
		DrillAvailable: replayable,
		NextLevel:      nextLevel,
		Coach:          coach,
		PGNPath:        pgnPath,
		PGNErr:         pgnErr,
		Note:           note,
		Actions:        actions,
	}
	a.screen = ScreenGameOver
	gs.closed = true
	if a.game == gs {
		a.game = nil
	}
	a.cleanupGame(gs)
}

// GameOverAction handles a choice on the result screen.
func (a *App) GameOverAction(action string) State {
	a.mu.Lock()
	quit := false
	if a.screen == ScreenGameOver && a.gameOver != nil {
		over := a.gameOver
		settings := gameSettings{
			Mode:  over.Mode,
			Level: over.Level,
			Color: chess.White,
		}
		if over.PlayerColor == "black" {
			settings.Color = chess.Black
		}
		switch strings.ToLower(action) {
		case "rematch":
			a.gameOver = nil
			a.startGameLocked(settings)
		case "level":
			level := over.NextLevel
			if level < 1 {
				level = over.Level + 1
			}
			if level > 12 {
				level = 12
			}
			settings.Level = level
			a.gameOver = nil
			a.startGameLocked(settings)
		case "drill":
			if over.DrillAvailable {
				a.gameOver = nil
				a.openDrillSetupLocked(true)
			}
		case "setup":
			a.gameOver = nil
			a.setupMessage = ""
			a.screen = ScreenSetup
		case "home":
			a.goHomeLocked()
		case "quit":
			quit = true
		}
	}
	if quit {
		snap := a.stateUnlockedForReturn()
		a.mu.Unlock()
		a.requestQuit()
		return snap
	}
	a.mu.Unlock()
	return a.publish()
}
