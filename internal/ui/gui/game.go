package gui

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/complete"
	"github.com/patrix/chess-scribe/internal/engine"
	"github.com/patrix/chess-scribe/internal/game"
	"github.com/patrix/chess-scribe/internal/hint"
	"github.com/patrix/chess-scribe/internal/progress"
	"github.com/patrix/chess-scribe/internal/san"
	"github.com/patrix/chess-scribe/internal/store"
)

const MaxStrikes = 3

type tally struct {
	Accepted   int
	Exact      int
	Errors     int
	Streak     int
	BestStreak int
}

// add mirrors the session summary: accepted means the move was played, exact
// is its own count, and errors are every non-exact outcome including rejected
// and declined submissions. Only consecutive exact moves build a streak.
func (t *tally) add(res san.Result, declined bool) {
	switch {
	case declined || res.Outcome == san.Rejected:
		t.Errors++
		t.Streak = 0
	case res.Outcome == san.Exact:
		t.Accepted++
		t.Exact++
		t.Streak++
		if t.Streak > t.BestStreak {
			t.BestStreak = t.Streak
		}
	default:
		t.Accepted++
		t.Errors++
		t.Streak = 0
	}
}

type attempt struct {
	Typed      string
	Result     san.Result
	Declined   bool
	Keystrokes int
	Backspaces int
	MSFirstKey int
	MSTotal    int
	HintLevel  int
}

type mistake struct {
	Typed   string
	Correct string
	Note    string
}

type pendingChoice struct {
	yes        san.Result
	no         san.Result
	logYes     san.Result
	logNo      san.Result
	noPlays    bool
	typed      string
	keystrokes int
	backspaces int
	msFirstKey int
	msTotal    int
	hintLevel  int
}

type gameSession struct {
	token    int
	game     *game.Game
	engine   EngineClient
	engineMu chan struct{}
	engineWG sync.WaitGroup

	mode      string
	level     int
	player    chess.Color
	sessionID int64
	recordErr error

	flipped      bool
	buffer       string
	suffixGrace  bool
	message      string
	messageStyle string
	engineText   string
	hintText     string
	stats        tally
	mistakes     []mistake
	pastInputs   []string
	recallIndex  int
	pending      *pendingChoice

	engineBusy bool
	thinking   bool
	hintBusy   bool
	hintLevel  int
	hintsUsed  int
	hintMove   *chess.Move
	hintSAN    string
	hintPly    int
	hintFrom   chess.Square
	hintTo     chess.Square

	strikes      int
	paused       bool
	confirm      string
	finished     bool
	finishDone   bool
	finishReason string
	finishResult string

	attemptStart time.Time
	firstKey     time.Time
	keystrokes   int
	backspaces   int
	settleTimer  *time.Timer
	settleGen    int
	closed       bool
}

func maxStrikesForMode(mode string) int {
	if mode == ModeScoreSheet {
		return MaxStrikes
	}
	return 0
}

func (a *App) nextTokenLocked() int {
	a.tokenSeq++
	return a.tokenSeq
}

func (a *App) stopSettleLocked(gen *int, timer **time.Timer) {
	*gen = *gen + 1
	if *timer != nil {
		(*timer).Stop()
		*timer = nil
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

	variant := modeVariant(settings.Mode)
	sessionID, err := a.st.StartSession(store.Session{
		Mode:        "play",
		Variant:     variant,
		PlayerColor: colorWord(settings.Color),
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
		token:        a.nextTokenLocked(),
		game:         g,
		engine:       eng,
		engineMu:     make(chan struct{}, 1),
		mode:         settings.Mode,
		level:        settings.Level,
		player:       settings.Color,
		sessionID:    sessionID,
		flipped:      settings.Color == chess.Black,
		messageStyle: "none",
		hintPly:      -1,
		hintFrom:     chess.NoSquare,
		hintTo:       chess.NoSquare,
		attemptStart: time.Now(),
	}
	a.game = gs
	a.gameOver = nil
	a.notice = nil
	a.screen = ScreenGame
	if g.Turn() != gs.player {
		a.startEngineLocked(gs)
	} else {
		a.resetAttemptLocked(gs)
	}
	return gs
}

func (a *App) resetAttemptLocked(gs *gameSession) {
	gs.attemptStart = time.Now()
	gs.firstKey = time.Time{}
	gs.keystrokes = 0
	gs.backspaces = 0
	gs.suffixGrace = false
}

func attemptStats(gs *gameSession) (int, int, int, int) {
	msFirst := 0
	if !gs.firstKey.IsZero() {
		msFirst = int(gs.firstKey.Sub(gs.attemptStart).Milliseconds())
	}
	return gs.keystrokes, gs.backspaces, msFirst, int(time.Since(gs.attemptStart).Milliseconds())
}

func (a *App) logAttemptLocked(gs *gameSession, at attempt) error {
	res := at.Result
	outcome := res.Outcome
	if at.Declined {
		outcome = san.Rejected
	}
	resolved, canonical := "", ""
	if outcome != san.Rejected && res.Move != nil {
		resolved = (chess.UCINotation{}).Encode(gs.game.Position(), res.Move)
		canonical = res.CanonicalSAN
	}
	err := a.st.Record(gs.sessionID, store.Submission{
		Ply:          gs.game.Position().Ply(),
		FENBefore:    gs.game.FEN(),
		Typed:        at.Typed,
		Normalized:   san.Normalize(at.Typed),
		ResolvedUCI:  resolved,
		CanonicalSAN: canonical,
		Outcome:      outcome,
		ErrorClass:   res.Class,
		Keystrokes:   at.Keystrokes,
		Backspaces:   at.Backspaces,
		MSFirstKey:   at.MSFirstKey,
		MSTotal:      at.MSTotal,
		HintLevel:    at.HintLevel,
	})
	if err != nil {
		gs.recordErr = err
	}
	return err
}

func (a *App) recordMistakeLocked(gs *gameSession, typed string, res san.Result) {
	if typed == "" {
		return
	}
	correct := res.CanonicalSAN
	if correct == "" {
		correct = res.Suggestion
	}
	gs.mistakes = append(gs.mistakes, mistake{Typed: typed, Correct: correct, Note: res.Explanation})
	if len(gs.mistakes) > 30 {
		gs.mistakes = gs.mistakes[len(gs.mistakes)-30:]
	}
}

func (a *App) rememberInputLocked(gs *gameSession, input string) {
	if input == "" {
		return
	}
	if len(gs.pastInputs) == 0 || gs.pastInputs[len(gs.pastInputs)-1] != input {
		gs.pastInputs = append(gs.pastInputs, input)
		if len(gs.pastInputs) > 50 {
			gs.pastInputs = gs.pastInputs[len(gs.pastInputs)-50:]
		}
	}
	gs.recallIndex = -1
}

func (a *App) resetHintsLocked(gs *gameSession) {
	gs.hintLevel = 0
	gs.hintMove = nil
	gs.hintSAN = ""
	gs.hintText = ""
	gs.hintPly = -1
	gs.hintFrom = chess.NoSquare
	gs.hintTo = chess.NoSquare
}

func (a *App) updateHintSquaresLocked(gs *gameSession) {
	gs.hintFrom = chess.NoSquare
	gs.hintTo = chess.NoSquare
	if gs.hintMove == nil || gs.hintLevel < 2 {
		return
	}
	gs.hintFrom = gs.hintMove.S1()
	if gs.hintLevel >= 3 {
		gs.hintTo = gs.hintMove.S2()
	}
}

func strikeSuffixLocked(gs *gameSession) string {
	if gs.mode != ModeScoreSheet {
		return ""
	}
	return fmt.Sprintf(" · strike %d/%d", gs.strikes, MaxStrikes)
}

func pendingStrikeLocked(gs *gameSession) string {
	if gs.mode != ModeScoreSheet {
		return ""
	}
	next := gs.strikes + 1
	if next > MaxStrikes {
		next = MaxStrikes
	}
	text := fmt.Sprintf("strike %d/%d", next, MaxStrikes)
	if next >= MaxStrikes {
		text += " — this ends the game"
	}
	return text + " · "
}

func (a *App) scheduleGameSettleLocked(gs *gameSession, delay time.Duration) {
	a.stopSettleLocked(&gs.settleGen, &gs.settleTimer)
	gs.settleGen++
	gen := gs.settleGen
	token := gs.token
	gs.settleTimer = time.AfterFunc(delay, func() {
		a.gameSettleExpired(token, gen)
	})
}

func (a *App) gameSettleExpired(token, gen int) {
	a.mu.Lock()
	if a.closed {
		a.mu.Unlock()
		return
	}
	gs := a.game
	if gs == nil || gs.token != token || gs.settleGen != gen || a.screen != ScreenGame || gs.closed {
		a.mu.Unlock()
		return
	}
	a.submitGameLocked(gs, false)
	a.mu.Unlock()
	a.publish()
}

func (a *App) reanalyzeGameLocked(gs *gameSession) {
	a.stopSettleLocked(&gs.settleGen, &gs.settleTimer)
	if gs.buffer == "" {
		return
	}
	switch complete.Analyze(gs.game.Position(), gs.buffer).Status {
	case complete.Complete:
		a.scheduleGameSettleLocked(gs, complete.SettleDelay)
	case complete.Invalid:
		gs.message = "Not a move."
		gs.messageStyle = "amber"
	}
}

func needsSuffixGrace(res san.Result, buffer string) bool {
	if res.Outcome != san.Inexact {
		return false
	}
	typed := san.Normalize(buffer)
	if typed == "" || !strings.HasPrefix(res.CanonicalSAN, typed) {
		return false
	}
	rest := strings.TrimPrefix(res.CanonicalSAN, typed)
	return rest == "+" || rest == "#"
}

func ambiguityLog(original, chosen san.Result) san.Result {
	logged := original
	logged.Outcome = san.Inexact
	logged.Move = chosen.Move
	logged.CanonicalSAN = chosen.CanonicalSAN
	logged.Suggestion = chosen.CanonicalSAN
	if logged.Class == "" {
		logged.Class = san.DisambiguationMissing
	}
	return logged
}

func verdict(res san.Result) string {
	switch res.Outcome {
	case san.Exact:
		return "✓ " + res.CanonicalSAN
	case san.Inexact:
		return "✓ " + res.CanonicalSAN + " — " + res.Explanation
	case san.Corrected:
		return "✓ " + res.CanonicalSAN + " (corrected)"
	}
	return ""
}

func verdictStyle(res san.Result) string {
	switch res.Outcome {
	case san.Exact:
		return "green"
	case san.Inexact, san.Corrected:
		return "amber"
	default:
		return "red"
	}
}

// GameSetBuffer accepts the current text in the input box.
func (a *App) GameSetBuffer(text string) State {
	a.mu.Lock()
	gs := a.game
	if gs != nil && !gs.closed && a.screen == ScreenGame {
		if gs.pending == nil && !gs.paused && gs.confirm == "" && !gs.engineBusy && !gs.game.IsOver() && !gs.finished && gs.game.Turn() == gs.player {
			old := gs.buffer
			if text != old {
				if len(text) > len(old) {
					if gs.firstKey.IsZero() {
						gs.firstKey = time.Now()
					}
					gs.keystrokes += len(text) - len(old)
				} else {
					gs.backspaces += len(old) - len(text)
				}
				gs.buffer = text
				gs.suffixGrace = false
				gs.recallIndex = -1
				gs.message = ""
				gs.messageStyle = "none"
				a.reanalyzeGameLocked(gs)
			}
		}
	}
	a.mu.Unlock()
	return a.publish()
}

// GameSubmit submits the current buffer immediately.
func (a *App) GameSubmit() State {
	a.mu.Lock()
	if gs := a.game; gs != nil && a.screen == ScreenGame && !gs.closed && !gs.paused && gs.confirm == "" && gs.pending == nil {
		a.submitGameLocked(gs, true)
	}
	a.mu.Unlock()
	return a.publish()
}

func (a *App) submitGameLocked(gs *gameSession, manual bool) {
	a.stopSettleLocked(&gs.settleGen, &gs.settleTimer)
	if gs.pending != nil || gs.engineBusy || gs.game.Turn() != gs.player || gs.game.IsOver() || gs.finished {
		return
	}
	if gs.buffer == "" {
		return
	}
	a.rememberInputLocked(gs, gs.buffer)

	state := complete.Analyze(gs.game.Position(), gs.buffer)
	switch state.Status {
	case complete.Incomplete:
		gs.message = "Move is incomplete."
		gs.messageStyle = "amber"
		return
	case complete.Invalid:
		gs.message = "Not a move."
		gs.messageStyle = "amber"
		return
	}
	res := state.Result
	if !manual && !gs.suffixGrace && needsSuffixGrace(res, gs.buffer) {
		gs.suffixGrace = true
		a.scheduleGameSettleLocked(gs, 400*time.Millisecond)
		return
	}
	gs.suffixGrace = false

	keys, backs, msFirst, msTotal := attemptStats(gs)
	choice := &pendingChoice{
		typed:      gs.buffer,
		keystrokes: keys,
		backspaces: backs,
		msFirstKey: msFirst,
		msTotal:    msTotal,
		hintLevel:  gs.hintLevel,
	}
	switch res.Outcome {
	case san.Rejected:
		logErr := a.logAttemptLocked(gs, attempt{
			Typed:      gs.buffer,
			Result:     res,
			Keystrokes: keys,
			Backspaces: backs,
			MSFirstKey: msFirst,
			MSTotal:    msTotal,
			HintLevel:  gs.hintLevel,
		})
		a.resetAttemptLocked(gs)
		gs.stats.add(res, false)
		a.recordMistakeLocked(gs, gs.buffer, res)
		if gs.mode == ModeScoreSheet {
			gs.strikes++
		}
		gs.buffer = ""
		gs.message = "✗ " + res.Explanation + strikeSuffixLocked(gs)
		gs.messageStyle = "red"
		if logErr != nil {
			gs.message += " · log: " + logErr.Error()
		}
		if gs.mode == ModeScoreSheet && gs.strikes >= MaxStrikes {
			a.showGameOverLocked(gs, "strikes", "loss")
		}
	case san.Corrected:
		gs.pending = choice
		gs.pending.yes = res
		gs.pending.logYes = res
		gs.buffer = ""
		gs.message = pendingStrikeLocked(gs) + "Did you mean " + res.Suggestion + "? [y/n]"
		gs.messageStyle = "amber"
	case san.Ambiguous:
		if len(res.Alternatives) != 2 {
			gs.message = "✗ " + res.Explanation
			gs.messageStyle = "red"
			return
		}
		gs.pending = choice
		gs.pending.yes = res.Alternatives[0]
		gs.pending.no = res.Alternatives[1]
		gs.pending.logYes = ambiguityLog(res, gs.pending.yes)
		gs.pending.logNo = ambiguityLog(res, gs.pending.no)
		gs.pending.noPlays = true
		gs.buffer = ""
		explanation := strings.TrimSuffix(res.Explanation, " [y/N]")
		gs.message = fmt.Sprintf("%s%s  y = %s · n = %s", pendingStrikeLocked(gs), explanation,
			gs.pending.yes.CanonicalSAN, gs.pending.no.CanonicalSAN)
		gs.messageStyle = "amber"
	default:
		a.commitGameLocked(gs, res, res, false, choice)
	}
}

func (a *App) commitGameLocked(gs *gameSession, apply san.Result, logged san.Result, declined bool, choice *pendingChoice) {
	logErr := a.logAttemptLocked(gs, attempt{
		Typed:      choice.typed,
		Result:     logged,
		Declined:   declined,
		Keystrokes: choice.keystrokes,
		Backspaces: choice.backspaces,
		MSFirstKey: choice.msFirstKey,
		MSTotal:    choice.msTotal,
		HintLevel:  choice.hintLevel,
	})
	a.resetAttemptLocked(gs)
	gs.stats.add(logged, declined)
	if logged.Outcome != san.Exact {
		a.recordMistakeLocked(gs, choice.typed, logged)
	}
	if gs.mode == ModeScoreSheet && logged.Outcome != san.Exact {
		gs.strikes++
	}
	gs.buffer = ""
	gs.engineText = ""
	a.resetHintsLocked(gs)

	if declined {
		gs.message = "Not played." + strikeSuffixLocked(gs)
		gs.messageStyle = "dim"
	} else {
		if err := gs.game.Apply(apply); err != nil {
			a.fatalGameLocked(gs, fmt.Errorf("apply: %w", err))
			return
		}
		gs.message = verdict(apply)
		gs.messageStyle = verdictStyle(apply)
		if gs.mode == ModeScoreSheet && logged.Outcome != san.Exact {
			gs.message += strikeSuffixLocked(gs)
		}
	}
	if logErr != nil {
		gs.message += " · log: " + logErr.Error()
	}
	if gs.mode == ModeScoreSheet && gs.strikes >= MaxStrikes {
		a.showGameOverLocked(gs, "strikes", "loss")
		return
	}
	if !gs.game.IsOver() && gs.game.Turn() != gs.player {
		a.startEngineLocked(gs)
	} else if gs.game.Turn() == gs.player {
		a.resetAttemptLocked(gs)
	}
	if gs.game.IsOver() {
		a.showGameOverLocked(gs, boardResultReason(gs.game), boardResult(gs.game, gs.player))
	}
}

// GamePendingAnswer answers a correction or ambiguity prompt.
func (a *App) GamePendingAnswer(yes bool) State {
	a.mu.Lock()
	if gs := a.game; gs != nil && a.screen == ScreenGame && !gs.closed && gs.pending != nil {
		p := gs.pending
		gs.pending = nil
		if yes {
			a.commitGameLocked(gs, p.yes, p.logYes, false, p)
		} else if p.noPlays {
			a.commitGameLocked(gs, p.no, p.logNo, false, p)
		} else {
			a.commitGameLocked(gs, san.Result{}, p.logYes, true, p)
		}
	}
	a.mu.Unlock()
	return a.publish()
}

func (a *App) startEngineLocked(gs *gameSession) {
	if gs.engine == nil {
		a.fatalGameLocked(gs, errors.New("engine: not configured"))
		return
	}
	if gs.engineBusy || gs.game.IsOver() || gs.finished || gs.closed {
		return
	}
	gs.engineBusy = true
	gs.thinking = true
	token := gs.token
	pos := gs.game.Position()
	gs.engineWG.Add(1)
	go func() {
		defer gs.engineWG.Done()
		gs.engineMu <- struct{}{}
		move, err := gs.engine.BestMove(pos)
		<-gs.engineMu
		a.handleEngineResult(token, move, err)
	}()
}

func (a *App) handleEngineResult(token int, move *chess.Move, err error) {
	a.mu.Lock()
	if a.closed || a.screen != ScreenGame || a.game == nil || a.game.token != token || a.game.closed {
		a.mu.Unlock()
		return
	}
	gs := a.game
	gs.engineBusy = false
	gs.thinking = false
	if err != nil {
		a.fatalGameLocked(gs, fmt.Errorf("engine: %w", err))
		a.mu.Unlock()
		a.publish()
		return
	}
	if move == nil {
		a.fatalGameLocked(gs, errors.New("engine: no move"))
		a.mu.Unlock()
		a.publish()
		return
	}
	res, applyErr := gs.game.ApplyMove(move)
	if applyErr != nil {
		a.fatalGameLocked(gs, fmt.Errorf("engine: %w", applyErr))
		a.mu.Unlock()
		a.publish()
		return
	}
	gs.buffer = ""
	gs.engineText = "engine: " + res.CanonicalSAN
	a.resetHintsLocked(gs)
	a.resetAttemptLocked(gs)
	if gs.game.IsOver() {
		a.showGameOverLocked(gs, boardResultReason(gs.game), boardResult(gs.game, gs.player))
	}
	a.mu.Unlock()
	a.publish()
}

// GameHint asks for the next hint level in Free Play.
func (a *App) GameHint() State {
	a.mu.Lock()
	if gs := a.game; gs != nil && a.screen == ScreenGame && !gs.closed && !gs.paused && gs.confirm == "" && gs.pending == nil {
		a.askHintLocked(gs)
	}
	a.mu.Unlock()
	return a.publish()
}

func (a *App) askHintLocked(gs *gameSession) {
	if gs.mode == ModeScoreSheet {
		gs.message = "No hints in Score Sheet — write the move yourself."
		gs.messageStyle = "dim"
		return
	}
	if gs.hintBusy {
		return
	}
	if gs.engineBusy || gs.game.Turn() != gs.player || gs.game.IsOver() || gs.finished {
		return
	}
	if gs.hintLevel >= hint.Levels {
		gs.hintText = "No more hints."
		return
	}
	if gs.hintMove == nil {
		if gs.engine == nil {
			gs.hintText = "hint: engine not configured"
			return
		}
		gs.hintBusy = true
		gs.hintPly = gs.game.Position().Ply()
		gs.hintText = "Thinking…"
		token := gs.token
		pos := gs.game.Position()
		gs.engineWG.Add(1)
		go func() {
			defer gs.engineWG.Done()
			gs.engineMu <- struct{}{}
			move, err := gs.engine.BestMove(pos)
			<-gs.engineMu
			a.handleHintResult(token, move, err)
		}()
		return
	}
	gs.hintLevel++
	gs.hintsUsed++
	gs.stats.Streak = 0
	if text, ok := hint.Move(gs.game.Position(), gs.hintMove, gs.hintSAN, gs.hintLevel); ok {
		gs.hintText = text
	}
	a.updateHintSquaresLocked(gs)
}

func (a *App) handleHintResult(token int, move *chess.Move, err error) {
	a.mu.Lock()
	if a.closed || a.screen != ScreenGame || a.game == nil || a.game.token != token || a.game.closed {
		a.mu.Unlock()
		return
	}
	gs := a.game
	gs.hintBusy = false
	pos := gs.game.Position()
	switch {
	case err != nil:
		gs.hintText = "hint: " + err.Error()
	case move == nil || gs.hintPly != pos.Ply():
		gs.hintText = ""
	default:
		gs.hintMove = move
		gs.hintSAN = (chess.AlgebraicNotation{}).Encode(pos, move)
		gs.hintLevel = 1
		gs.hintsUsed++
		gs.stats.Streak = 0
		gs.hintText = ""
		if text, ok := hint.Move(pos, gs.hintMove, gs.hintSAN, 1); ok {
			gs.hintText = text
		}
		a.updateHintSquaresLocked(gs)
	}
	a.mu.Unlock()
	a.publish()
}

// GameTakeBack reverts the player's last move in Free Play.
func (a *App) GameTakeBack() State {
	a.mu.Lock()
	if gs := a.game; gs != nil && a.screen == ScreenGame && !gs.closed && !gs.paused && gs.confirm == "" && gs.pending == nil {
		a.takeBackLocked(gs)
	}
	a.mu.Unlock()
	return a.publish()
}

func (a *App) takeBackLocked(gs *gameSession) {
	if gs.mode == ModeScoreSheet {
		gs.message = "No takebacks in Score Sheet."
		gs.messageStyle = "dim"
		return
	}
	if gs.pending != nil || gs.engineBusy || gs.game.Turn() != gs.player || gs.game.IsOver() || gs.finished {
		return
	}
	ply := gs.game.Position().Ply()
	removed, err := gs.game.TakeBack(gs.player)
	if err != nil {
		gs.message = "Nothing to take back."
		gs.messageStyle = "dim"
		return
	}
	logErr := ""
	if err := a.st.RecordTakeback(gs.sessionID, ply); err != nil {
		logErr = err.Error()
	}
	gs.buffer = ""
	gs.engineText = ""
	a.resetHintsLocked(gs)
	a.resetAttemptLocked(gs)
	gs.stats.Streak = 0
	if removed == 1 {
		gs.message = "Takeback — 1 ply."
	} else {
		gs.message = fmt.Sprintf("Takeback — %d plies.", removed)
	}
	gs.messageStyle = "cyan"
	if logErr != "" {
		gs.message += " · log: " + logErr
	}
}

// GameRecall recalls the previous input when the buffer is empty.
func (a *App) GameRecall() State {
	a.mu.Lock()
	if gs := a.game; gs != nil && a.screen == ScreenGame && !gs.closed && !gs.paused && gs.confirm == "" && gs.pending == nil {
		if gs.buffer == "" && !gs.engineBusy && gs.game.Turn() == gs.player && !gs.game.IsOver() && !gs.finished {
			if len(gs.pastInputs) > 0 {
				if gs.recallIndex < 0 {
					gs.recallIndex = len(gs.pastInputs) - 1
				} else if gs.recallIndex > 0 {
					gs.recallIndex--
				}
				gs.buffer = gs.pastInputs[gs.recallIndex]
				gs.suffixGrace = false
				gs.message = ""
				gs.messageStyle = "none"
				a.reanalyzeGameLocked(gs)
			}
		}
	}
	a.mu.Unlock()
	return a.publish()
}

// GamePause opens the pause menu.
func (a *App) GamePause() State {
	a.mu.Lock()
	if gs := a.game; gs != nil && a.screen == ScreenGame && !gs.closed && !gs.paused && gs.confirm == "" && gs.pending == nil && !gs.finished && !gs.game.IsOver() {
		gs.paused = true
		gs.confirm = ""
		a.stopSettleLocked(&gs.settleGen, &gs.settleTimer)
	}
	a.mu.Unlock()
	return a.publish()
}

func (a *App) pauseOptionsLocked(gs *gameSession) []PauseOption {
	options := []PauseOption{{Action: "resume", Label: "Resume", Enabled: true}}
	if gs.mode == ModeFreePlay {
		options = append(options, PauseOption{
			Action:  "hint",
			Label:   "Hint",
			Enabled: !gs.hintBusy && !gs.engineBusy && gs.game.Turn() == gs.player && gs.engine != nil && gs.hintLevel < hint.Levels,
		})
		options = append(options, PauseOption{
			Action:  "takeback",
			Label:   "Take back",
			Enabled: !gs.engineBusy && gs.game.Turn() == gs.player && len(gs.game.History()) > 0,
		})
	}
	options = append(options,
		PauseOption{Action: "flip", Label: "Flip board", Enabled: true},
		PauseOption{Action: "resign", Label: "Resign", Enabled: true, Danger: true},
		PauseOption{Action: "help", Label: "Help", Enabled: true},
		PauseOption{Action: "quit", Label: "Quit to menu", Enabled: true, Danger: true},
	)
	return options
}

func (a *App) closePauseLocked(gs *gameSession) {
	gs.paused = false
	gs.confirm = ""
	if gs.buffer != "" {
		a.reanalyzeGameLocked(gs)
	}
}

// GamePauseAction invokes one action from the pause menu.
func (a *App) GamePauseAction(action string) State {
	a.mu.Lock()
	gs := a.game
	if gs == nil || a.screen != ScreenGame || gs.closed || !gs.paused || gs.confirm != "" {
		a.mu.Unlock()
		return a.publish()
	}
	enabled := true
	for _, option := range a.pauseOptionsLocked(gs) {
		if option.Action == action {
			enabled = option.Enabled
			break
		}
	}
	if !enabled {
		a.mu.Unlock()
		return a.publish()
	}
	switch action {
	case "resume":
		a.closePauseLocked(gs)
	case "hint":
		a.closePauseLocked(gs)
		a.askHintLocked(gs)
	case "takeback":
		a.closePauseLocked(gs)
		a.takeBackLocked(gs)
	case "flip":
		gs.flipped = !gs.flipped
		a.closePauseLocked(gs)
	case "resign":
		gs.confirm = "resign"
	case "quit":
		gs.confirm = "quit"
	case "help":
		// The frontend opens the help overlay; the game stays paused.
	}
	a.mu.Unlock()
	return a.publish()
}

// GameConfirm answers the resign or quit confirmation prompt.
func (a *App) GameConfirm(yes bool) State {
	a.mu.Lock()
	if gs := a.game; gs != nil && a.screen == ScreenGame && !gs.closed && gs.confirm != "" {
		confirm := gs.confirm
		if !yes {
			gs.confirm = ""
			gs.paused = true
		} else {
			gs.confirm = ""
			gs.paused = false
			if confirm == "resign" {
				a.showGameOverLocked(gs, "resigned", "loss")
			} else if confirm == "quit" {
				a.abandonGameToHomeLocked(gs)
			}
		}
	}
	a.mu.Unlock()
	return a.publish()
}

func (a *App) gameViewLocked(gs *gameSession) *GameView {
	stats := StatsView{
		Accepted:   gs.stats.Accepted,
		Exact:      gs.stats.Exact,
		Errors:     gs.stats.Errors,
		BestStreak: gs.stats.BestStreak,
		Strikes:    gs.strikes,
		Hints:      gs.hintsUsed,
	}
	view := &GameView{
		Mode:         gs.mode,
		ModeLabel:    modeLabel(gs.mode),
		Level:        gs.level,
		PlayerColor:  colorWord(gs.player),
		Flipped:      gs.flipped,
		Board:        gameBoard(gs.game, gs.flipped, gs),
		History:      historyView(gs.game),
		Input:        gs.buffer,
		Message:      gs.message,
		MessageStyle: gs.messageStyle,
		HintText:     gs.hintText,
		EngineText:   gs.engineText,
		Thinking:     gs.thinking || gs.hintBusy,
		Strikes:      gs.strikes,
		MaxStrikes:   maxStrikesForMode(gs.mode),
		Stats:        stats,
		Paused:       gs.paused,
		Confirm:      gs.confirm,
		PauseOptions: a.pauseOptionsLocked(gs),
		Over:         gs.game.IsOver() || gs.finished,
		HintLevel:    gs.hintLevel,
		MaxHints:     hint.Levels,
		PlayerTurn:   gs.game.Turn() == gs.player,
		CanAct:       !gs.engineBusy && !gs.finished && !gs.game.IsOver() && !gs.paused && gs.pending == nil && gs.confirm == "" && gs.game.Turn() == gs.player,
	}
	if gs.pending != nil {
		kind := "corrected"
		if gs.pending.noPlays {
			kind = "ambiguous"
		}
		view.Pending = &PendingView{Kind: kind}
	}
	return view
}

func (a *App) fatalGameLocked(gs *gameSession, err error) {
	if gs.finishDone {
		return
	}
	gs.finishDone = true
	gs.finished = true
	a.stopSettleLocked(&gs.settleGen, &gs.settleTimer)
	if gs.pending != nil {
		p := gs.pending
		gs.pending = nil
		_ = a.logAttemptLocked(gs, attempt{
			Typed:      p.typed,
			Result:     p.logYes,
			Declined:   true,
			Keystrokes: p.keystrokes,
			Backspaces: p.backspaces,
			MSFirstKey: p.msFirstKey,
			MSTotal:    p.msTotal,
			HintLevel:  p.hintLevel,
		})
	}
	if gs.sessionID != 0 {
		_ = a.st.EndGame(gs.sessionID, "abandoned", gs.strikes)
	}
	gs.closed = true
	a.game = nil
	a.cleanupGame(gs)
	a.notice = &NoticeView{Title: "GAME STOPPED", Message: err.Error()}
	a.screen = ScreenHome
	a.gameOver = nil
}

func (a *App) abandonGameToHomeLocked(gs *gameSession) {
	if gs.finishDone {
		return
	}
	gs.finishDone = true
	gs.finished = true
	a.stopSettleLocked(&gs.settleGen, &gs.settleTimer)
	if gs.pending != nil {
		p := gs.pending
		gs.pending = nil
		_ = a.logAttemptLocked(gs, attempt{
			Typed:      p.typed,
			Result:     p.logYes,
			Declined:   true,
			Keystrokes: p.keystrokes,
			Backspaces: p.backspaces,
			MSFirstKey: p.msFirstKey,
			MSTotal:    p.msTotal,
			HintLevel:  p.hintLevel,
		})
	}
	if gs.sessionID != 0 {
		_ = a.st.EndGame(gs.sessionID, "abandoned", gs.strikes)
	}
	gs.closed = true
	a.game = nil
	a.cleanupGame(gs)
	a.screen = ScreenHome
	a.gameOver = nil
}

func boardResultReason(g *game.Game) string {
	switch g.Status() {
	case chess.Checkmate:
		return "checkmate"
	case chess.Stalemate:
		return "stalemate"
	default:
		return "draw"
	}
}

func boardResult(g *game.Game, player chess.Color) string {
	if g.Status() != chess.Checkmate {
		return "draw"
	}
	winner := chess.White
	if g.Turn() == chess.White {
		winner = chess.Black
	}
	if winner == player {
		return "win"
	}
	return "loss"
}

func gameOverText(reason, result string, settings gameSettings, player chess.Color) (string, string) {
	title := "GAME OVER"
	switch reason {
	case "checkmate":
		if result == "win" {
			title = "CHECKMATE — you win"
		} else {
			title = "CHECKMATE — Stockfish wins"
		}
	case "resigned":
		title = "RESIGNED — Stockfish wins"
	case "strikes":
		title = "SCORE SHEET FAILED"
	case "stalemate":
		title = "STALEMATE — draw"
	case "draw":
		title = "DRAW"
	}
	subtitle := fmt.Sprintf("L%d · %s · %s", settings.Level, modeLabel(settings.Mode), colorName(colorWord(player)))
	if reason == "strikes" {
		subtitle = fmt.Sprintf("L%d · %s · three non-exact entries", settings.Level, modeLabel(settings.Mode))
	}
	return title, subtitle
}

func levelCoachFor(mode string, result string, stats StatsView, level int) (int, string) {
	nextLevel := 0
	coach := ""
	if mode == ModeScoreSheet && result == "win" && stats.Strikes == 0 {
		coach = "Clean sheet."
	}
	if result == "win" && stats.Accepted >= 5 && stats.Errors == 0 && stats.Hints == 0 && level < 12 {
		nextLevel = level + 1
		if coach == "" {
			coach = fmt.Sprintf("Ready for level %d.", nextLevel)
		} else {
			coach += fmt.Sprintf(" Ready for level %d.", nextLevel)
		}
	}
	return nextLevel, coach
}

func (a *App) showGameOverLocked(gs *gameSession, reason, result string) {
	if gs.finishDone {
		return
	}
	gs.finishDone = true
	gs.finished = true
	gs.finishReason = reason
	gs.finishResult = result
	a.stopSettleLocked(&gs.settleGen, &gs.settleTimer)

	finalResult := result
	if finalResult == "" {
		finalResult = "abandoned"
	}
	note := ""
	if err := a.st.EndGame(gs.sessionID, finalResult, gs.strikes); err != nil {
		note = "log: " + err.Error()
	}
	if gs.recordErr != nil {
		note = "log: " + gs.recordErr.Error()
	}

	pgnPath, pgnErr := "", ""
	if a.opts.PGNPath != "" && len(gs.game.History()) > 0 && finalResult != "abandoned" {
		text, err := gs.game.PGN(game.PGNInfo{PlayerColor: gs.player, Level: gs.level, Result: finalResult})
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
		Accepted:   gs.stats.Accepted,
		Exact:      gs.stats.Exact,
		Errors:     gs.stats.Errors,
		BestStreak: gs.stats.BestStreak,
		Strikes:    gs.strikes,
		Hints:      gs.hintsUsed,
	}
	nextLevel, coach := levelCoachFor(gs.mode, finalResult, stats, gs.level)
	settings := gameSettings{Mode: gs.mode, Level: gs.level, Color: gs.player}
	title, subtitle := gameOverText(reason, finalResult, settings, gs.player)
	headline, resultWord := title, ""
	if idx := strings.Index(title, " — "); idx >= 0 {
		headline = title[:idx]
		resultWord = title[idx+len(" — "):]
	}

	grouped := groupMistakes(gs.mistakes)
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
		Mode:           gs.mode,
		ModeLabel:      modeLabel(gs.mode),
		Level:          gs.level,
		PlayerColor:    colorWord(gs.player),
		Flipped:        gs.flipped,
		Board:          gameBoard(gs.game, gs.flipped, nil),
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
	a.game = nil
	a.cleanupGame(gs)
}

func groupMistakes(mistakes []mistake) []GroupedMistake {
	grouped := make([]GroupedMistake, 0, len(mistakes))
	index := make(map[string]int)
	for _, item := range mistakes {
		key := item.Typed + "\x00" + item.Correct
		if i, ok := index[key]; ok {
			grouped[i].Count++
			continue
		}
		index[key] = len(grouped)
		grouped = append(grouped, GroupedMistake{
			Typed:   item.Typed,
			Correct: item.Correct,
			Note:    item.Note,
			Count:   1,
		})
	}
	return grouped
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
