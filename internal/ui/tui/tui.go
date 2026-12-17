// Package tui is the raw-terminal front end. It owns key handling and
// rendering; game and notation rules live in internal/session.
package tui

import (
	"errors"
	"io"
	"time"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/game"
	"github.com/patrix/chess-scribe/internal/session"
)

// EngineFunc returns the engine's move for a position.
type EngineFunc func(*chess.Position) (*chess.Move, error)

// Recorder persists one prepared submission.
type Recorder = session.Recorder

const MaxStrikes = session.MaxStrikes

type engineResult struct {
	id   int
	ply  int
	move *chess.Move
	err  error
}

// PlayConfig describes one game. The caller owns the game, engine, and store.
type PlayConfig struct {
	Mode           GameMode
	Level          int
	PlayerColor    chess.Color
	NoPixel        bool
	BestMove       EngineFunc
	Record         session.Recorder
	RecordTakeback func(int) error
}

// PlayAction says where the game screen should return to.
type PlayAction int

const (
	PlayFinished PlayAction = iota
	PlayHome
	PlayQuit
)

// GameStats is the in-game tally shown on the result screen.
type GameStats struct {
	Accepted   int
	Exact      int
	Errors     int
	BestStreak int
	Strikes    int
	Hints      int
}

// Mistake is one typed entry with its canonical form, for the result review.
type Mistake = session.Mistake

// PlayOutcome is returned when the game screen closes.
type PlayOutcome struct {
	Action   PlayAction
	Reason   string
	Result   string
	Stats    GameStats
	Flipped  bool
	Mistakes []Mistake
}

// Play runs one game on an already-open session and returns to the caller
// instead of leaving the terminal.
func Play(screen *Session, g *game.Game, cfg PlayConfig) (PlayOutcome, error) {
	if screen == nil || g == nil {
		return PlayOutcome{}, errors.New("tui: no session or game")
	}
	mode := session.ModeFreePlay
	if cfg.Mode == ModeScoreSheet {
		mode = session.ModeScoreSheet
	}
	play := session.NewPlay(session.PlayConfig{
		Mode:             mode,
		Level:            cfg.Level,
		PlayerColor:      cfg.PlayerColor,
		Game:             g,
		EngineConfigured: cfg.BestMove != nil,
		Record:           cfg.Record,
		RecordTakeback:   cfg.RecordTakeback,
	})

	pixel := !cfg.NoPixel && pixelCapable()
	historyScroll := 0
	historyAuto := true
	pauseIndex := 0
	spinnerFrame := 0
	action := PlayFinished
	engineCh := make(chan engineResult, 1)
	hintCh := make(chan engineResult, 1)
	engineMu := make(chan struct{}, 1)
	keyCh := screen.Keys()
	settle := NewSettleTimer(0)
	var settleGen uint64

	syncSettle := func() {
		state := play.State()
		if !state.Settle.Active {
			settle.Stop()
			settleGen = 0
			return
		}
		if settleGen == state.Settle.Gen {
			return
		}
		settle.Stop()
		settleGen = state.Settle.Gen
		delay := time.Until(state.Settle.At)
		if delay < 0 {
			delay = 0
		}
		settle.ResetAfter(delay)
	}

	spawn := func(hint bool, id, ply int, pos *chess.Position, ch chan<- engineResult) {
		go func() {
			engineMu <- struct{}{}
			move, err := cfg.BestMove(pos)
			<-engineMu
			ch <- engineResult{id: id, ply: ply, move: move, err: err}
		}()
	}

	syncPlay := func() {
		syncSettle()
		if req, ok := play.PendingEngine(); ok {
			spawn(false, req.ID, 0, req.Position, engineCh)
		}
		if req, ok := play.PendingHint(); ok {
			spawn(true, req.ID, req.Ply, req.Position, hintCh)
		}
	}

	ended := func() bool {
		state := play.State()
		return state.Finished || state.Abandoned || state.Over || play.Fatal() != nil
	}

	var helpBackdrop func(width, height int) *canvas
	viewFor := func(w, h int, withPause bool) viewState {
		state := play.State()
		var pause *pauseView
		if withPause {
			switch {
			case state.Confirm == "resign":
				pause = &pauseView{
					Title:  "RESIGN",
					Prompt: "Resign this game?\nIt counts as a loss. [y/N]",
				}
			case state.Confirm == "quit":
				pause = &pauseView{
					Title:  "QUIT GAME",
					Prompt: "Quit to the menu?\nThis game will be abandoned. [y/N]",
				}
			case state.Paused:
				options := play.PauseOptions()
				rows := make([]pauseOption, 0, len(options))
				for _, option := range options {
					rows = append(rows, pauseOption{Label: option.Label, Enabled: option.Enabled, Danger: option.Danger})
				}
				pause = &pauseView{
					Title:   "PAUSED",
					Options: rows,
					Index:   pauseIndex,
				}
			}
		}
		return viewState{
			width:         w,
			height:        h,
			game:          g,
			mode:          cfg.Mode,
			level:         cfg.Level,
			pixel:         pixel,
			flipped:       state.Flipped,
			player:        state.PlayerColor,
			playerKnown:   true,
			thinking:      state.Thinking,
			spinner:       spinnerFrames[spinnerFrame%len(spinnerFrames)],
			strikes:       state.Strikes,
			maxStrikes:    state.MaxStrikes,
			buffer:        state.Buffer,
			message:       state.Message,
			messageStyle:  styleFromSession(state.MessageStyle),
			hintText:      state.HintText,
			engineText:    state.EngineText,
			hintFrom:      state.HintFrom,
			hintTo:        state.HintTo,
			stats:         state.Stats,
			historyScroll: historyScroll,
			historyAuto:   historyAuto,
			pending:       state.PendingKind != "",
			pause:         pause,
		}
	}
	helpBackdrop = func(w, h int) *canvas {
		return renderCanvas(viewFor(w, h, false))
	}

	render := func() {
		w, h := screen.Size()
		_, _ = io.WriteString(screen.output, renderView(viewFor(w, h, true)))
	}

	scrollHistory := func(delta int) {
		w, h := screen.Size()
		l := computeLayout(w, h)
		visible := historyVisible(l)
		rows := (len(g.History()) + 1) / 2
		offset, maxScroll := historyWindow(rows, visible, historyScroll, historyAuto)
		offset += delta
		if offset < 0 {
			offset = 0
		}
		if offset > maxScroll {
			offset = maxScroll
		}
		historyScroll = offset
		historyAuto = offset >= maxScroll
	}

	handlePause := func(k Key) {
		state := play.State()
		if state.Confirm != "" {
			switch {
			case k.Code == KeyRune && (k.Rune == 'y' || k.Rune == 'Y'):
				confirm := state.Confirm
				play.Confirm(true)
				if confirm == "quit" {
					action = PlayHome
				}
			case k.Code == KeyEsc || (k.Code == KeyRune && (k.Rune == 'n' || k.Rune == 'N')):
				play.Confirm(false)
			}
			syncPlay()
			return
		}
		options := play.PauseOptions()
		switch k.Code {
		case KeyEsc:
			play.PauseAction("resume")
			syncPlay()
			return
		case KeyUp:
			pauseIndex--
		case KeyDown:
			pauseIndex++
		case KeyRune:
			switch k.Rune {
			case 'k', 'K':
				pauseIndex--
			case 'j', 'J':
				pauseIndex++
			default:
				return
			}
		case KeyEnter:
			if pauseIndex < 0 || pauseIndex >= len(options) || !options[pauseIndex].Enabled {
				return
			}
			option := options[pauseIndex]
			if option.Action == "help" {
				_ = openHelp(screen, helpBackdrop)
				return
			}
			play.PauseAction(option.Action)
			syncPlay()
			return
		default:
			return
		}
		if pauseIndex < 0 {
			pauseIndex = 0
		}
		if pauseIndex >= len(options) {
			pauseIndex = len(options) - 1
		}
	}

	handleKey := func(k Key) {
		switch k.Code {
		case KeyCtrlC, KeyCtrlD:
			action = PlayQuit
			return
		}
		state := play.State()
		if state.Paused || state.Confirm != "" {
			handlePause(k)
			return
		}
		if state.PendingKind != "" {
			if k.Code == KeyRune {
				switch k.Rune {
				case 'y':
					play.PendingAnswer(true)
					syncPlay()
				case 'n':
					play.PendingAnswer(false)
					syncPlay()
				}
			}
			return
		}
		switch k.Code {
		case KeyEsc:
			play.Pause()
			pauseIndex = 0
			syncPlay()
			return
		case KeyPageUp:
			scrollHistory(-historyPage(screen))
			return
		case KeyPageDown:
			scrollHistory(historyPage(screen))
			return
		case KeyUp:
			play.Recall()
			syncPlay()
			return
		case KeyEnter:
			play.Submit()
			syncPlay()
			return
		case KeyBackspace:
			if state.Buffer != "" {
				play.SetBuffer(state.Buffer[:len(state.Buffer)-1])
			}
			syncPlay()
			return
		case KeyCtrlU:
			play.SetBuffer("")
			syncPlay()
			return
		case KeyRune:
		default:
			return
		}
		if k.Rune == '?' {
			play.Hint()
			syncPlay()
			return
		}
		if k.Rune == 'u' {
			play.TakeBack()
			syncPlay()
			return
		}
		if k.Rune < 32 || k.Rune > 126 {
			return
		}
		play.SetBuffer(state.Buffer + string(k.Rune))
		syncPlay()
	}

	syncPlay()
	render()

	ticker := time.NewTicker(110 * time.Millisecond)
	defer ticker.Stop()

	lastHistory := len(g.History())
	for action == PlayFinished && !ended() {
		renderNeeded := true
		select {
		case k, ok := <-keyCh:
			if !ok {
				action = PlayQuit
				continue
			}
			handleKey(k)
		case <-settle.C():
			play.Settle(settleGen)
			syncPlay()
		case <-ticker.C:
			state := play.State()
			if !state.Thinking {
				renderNeeded = false
				continue
			}
			spinnerFrame++
		case r := <-engineCh:
			play.EngineDone(r.id, r.move, r.err)
			syncPlay()
		case r := <-hintCh:
			play.HintDone(r.id, r.move, r.err)
			syncPlay()
		case <-screen.Resizes():
		}
		if len(g.History()) != lastHistory {
			historyAuto = true
			lastHistory = len(g.History())
		}
		if renderNeeded && action == PlayFinished && !ended() {
			render()
		}
	}
	if len(g.History()) != lastHistory {
		historyAuto = true
	}

	settle.Stop()
	engineMu <- struct{}{}
	<-engineMu

	state := play.State()
	fatal := play.Fatal()
	if action != PlayFinished || fatal != nil {
		play.Abandon()
	}

	outcome := PlayOutcome{
		Action: action,
		Stats: GameStats{
			Accepted:   state.Stats.Accepted,
			Exact:      state.Stats.Exact,
			Errors:     state.Stats.Errors,
			BestStreak: state.Stats.BestStreak,
			Strikes:    state.Strikes,
			Hints:      state.HintsUsed,
		},
		Flipped:  state.Flipped,
		Mistakes: append([]Mistake(nil), state.Mistakes...),
	}
	if action != PlayFinished {
		outcome.Reason = "abandoned"
		outcome.Result = "abandoned"
		return outcome, fatal
	}
	if fatal != nil {
		return outcome, fatal
	}
	if state.Abandoned {
		outcome.Reason = "abandoned"
		outcome.Result = "abandoned"
		return outcome, nil
	}
	if state.Finished {
		outcome.Reason = state.FinishReason
		outcome.Result = state.FinishResult
		return outcome, nil
	}
	outcome.Reason = session.BoardResultReason(g)
	outcome.Result = session.BoardResult(g, state.PlayerColor)
	return outcome, nil
}

func historyPage(session *Session) int {
	w, h := session.Size()
	return historyVisible(computeLayout(w, h))
}

func styleFromSession(s session.Style) style {
	switch s {
	case session.StyleDim:
		return styleDim
	case session.StyleAmber:
		return styleAmber
	case session.StyleRed:
		return styleRed
	case session.StyleCyan:
		return styleCyan
	case session.StyleGreen:
		return styleGreen
	default:
		return styleNone
	}
}
