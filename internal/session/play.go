package session

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/complete"
	"github.com/patrix/chess-scribe/internal/game"
	"github.com/patrix/chess-scribe/internal/hint"
	"github.com/patrix/chess-scribe/internal/san"
	"github.com/patrix/chess-scribe/internal/store"
)

const (
	ModeFreePlay   = "free"
	ModeScoreSheet = "score-sheet"

	MaxStrikes       = 3
	SuffixGraceDelay = 400 * time.Millisecond
)

// PlayConfig describes one game session.
type PlayConfig struct {
	Mode             string
	Level            int
	PlayerColor      chess.Color
	Game             *game.Game
	EngineConfigured bool
	Record           Recorder
	RecordTakeback   func(ply int) error
	Now              func() time.Time
}

// PendingChoice captures one attempt while a correction or ambiguity prompt is
// open.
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

// PauseOption is one row of the pause menu.
type PauseOption struct {
	Action  string
	Label   string
	Enabled bool
	Danger  bool
}

// EngineRequest asks the adapter to run the engine for the side to move.
type EngineRequest struct {
	ID       int
	Position *chess.Position
}

// HintRequest asks the adapter to compute the hint move.
type HintRequest struct {
	ID       int
	Position *chess.Position
	Ply      int
}

// Play owns one game: rules, tally, timing, settlement, engine/hint state, and
// recording. Adapters drive it and render its state.
type Play struct {
	cfg  PlayConfig
	now  func() time.Time
	game *game.Game

	mode   string
	level  int
	player chess.Color

	flipped      bool
	buffer       string
	suffixGrace  bool
	message      string
	messageStyle Style
	engineText   string
	hintText     string
	stats        Tally
	mistakes     []Mistake
	pastInputs   []string
	recallIndex  int
	pending      *pendingChoice

	engineConfigured bool
	engineBusy       bool
	enginePending    bool
	engineToken      int
	hintBusy         bool
	hintPending      bool
	hintToken        int
	hintLevel        int
	hintsUsed        int
	hintMove         *chess.Move
	hintSAN          string
	hintPly          int
	hintFrom         chess.Square
	hintTo           chess.Square

	strikes      int
	paused       bool
	confirm      string
	finished     bool
	finishReason string
	finishResult string
	abandoned    bool
	fatalErr     error
	recordErr    error

	attemptStart time.Time
	firstKey     time.Time
	keystrokes   int
	backspaces   int
	settle       settleTracker
}

// NewPlay starts a game session. The game and engine lifecycle stay with the
// caller.
func NewPlay(cfg PlayConfig) *Play {
	if cfg.Game == nil {
		cfg.Game = game.NewStandard()
	}
	if cfg.Mode != ModeScoreSheet {
		cfg.Mode = ModeFreePlay
	}
	if cfg.PlayerColor != chess.Black {
		cfg.PlayerColor = chess.White
	}
	p := &Play{
		cfg:              cfg,
		now:              clockOr(cfg.Now),
		game:             cfg.Game,
		mode:             cfg.Mode,
		level:            cfg.Level,
		player:           cfg.PlayerColor,
		flipped:          cfg.PlayerColor == chess.Black,
		messageStyle:     StyleNone,
		engineConfigured: cfg.EngineConfigured,
		hintPly:          -1,
		hintFrom:         chess.NoSquare,
		hintTo:           chess.NoSquare,
		recallIndex:      -1,
	}
	p.attemptStart = p.now()
	if p.game.Turn() != p.player {
		p.startEngine()
	} else {
		p.resetAttempt()
	}
	return p
}

// Game returns the underlying game for board rendering and PGN export.
func (p *Play) Game() *game.Game { return p.game }

// Fatal reports an unrecoverable engine or apply error.
func (p *Play) Fatal() error { return p.fatalErr }

// RecordError reports the last persistence error encountered while logging.
func (p *Play) RecordError() error { return p.recordErr }

// Abandoned reports whether the player quit or the session was cancelled.
func (p *Play) Abandoned() bool { return p.abandoned }

// Finished reports whether the game reached a result.
func (p *Play) Finished() bool { return p.finished }

// PlayState is the renderable snapshot of a game session.
type PlayState struct {
	Mode         string
	Level        int
	PlayerColor  chess.Color
	Flipped      bool
	Buffer       string
	Message      string
	MessageStyle Style
	HintText     string
	EngineText   string
	Thinking     bool
	HintLevel    int
	MaxHints     int
	HintsUsed    int
	HintFrom     chess.Square
	HintTo       chess.Square
	Strikes      int
	MaxStrikes   int
	Stats        Tally
	Mistakes     []Mistake
	Paused       bool
	Confirm      string
	PendingKind  string
	Over         bool
	Finished     bool
	FinishReason string
	FinishResult string
	Abandoned    bool
	EngineBusy   bool
	HintBusy     bool
	PlayerTurn   bool
	CanAct       bool
	Settle       SettleState
}

func (p *Play) maxStrikes() int {
	if p.mode == ModeScoreSheet {
		return MaxStrikes
	}
	return 0
}

// State returns a snapshot of the session for rendering.
func (p *Play) State() PlayState {
	state := PlayState{
		Mode:         p.mode,
		Level:        p.level,
		PlayerColor:  p.player,
		Flipped:      p.flipped,
		Buffer:       p.buffer,
		Message:      p.message,
		MessageStyle: p.messageStyle,
		HintText:     p.hintText,
		EngineText:   p.engineText,
		Thinking:     p.engineBusy || p.hintBusy,
		HintLevel:    p.hintLevel,
		MaxHints:     hint.Levels,
		HintsUsed:    p.hintsUsed,
		HintFrom:     p.hintFrom,
		HintTo:       p.hintTo,
		Strikes:      p.strikes,
		MaxStrikes:   p.maxStrikes(),
		Stats:        p.stats,
		Mistakes:     append([]Mistake(nil), p.mistakes...),
		Paused:       p.paused,
		Confirm:      p.confirm,
		Over:         p.game.IsOver() || p.finished,
		Finished:     p.finished,
		FinishReason: p.finishReason,
		FinishResult: p.finishResult,
		Abandoned:    p.abandoned,
		EngineBusy:   p.engineBusy,
		HintBusy:     p.hintBusy,
		PlayerTurn:   p.game.Turn() == p.player,
		CanAct: !p.engineBusy && !p.finished && !p.game.IsOver() && !p.paused &&
			p.pending == nil && p.confirm == "" && p.game.Turn() == p.player &&
			p.fatalErr == nil && !p.abandoned,
		Settle: p.settle.state(),
	}
	if p.pending != nil {
		state.PendingKind = "corrected"
		if p.pending.noPlays {
			state.PendingKind = "ambiguous"
		}
	}
	return state
}

func (p *Play) stopSettle() { p.settle.stop() }

func (p *Play) scheduleSettle(at time.Time) { p.settle.schedule(at) }

// SetBuffer updates the typed move, counting keystrokes/backspaces and
// rescheduling automatic submission when the text becomes a complete move.
func (p *Play) SetBuffer(text string) {
	if p.inactive() || p.pending != nil || p.paused || p.confirm != "" ||
		p.engineBusy || p.game.IsOver() || p.finished || p.game.Turn() != p.player {
		return
	}
	old := p.buffer
	if text == old {
		return
	}
	if len(text) > len(old) {
		if p.firstKey.IsZero() {
			p.firstKey = p.now()
		}
		p.keystrokes += len(text) - len(old)
	} else {
		p.backspaces += len(old) - len(text)
	}
	p.buffer = text
	p.suffixGrace = false
	p.recallIndex = -1
	p.message = ""
	p.messageStyle = StyleNone
	p.reanalyze()
}

func (p *Play) reanalyze() {
	p.stopSettle()
	if p.buffer == "" {
		return
	}
	switch complete.Analyze(p.game.Position(), p.buffer).Status {
	case complete.Complete:
		p.scheduleSettle(p.now().Add(complete.SettleDelay))
	case complete.Invalid:
		p.message = "Not a move."
		p.messageStyle = StyleAmber
	}
}

// Settle runs a pending automatic submission if the generation is current.
// Adapters call it from their timer for SettleState.Gen.
func (p *Play) Settle(gen uint64) bool {
	if p.inactive() || !p.settle.matches(gen) {
		return false
	}
	p.submit(false, false)
	return true
}

// Submit submits the current buffer immediately.
func (p *Play) Submit() {
	if p.inactive() {
		return
	}
	p.submit(true, false)
}

// SubmitFinal treats the current buffer as a final answer even when it is only
// a fragment, for line-based input where Enter commits the whole line.
func (p *Play) SubmitFinal() {
	if p.inactive() {
		return
	}
	p.submit(true, true)
}

func (p *Play) submit(manual, final bool) {
	p.stopSettle()
	if p.inactive() || p.paused || p.confirm != "" || p.pending != nil || p.engineBusy ||
		p.game.Turn() != p.player || p.game.IsOver() || p.finished || p.buffer == "" {
		return
	}
	p.rememberInput(p.buffer)

	state := complete.Analyze(p.game.Position(), p.buffer)
	var res san.Result
	if state.Status == complete.Complete {
		res = state.Result
	} else if final {
		res = san.Resolve(p.game.Position(), p.buffer)
	} else if state.Status == complete.Incomplete {
		p.message = "Move is incomplete."
		p.messageStyle = StyleAmber
		return
	} else {
		p.message = "Not a move."
		p.messageStyle = StyleAmber
		return
	}
	if !manual && !p.suffixGrace && NeedsSuffixGrace(res, p.buffer) {
		p.suffixGrace = true
		p.scheduleSettle(p.now().Add(SuffixGraceDelay))
		return
	}
	p.suffixGrace = false

	keys, backs, msFirst, msTotal := p.attemptStats()
	choice := &pendingChoice{
		typed:      p.buffer,
		keystrokes: keys,
		backspaces: backs,
		msFirstKey: msFirst,
		msTotal:    msTotal,
		hintLevel:  p.hintLevel,
	}
	switch res.Outcome {
	case san.Rejected:
		logErr := p.logAttempt(choice.typed, res, false, keys, backs, msFirst, msTotal, p.hintLevel)
		p.resetAttempt()
		p.stats.Add(res, false)
		p.recordMistake(p.buffer, res)
		if p.mode == ModeScoreSheet {
			p.strikes++
		}
		p.buffer = ""
		p.message = "✗ " + res.Explanation + p.strikeSuffix()
		p.messageStyle = StyleRed
		if logErr != nil {
			p.message += " · log: " + logErr.Error()
		}
		if p.mode == ModeScoreSheet && p.strikes >= MaxStrikes {
			p.finish("strikes", "loss")
		}
	case san.Corrected:
		p.pending = choice
		p.pending.yes = res
		p.pending.logYes = res
		p.buffer = ""
		p.message = p.pendingStrike() + "Did you mean " + res.Suggestion + "? [y/n]"
		p.messageStyle = StyleAmber
	case san.Ambiguous:
		if len(res.Alternatives) != 2 {
			p.message = "✗ " + res.Explanation
			p.messageStyle = StyleRed
			return
		}
		p.pending = choice
		p.pending.yes = res.Alternatives[0]
		p.pending.no = res.Alternatives[1]
		p.pending.logYes = AmbiguityLog(res, p.pending.yes)
		p.pending.logNo = AmbiguityLog(res, p.pending.no)
		p.pending.noPlays = true
		p.buffer = ""
		explanation := strings.TrimSuffix(res.Explanation, " [y/N]")
		p.message = fmt.Sprintf("%s%s  y = %s · n = %s", p.pendingStrike(), explanation,
			p.pending.yes.CanonicalSAN, p.pending.no.CanonicalSAN)
		p.messageStyle = StyleAmber
	default:
		p.commit(res, res, false, choice)
	}
}

// PendingAnswer answers a correction or ambiguity prompt.
func (p *Play) PendingAnswer(yes bool) {
	if p.inactive() || p.pending == nil {
		return
	}
	choice := p.pending
	p.pending = nil
	if yes {
		p.commit(choice.yes, choice.logYes, false, choice)
	} else if choice.noPlays {
		p.commit(choice.no, choice.logNo, false, choice)
	} else {
		p.commit(san.Result{}, choice.logYes, true, choice)
	}
}

func (p *Play) commit(apply, logged san.Result, declined bool, choice *pendingChoice) {
	logErr := p.logAttempt(choice.typed, logged, declined,
		choice.keystrokes, choice.backspaces, choice.msFirstKey, choice.msTotal, choice.hintLevel)
	p.resetAttempt()
	p.stats.Add(logged, declined)
	if logged.Outcome != san.Exact {
		p.recordMistake(choice.typed, logged)
	}
	if p.mode == ModeScoreSheet && logged.Outcome != san.Exact {
		p.strikes++
	}
	p.buffer = ""
	p.engineText = ""
	p.resetHints()

	if declined {
		p.message = "Not played." + p.strikeSuffix()
		p.messageStyle = StyleDim
	} else {
		if err := p.game.Apply(apply); err != nil {
			p.fatalErr = fmt.Errorf("apply: %w", err)
			return
		}
		p.message = Verdict(apply)
		p.messageStyle = VerdictStyle(apply)
		if p.mode == ModeScoreSheet && logged.Outcome != san.Exact {
			p.message += p.strikeSuffix()
		}
	}
	if logErr != nil {
		p.message += " · log: " + logErr.Error()
	}
	if p.mode == ModeScoreSheet && p.strikes >= MaxStrikes {
		p.finish("strikes", "loss")
		return
	}
	if !p.game.IsOver() && p.game.Turn() != p.player {
		p.startEngine()
	} else if p.game.Turn() == p.player {
		p.resetAttempt()
	}
	if p.game.IsOver() {
		p.finish(BoardResultReason(p.game), BoardResult(p.game, p.player))
	}
}

func (p *Play) resetAttempt() {
	p.attemptStart = p.now()
	p.firstKey = time.Time{}
	p.keystrokes = 0
	p.backspaces = 0
	p.suffixGrace = false
}

func (p *Play) attemptStats() (int, int, int, int) {
	now := p.now()
	msFirst := 0
	if !p.firstKey.IsZero() {
		msFirst = int(p.firstKey.Sub(p.attemptStart).Milliseconds())
	}
	return p.keystrokes, p.backspaces, msFirst, int(now.Sub(p.attemptStart).Milliseconds())
}

func (p *Play) rememberInput(input string) {
	if input == "" {
		return
	}
	if len(p.pastInputs) == 0 || p.pastInputs[len(p.pastInputs)-1] != input {
		p.pastInputs = append(p.pastInputs, input)
		if len(p.pastInputs) > 50 {
			p.pastInputs = p.pastInputs[len(p.pastInputs)-50:]
		}
	}
	p.recallIndex = -1
}

func (p *Play) recordMistake(typed string, res san.Result) {
	if typed == "" {
		return
	}
	correct := res.CanonicalSAN
	if correct == "" {
		correct = res.Suggestion
	}
	p.mistakes = append(p.mistakes, Mistake{Typed: typed, Correct: correct, Note: res.Explanation})
	if len(p.mistakes) > 30 {
		p.mistakes = p.mistakes[len(p.mistakes)-30:]
	}
}

func (p *Play) logAttempt(typed string, logged san.Result, declined bool,
	keystrokes, backspaces, msFirst, msTotal, hintLevel int) error {
	if p.cfg.Record == nil {
		return nil
	}
	outcome := logged.Outcome
	if declined {
		outcome = san.Rejected
	}
	resolved, canonical := "", ""
	if outcome != san.Rejected && logged.Move != nil {
		resolved = (chess.UCINotation{}).Encode(p.game.Position(), logged.Move)
		canonical = logged.CanonicalSAN
	}
	err := p.cfg.Record(store.Submission{
		Ply:          p.game.Position().Ply(),
		FENBefore:    p.game.FEN(),
		Typed:        typed,
		Normalized:   san.Normalize(typed),
		ResolvedUCI:  resolved,
		CanonicalSAN: canonical,
		Outcome:      outcome,
		ErrorClass:   logged.Class,
		Keystrokes:   keystrokes,
		Backspaces:   backspaces,
		MSFirstKey:   msFirst,
		MSTotal:      msTotal,
		HintLevel:    hintLevel,
	})
	if err != nil {
		p.recordErr = err
	}
	return err
}

func (p *Play) strikeSuffix() string {
	if p.mode != ModeScoreSheet {
		return ""
	}
	return fmt.Sprintf(" · strike %d/%d", p.strikes, MaxStrikes)
}

func (p *Play) pendingStrike() string {
	if p.mode != ModeScoreSheet {
		return ""
	}
	next := p.strikes + 1
	if next > MaxStrikes {
		next = MaxStrikes
	}
	text := fmt.Sprintf("strike %d/%d", next, MaxStrikes)
	if next >= MaxStrikes {
		text += " — this ends the game"
	}
	return text + " · "
}

func (p *Play) resetHints() {
	p.hintLevel = 0
	p.hintMove = nil
	p.hintSAN = ""
	p.hintText = ""
	p.hintPly = -1
	p.hintFrom = chess.NoSquare
	p.hintTo = chess.NoSquare
}

func (p *Play) updateHintSquares() {
	p.hintFrom = chess.NoSquare
	p.hintTo = chess.NoSquare
	if p.hintMove == nil || p.hintLevel < 2 {
		return
	}
	p.hintFrom = p.hintMove.S1()
	if p.hintLevel >= 3 {
		p.hintTo = p.hintMove.S2()
	}
}

func (p *Play) startEngine() {
	if !p.engineConfigured {
		if p.fatalErr == nil {
			p.fatalErr = errors.New("engine: not configured")
		}
		return
	}
	if p.engineBusy || p.game.IsOver() || p.finished || p.abandoned || p.fatalErr != nil {
		return
	}
	p.engineBusy = true
	p.enginePending = true
	p.engineToken++
}

// PendingEngine returns an engine move request once per turn.
func (p *Play) PendingEngine() (EngineRequest, bool) {
	if !p.enginePending || !p.engineBusy || p.inactive() {
		return EngineRequest{}, false
	}
	p.enginePending = false
	return EngineRequest{ID: p.engineToken, Position: p.game.PositionSnapshot()}, true
}

// EngineDone applies the engine's reply to the request with the given ID.
func (p *Play) EngineDone(id int, move *chess.Move, err error) {
	if p.abandoned || p.finished || p.fatalErr != nil || !p.engineBusy || id != p.engineToken {
		return
	}
	p.engineBusy = false
	if err != nil {
		p.fatalErr = fmt.Errorf("engine: %w", err)
		return
	}
	if move == nil {
		p.fatalErr = errors.New("engine: no move")
		return
	}
	res, applyErr := p.game.ApplyMove(move)
	if applyErr != nil {
		p.fatalErr = fmt.Errorf("engine: %w", applyErr)
		return
	}
	p.buffer = ""
	p.engineText = "engine: " + res.CanonicalSAN
	p.resetHints()
	p.resetAttempt()
	if p.game.IsOver() {
		p.finish(BoardResultReason(p.game), BoardResult(p.game, p.player))
	}
}

// Hint reveals the next hint level, requesting an engine move on the first use.
func (p *Play) Hint() {
	if p.inactive() || p.paused || p.confirm != "" || p.pending != nil {
		return
	}
	if p.mode == ModeScoreSheet {
		p.message = "No hints in Score Sheet — write the move yourself."
		p.messageStyle = StyleDim
		return
	}
	if p.hintBusy {
		return
	}
	if p.engineBusy || p.game.Turn() != p.player || p.game.IsOver() || p.finished {
		return
	}
	if p.hintLevel >= hint.Levels {
		p.hintText = "No more hints."
		return
	}
	if p.hintMove == nil {
		if !p.engineConfigured {
			p.hintText = "hint: engine not configured"
			return
		}
		p.hintBusy = true
		p.hintPending = true
		p.hintToken++
		p.hintPly = p.game.Position().Ply()
		p.hintText = "Thinking…"
		return
	}
	p.hintLevel++
	p.hintsUsed++
	p.stats.Streak = 0
	if text, ok := hint.Move(p.game.Position(), p.hintMove, p.hintSAN, p.hintLevel); ok {
		p.hintText = text
	}
	p.updateHintSquares()
}

// PendingHint returns a hint engine request once per request.
func (p *Play) PendingHint() (HintRequest, bool) {
	if !p.hintPending || !p.hintBusy || p.inactive() {
		return HintRequest{}, false
	}
	p.hintPending = false
	return HintRequest{ID: p.hintToken, Position: p.game.PositionSnapshot(), Ply: p.hintPly}, true
}

// HintDone applies the engine's hint reply.
func (p *Play) HintDone(id int, move *chess.Move, err error) {
	if p.abandoned || p.finished || p.fatalErr != nil || !p.hintBusy || id != p.hintToken {
		return
	}
	p.hintBusy = false
	pos := p.game.Position()
	switch {
	case err != nil:
		p.hintText = "hint: " + err.Error()
	case move == nil || p.hintPly != pos.Ply():
		p.hintText = ""
	default:
		p.hintMove = move
		p.hintSAN = (chess.AlgebraicNotation{}).Encode(pos, move)
		p.hintLevel = 1
		p.hintsUsed++
		p.stats.Streak = 0
		p.hintText = ""
		if text, ok := hint.Move(pos, p.hintMove, p.hintSAN, 1); ok {
			p.hintText = text
		}
		p.updateHintSquares()
	}
}

// TakeBack reverts the player's last move in Free Play.
func (p *Play) TakeBack() {
	if p.inactive() || p.pending != nil || p.paused || p.confirm != "" {
		return
	}
	if p.mode == ModeScoreSheet {
		p.message = "No takebacks in Score Sheet."
		p.messageStyle = StyleDim
		return
	}
	if p.pending != nil || p.engineBusy || p.game.Turn() != p.player || p.game.IsOver() || p.finished {
		return
	}
	ply := p.game.Position().Ply()
	removed, err := p.game.TakeBack(p.player)
	if err != nil {
		p.message = "Nothing to take back."
		p.messageStyle = StyleDim
		return
	}
	logErr := ""
	if p.cfg.RecordTakeback != nil {
		if err := p.cfg.RecordTakeback(ply); err != nil {
			logErr = err.Error()
		}
	}
	p.buffer = ""
	p.engineText = ""
	p.resetHints()
	p.resetAttempt()
	p.stats.Streak = 0
	if removed == 1 {
		p.message = "Takeback — 1 ply."
	} else {
		p.message = fmt.Sprintf("Takeback — %d plies.", removed)
	}
	p.messageStyle = StyleCyan
	if logErr != "" {
		p.message += " · log: " + logErr
	}
}

// Recall recalls the previous input when the buffer is empty.
func (p *Play) Recall() {
	if p.inactive() || p.paused || p.confirm != "" || p.pending != nil {
		return
	}
	if p.buffer != "" || p.engineBusy || p.game.Turn() != p.player || p.game.IsOver() || p.finished {
		return
	}
	if len(p.pastInputs) == 0 {
		return
	}
	if p.recallIndex < 0 {
		p.recallIndex = len(p.pastInputs) - 1
	} else if p.recallIndex > 0 {
		p.recallIndex--
	}
	p.buffer = p.pastInputs[p.recallIndex]
	p.suffixGrace = false
	p.message = ""
	p.messageStyle = StyleNone
	p.reanalyze()
}

// Pause opens the pause menu.
func (p *Play) Pause() {
	if p.inactive() || p.paused || p.confirm != "" || p.pending != nil ||
		p.finished || p.game.IsOver() {
		return
	}
	p.paused = true
	p.confirm = ""
	p.stopSettle()
}

// PauseOptions returns the rows of the pause menu.
func (p *Play) PauseOptions() []PauseOption {
	options := []PauseOption{{Action: "resume", Label: "Resume", Enabled: true}}
	if p.mode == ModeFreePlay {
		options = append(options, PauseOption{
			Action: "hint",
			Label:  "Hint",
			Enabled: !p.hintBusy && !p.engineBusy && p.game.Turn() == p.player &&
				p.engineConfigured && p.hintLevel < hint.Levels,
		})
		options = append(options, PauseOption{
			Action:  "takeback",
			Label:   "Take back",
			Enabled: !p.engineBusy && p.game.Turn() == p.player && len(p.game.History()) > 0,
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

func (p *Play) closePause() {
	p.paused = false
	p.confirm = ""
	if p.buffer != "" {
		p.reanalyze()
	}
}

// PauseAction invokes one action from the pause menu.
func (p *Play) PauseAction(action string) {
	if p.inactive() || !p.paused || p.confirm != "" {
		return
	}
	found := false
	enabled := false
	for _, option := range p.PauseOptions() {
		if option.Action == action {
			found = true
			enabled = option.Enabled
			break
		}
	}
	if !found || !enabled {
		return
	}
	switch action {
	case "resume":
		p.closePause()
	case "hint":
		p.closePause()
		p.Hint()
	case "takeback":
		p.closePause()
		p.TakeBack()
	case "flip":
		p.flipped = !p.flipped
		p.closePause()
	case "resign":
		p.confirm = "resign"
	case "quit":
		p.confirm = "quit"
	case "help":
		// The frontend opens the help overlay; the game stays paused.
	}
}

// Confirm answers the resign or quit confirmation prompt.
func (p *Play) Confirm(yes bool) {
	if p.inactive() || p.confirm == "" {
		return
	}
	confirm := p.confirm
	if !yes {
		p.confirm = ""
		p.paused = true
		return
	}
	p.confirm = ""
	p.paused = false
	switch confirm {
	case "resign":
		p.finish("resigned", "loss")
	case "quit":
		p.Abandon()
	}
}

// Abandon ends the session without a result, logging any open pending attempt.
func (p *Play) Abandon() {
	if p.abandoned {
		return
	}
	p.abandoned = true
	p.stopSettle()
	if p.pending != nil {
		choice := p.pending
		p.pending = nil
		_ = p.logAttempt(choice.typed, choice.logYes, true,
			choice.keystrokes, choice.backspaces, choice.msFirstKey, choice.msTotal, choice.hintLevel)
		p.resetAttempt()
	}
}

func (p *Play) finish(reason, result string) {
	if p.finished {
		return
	}
	p.finished = true
	p.finishReason = reason
	p.finishResult = result
	p.stopSettle()
}

func (p *Play) inactive() bool {
	return p.abandoned || p.fatalErr != nil
}

// NeedsSuffixGrace holds back an automatic submission when the typed move is
// valid but only differs from its canonical form by a check or mate suffix.
func NeedsSuffixGrace(res san.Result, buffer string) bool {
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

// AmbiguityLog turns the chosen ambiguous reading into the logged attempt.
func AmbiguityLog(original, chosen san.Result) san.Result {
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

// Verdict returns the one-line success message for an accepted result.
func Verdict(res san.Result) string {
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

// VerdictStyle returns the style for an accepted result.
func VerdictStyle(res san.Result) Style {
	switch res.Outcome {
	case san.Exact:
		return StyleGreen
	case san.Inexact, san.Corrected:
		return StyleAmber
	default:
		return StyleRed
	}
}

// BoardResultReason names how a finished game ended.
func BoardResultReason(g *game.Game) string {
	switch g.Status() {
	case chess.Checkmate:
		return "checkmate"
	case chess.Stalemate:
		return "stalemate"
	default:
		return "draw"
	}
}

// BoardResult maps a finished game to win/loss/draw for the player.
func BoardResult(g *game.Game, player chess.Color) string {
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

// ModeLabel returns the display label for a game mode.
func ModeLabel(mode string) string {
	if mode == ModeScoreSheet {
		return "Score Sheet"
	}
	return "Free Play"
}

// ModeVariant returns the stored variant name for a game mode.
func ModeVariant(mode string) string {
	if mode == ModeScoreSheet {
		return "score-sheet"
	}
	return "free"
}

// PlayerColorName returns the lowercase color name used by storage.
func PlayerColorName(player chess.Color) string {
	if player == chess.Black {
		return "black"
	}
	return "white"
}

// ColorName returns the capitalized display name for a color.
func ColorName(player chess.Color) string {
	if player == chess.Black {
		return "Black"
	}
	return "White"
}

// GameOverText returns the title and subtitle for a finished game.
func GameOverText(reason, result, mode string, level int, player chess.Color) (string, string) {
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
	subtitle := fmt.Sprintf("L%d · %s · %s", level, ModeLabel(mode), ColorName(player))
	if reason == "strikes" {
		subtitle = fmt.Sprintf("L%d · %s · three non-exact entries", level, ModeLabel(mode))
	}
	return title, subtitle
}

// LevelCoach suggests the next level and returns the coaching line.
func LevelCoach(mode, result string, accepted, errors, strikes, hints, level int) (int, string) {
	nextLevel := 0
	coach := ""
	if mode == ModeScoreSheet && result == "win" && strikes == 0 {
		coach = "Clean sheet."
	}
	if result == "win" && accepted >= 5 && errors == 0 && hints == 0 && level < 12 {
		nextLevel = level + 1
		if coach == "" {
			coach = fmt.Sprintf("Ready for level %d.", nextLevel)
		} else {
			coach += fmt.Sprintf(" Ready for level %d.", nextLevel)
		}
	}
	return nextLevel, coach
}

// GroupedMistake is one repeated mistake with its count.
type GroupedMistake struct {
	Typed   string
	Correct string
	Note    string
	Count   int
}

// GroupMistakes collapses repeated typed/correct pairs in occurrence order.
func GroupMistakes(mistakes []Mistake) []GroupedMistake {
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
