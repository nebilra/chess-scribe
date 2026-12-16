// Package tui is the raw-terminal front end. It owns key handling, the
// settle timer, and rendering; game and notation logic live elsewhere.
package tui

import (
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/complete"
	"github.com/patrix/chess-scribe/internal/game"
	"github.com/patrix/chess-scribe/internal/hint"
	"github.com/patrix/chess-scribe/internal/san"
)

// EngineFunc returns the engine's move for a position.
type EngineFunc func(*chess.Position) (*chess.Move, error)

// Attempt is one submitted move, accepted or not.
type Attempt struct {
	Typed      string
	Result     san.Result
	Declined   bool
	Keystrokes int
	Backspaces int
	MSFirstKey int
	MSTotal    int
	HintLevel  int
}

// Recorder persists one submission. A nil recorder disables logging.
type Recorder func(Attempt) error

const MaxStrikes = 3

type engineResult struct {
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
	Record         Recorder
	RecordTakeBack func(int) error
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
type Mistake struct {
	Typed   string
	Correct string
	Note    string
}

// PlayOutcome is returned when the game screen closes.
type PlayOutcome struct {
	Action   PlayAction
	Reason   string
	Result   string
	Stats    GameStats
	Flipped  bool
	Mistakes []Mistake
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

type confirmKind int

const (
	confirmNone confirmKind = iota
	confirmResign
	confirmQuit
)

// Play runs one game on an already-open session and returns to the caller
// instead of leaving the terminal.
func Play(session *Session, g *game.Game, cfg PlayConfig) (PlayOutcome, error) {
	if session == nil || g == nil {
		return PlayOutcome{}, errors.New("tui: no session or game")
	}
	player := cfg.PlayerColor
	if player != chess.Black {
		player = chess.White
	}
	mode := cfg.Mode
	if mode != ModeScoreSheet {
		mode = ModeFreePlay
	}

	pixel := !cfg.NoPixel && pixelCapable()
	flipped := player == chess.Black
	buffer := ""
	suffixGrace := false
	message := ""
	messageStyle := styleNone
	engineText := ""
	hintText := ""
	spinnerFrame := 0
	var stats tally
	var mistakes []Mistake
	historyScroll := 0
	historyAuto := true
	var pastInputs []string
	recallIndex := -1
	var pending *pendingChoice
	engineBusy := false
	thinking := false
	hintBusy := false
	hintLevel := 0
	hintsUsed := 0
	var hintMove *chess.Move
	hintSAN := ""
	hintPly := -1
	hintFrom := chess.NoSquare
	hintTo := chess.NoSquare
	strikes := 0
	paused := false
	pauseIndex := 0
	confirm := confirmNone
	finished := false
	finishReason := ""
	finishResult := ""
	action := PlayFinished
	var fatal error
	engineCh := make(chan engineResult, 1)
	hintCh := make(chan engineResult, 1)
	engineMu := make(chan struct{}, 1)
	keyCh := session.Keys()
	settle := NewSettleTimer(complete.SettleDelay)

	attemptStart := time.Now()
	var firstKey time.Time
	keystrokes := 0
	backspaces := 0
	resetAttempt := func() {
		attemptStart = time.Now()
		firstKey = time.Time{}
		keystrokes = 0
		backspaces = 0
		suffixGrace = false
	}
	captureStats := func() (int, int, int, int) {
		msFirst := 0
		if !firstKey.IsZero() {
			msFirst = int(firstKey.Sub(attemptStart).Milliseconds())
		}
		return keystrokes, backspaces, msFirst, int(time.Since(attemptStart).Milliseconds())
	}
	logAttempt := func(a Attempt) string {
		if cfg.Record == nil {
			return ""
		}
		if err := cfg.Record(a); err != nil {
			return err.Error()
		}
		return ""
	}
	setMessage := func(text string, s style) {
		message = text
		messageStyle = s
	}
	resetHints := func() {
		hintLevel = 0
		hintMove = nil
		hintSAN = ""
		hintText = ""
		hintPly = -1
		hintFrom = chess.NoSquare
		hintTo = chess.NoSquare
	}
	// The board only echoes as much of the hint as the text has already said:
	// the piece at level 1, its origin at level 2, the whole move at level 3.
	updateHintSquares := func() {
		hintFrom = chess.NoSquare
		hintTo = chess.NoSquare
		if hintMove == nil || hintLevel < 2 {
			return
		}
		hintFrom = hintMove.S1()
		if hintLevel >= 3 {
			hintTo = hintMove.S2()
		}
	}
	recordMistake := func(typed string, res san.Result) {
		if typed == "" {
			return
		}
		correct := res.CanonicalSAN
		if correct == "" {
			correct = res.Suggestion
		}
		mistakes = append(mistakes, Mistake{Typed: typed, Correct: correct, Note: res.Explanation})
		if len(mistakes) > 30 {
			mistakes = mistakes[len(mistakes)-30:]
		}
	}
	rememberInput := func(input string) {
		if input == "" {
			return
		}
		if len(pastInputs) == 0 || pastInputs[len(pastInputs)-1] != input {
			pastInputs = append(pastInputs, input)
			if len(pastInputs) > 50 {
				pastInputs = pastInputs[len(pastInputs)-50:]
			}
		}
		recallIndex = -1
	}
	finish := func(reason, result string) {
		if finished {
			return
		}
		finished = true
		finishReason = reason
		finishResult = result
		settle.Stop()
	}
	strikeSuffix := func() string {
		if mode != ModeScoreSheet {
			return ""
		}
		return fmt.Sprintf(" · strike %d/%d", strikes, MaxStrikes)
	}
	pendingStrike := func() string {
		if mode != ModeScoreSheet {
			return ""
		}
		next := strikes + 1
		if next > MaxStrikes {
			next = MaxStrikes
		}
		text := fmt.Sprintf("strike %d/%d", next, MaxStrikes)
		if next >= MaxStrikes {
			text += " — this ends the game"
		}
		return text + " · "
	}

	startEngine := func() {
		if cfg.BestMove == nil {
			fatal = errors.New("engine: not configured")
			return
		}
		if engineBusy || g.IsOver() || finished {
			return
		}
		engineBusy = true
		thinking = true
		pos := g.Position()
		go func() {
			engineMu <- struct{}{}
			move, err := cfg.BestMove(pos)
			<-engineMu
			engineCh <- engineResult{move: move, err: err}
		}()
	}

	// commit records one finalized attempt, applies the move when there is
	// one, updates the tally and strikes, and starts the engine reply.
	commit := func(apply san.Result, logged san.Result, declined bool, attempt *pendingChoice) {
		logErr := logAttempt(Attempt{
			Typed:      attempt.typed,
			Result:     logged,
			Declined:   declined,
			Keystrokes: attempt.keystrokes,
			Backspaces: attempt.backspaces,
			MSFirstKey: attempt.msFirstKey,
			MSTotal:    attempt.msTotal,
			HintLevel:  attempt.hintLevel,
		})
		resetAttempt()
		stats.add(logged, declined)
		if logged.Outcome != san.Exact {
			recordMistake(attempt.typed, logged)
		}
		if mode == ModeScoreSheet && logged.Outcome != san.Exact {
			strikes++
		}
		buffer = ""
		engineText = ""
		resetHints()
		historyAuto = true

		if declined {
			setMessage("Not played."+strikeSuffix(), styleDim)
		} else {
			if err := g.Apply(apply); err != nil {
				fatal = fmt.Errorf("apply: %w", err)
				return
			}
			setMessage(verdict(apply), verdictStyle(apply))
			if mode == ModeScoreSheet && logged.Outcome != san.Exact {
				message += strikeSuffix()
			}
		}
		if logErr != "" {
			message += " · log: " + logErr
		}
		if mode == ModeScoreSheet && strikes >= MaxStrikes {
			finish("strikes", "loss")
			return
		}
		if !g.IsOver() && g.Turn() != player {
			startEngine()
		} else if g.Turn() == player {
			resetAttempt()
		}
	}

	submit := func(manual bool) {
		settle.Stop()
		if pending != nil || engineBusy || g.Turn() != player || g.IsOver() || finished {
			return
		}
		if buffer == "" {
			return
		}
		rememberInput(buffer)

		state := complete.Analyze(g.Position(), buffer)
		switch state.Status {
		case complete.Incomplete:
			setMessage("Move is incomplete.", styleAmber)
			return
		case complete.Invalid:
			setMessage("Not a move.", styleAmber)
			return
		}
		res := state.Result
		if !manual && !suffixGrace && needsSuffixGrace(res, buffer) {
			suffixGrace = true
			settle.ResetAfter(400 * time.Millisecond)
			return
		}
		suffixGrace = false
		keys, backs, msFirst, msTotal := captureStats()
		attempt := &pendingChoice{
			typed:      buffer,
			keystrokes: keys,
			backspaces: backs,
			msFirstKey: msFirst,
			msTotal:    msTotal,
			hintLevel:  hintLevel,
		}
		switch res.Outcome {
		case san.Rejected:
			logErr := logAttempt(Attempt{
				Typed:      buffer,
				Result:     res,
				Keystrokes: keys,
				Backspaces: backs,
				MSFirstKey: msFirst,
				MSTotal:    msTotal,
				HintLevel:  hintLevel,
			})
			resetAttempt()
			stats.add(res, false)
			recordMistake(buffer, res)
			if mode == ModeScoreSheet {
				strikes++
			}
			buffer = ""
			setMessage("✗ "+res.Explanation+strikeSuffix(), styleRed)
			if logErr != "" {
				message += " · log: " + logErr
			}
			if mode == ModeScoreSheet && strikes >= MaxStrikes {
				finish("strikes", "loss")
			}
		case san.Corrected:
			pending = attempt
			pending.yes = res
			pending.logYes = res
			buffer = ""
			setMessage(pendingStrike()+"Did you mean "+res.Suggestion+"? [y/n]", styleAmber)
		case san.Ambiguous:
			if len(res.Alternatives) != 2 {
				setMessage("✗ "+res.Explanation, styleRed)
				return
			}
			pending = attempt
			pending.yes = res.Alternatives[0]
			pending.no = res.Alternatives[1]
			pending.logYes = ambiguityLog(res, pending.yes)
			pending.logNo = ambiguityLog(res, pending.no)
			pending.noPlays = true
			buffer = ""
			explanation := strings.TrimSuffix(res.Explanation, " [y/N]")
			setMessage(fmt.Sprintf("%s%s  y = %s · n = %s", pendingStrike(), explanation,
				pending.yes.CanonicalSAN, pending.no.CanonicalSAN), styleAmber)
		default:
			commit(res, res, false, attempt)
		}
	}

	reanalyze := func() {
		settle.Stop()
		if buffer == "" {
			return
		}
		switch complete.Analyze(g.Position(), buffer).Status {
		case complete.Complete:
			settle.Reset()
		case complete.Invalid:
			setMessage("Not a move.", styleAmber)
		}
	}

	handlePending := func(k Key) {
		if pending == nil || k.Code != KeyRune {
			return
		}
		// Only lower-case y/n. An upper-case N is a knight prefix, not an
		// answer, and must not decline a correction by accident.
		if k.Rune != 'y' && k.Rune != 'n' {
			return
		}
		p := pending
		pending = nil
		if k.Rune == 'y' {
			commit(p.yes, p.logYes, false, p)
			return
		}
		if p.noPlays {
			commit(p.no, p.logNo, false, p)
			return
		}
		commit(san.Result{}, p.logYes, true, p)
	}

	askHint := func() {
		if mode == ModeScoreSheet {
			setMessage("No hints in Score Sheet — write the move yourself.", styleDim)
			return
		}
		if hintBusy {
			return
		}
		if engineBusy || g.Turn() != player || g.IsOver() {
			return
		}
		if hintLevel >= hint.Levels {
			hintText = "No more hints."
			return
		}
		if hintMove == nil {
			if cfg.BestMove == nil {
				hintText = "hint: engine not configured"
				return
			}
			hintBusy = true
			hintPly = g.Position().Ply()
			hintText = "Thinking…"
			pos := g.Position()
			go func() {
				engineMu <- struct{}{}
				move, err := cfg.BestMove(pos)
				<-engineMu
				hintCh <- engineResult{move: move, err: err}
			}()
			return
		}
		hintLevel++
		hintsUsed++
		stats.Streak = 0
		if text, ok := hint.Move(g.Position(), hintMove, hintSAN, hintLevel); ok {
			hintText = text
		}
		updateHintSquares()
	}

	takeBack := func() {
		if mode == ModeScoreSheet {
			setMessage("No takebacks in Score Sheet.", styleDim)
			return
		}
		if pending != nil || engineBusy || g.Turn() != player || g.IsOver() || finished {
			return
		}
		ply := g.Position().Ply()
		removed, err := g.TakeBack(player)
		if err != nil {
			setMessage("Nothing to take back.", styleDim)
			return
		}
		var logErr string
		if cfg.RecordTakeBack != nil {
			if err := cfg.RecordTakeBack(ply); err != nil {
				logErr = err.Error()
			}
		}
		buffer = ""
		engineText = ""
		resetHints()
		resetAttempt()
		stats.Streak = 0
		historyAuto = true
		if removed == 1 {
			setMessage("Takeback — 1 ply.", styleCyan)
		} else {
			setMessage("Takeback — "+strconv.Itoa(removed)+" plies.", styleCyan)
		}
		if logErr != "" {
			message += " · log: " + logErr
		}
	}

	recall := func() {
		if len(pastInputs) == 0 {
			return
		}
		if recallIndex < 0 {
			recallIndex = len(pastInputs) - 1
		} else if recallIndex > 0 {
			recallIndex--
		}
		buffer = pastInputs[recallIndex]
		suffixGrace = false
		setMessage("", styleNone)
		reanalyze()
	}

	scrollHistory := func(delta int) {
		w, h := session.Size()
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

	pauseOptions := func() []pauseOption {
		options := []pauseOption{
			{Label: "Resume", Enabled: true},
		}
		if mode == ModeFreePlay {
			options = append(options, pauseOption{
				Label:   "Hint",
				Enabled: !hintBusy && !engineBusy && g.Turn() == player && cfg.BestMove != nil && hintLevel < hint.Levels,
			})
			options = append(options, pauseOption{
				Label:   "Take back",
				Enabled: !engineBusy && g.Turn() == player && len(g.History()) > 0,
			})
		}
		options = append(options,
			pauseOption{Label: "Flip board", Enabled: true},
			pauseOption{Label: "Resign", Enabled: true, Danger: true},
			pauseOption{Label: "Help", Enabled: true},
			pauseOption{Label: "Quit to menu", Enabled: true, Danger: true},
		)
		return options
	}

	openPause := func() {
		paused = true
		pauseIndex = 0
		confirm = confirmNone
		settle.Stop()
	}

	closePause := func() {
		paused = false
		confirm = confirmNone
		if buffer != "" {
			reanalyze()
		}
	}

	var helpBackdrop func(width, height int) *canvas

	handlePause := func(k Key) {
		if confirm != confirmNone {
			switch {
			case k.Code == KeyRune && (k.Rune == 'y' || k.Rune == 'Y'):
				switch confirm {
				case confirmResign:
					finish("resigned", "loss")
				case confirmQuit:
					action = PlayHome
				}
			case k.Code == KeyEsc || (k.Code == KeyRune && (k.Rune == 'n' || k.Rune == 'N')):
				confirm = confirmNone
				paused = true
			}
			return
		}
		options := pauseOptions()
		switch k.Code {
		case KeyEsc:
			closePause()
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
			label := options[pauseIndex].Label
			switch label {
			case "Resume":
				closePause()
			case "Hint":
				closePause()
				askHint()
			case "Take back":
				closePause()
				takeBack()
			case "Flip board":
				flipped = !flipped
				closePause()
			case "Resign":
				confirm = confirmResign
			case "Help":
				_ = openHelp(session, helpBackdrop)
			case "Quit to menu":
				confirm = confirmQuit
			}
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
		if paused || confirm != confirmNone {
			handlePause(k)
			return
		}
		if pending != nil {
			handlePending(k)
			return
		}
		switch k.Code {
		case KeyEsc:
			openPause()
			return
		case KeyPageUp:
			scrollHistory(-historyPage(session))
			return
		case KeyPageDown:
			scrollHistory(historyPage(session))
			return
		case KeyUp:
			if buffer == "" && !engineBusy && g.Turn() == player && !g.IsOver() {
				recall()
			}
			return
		case KeyEnter:
			submit(true)
			return
		case KeyBackspace:
			if g.Turn() != player || engineBusy || g.IsOver() || finished {
				return
			}
			if len(buffer) > 0 {
				buffer = buffer[:len(buffer)-1]
				backspaces++
			}
			suffixGrace = false
			recallIndex = -1
			setMessage("", styleNone)
			reanalyze()
			return
		case KeyCtrlU:
			if g.Turn() != player || engineBusy || g.IsOver() || finished {
				return
			}
			backspaces += len(buffer)
			buffer = ""
			suffixGrace = false
			recallIndex = -1
			settle.Stop()
			setMessage("", styleNone)
			return
		case KeyRune:
		default:
			return
		}

		if engineBusy || g.Turn() != player || g.IsOver() || finished {
			return
		}
		if k.Rune == '?' {
			askHint()
			return
		}
		if k.Rune == 'u' {
			takeBack()
			return
		}
		if k.Rune < 32 || k.Rune > 126 {
			return
		}
		if firstKey.IsZero() {
			firstKey = time.Now()
		}
		keystrokes++
		buffer += string(k.Rune)
		suffixGrace = false
		recallIndex = -1
		setMessage("", styleNone)
		reanalyze()
	}

	viewFor := func(w, h int, withPause bool) viewState {
		var pause *pauseView
		if withPause {
			switch {
			case confirm == confirmResign:
				pause = &pauseView{
					Title:  "RESIGN",
					Prompt: "Resign this game?\nIt counts as a loss. [y/N]",
				}
			case confirm == confirmQuit:
				pause = &pauseView{
					Title:  "QUIT GAME",
					Prompt: "Quit to the menu?\nThis game will be abandoned. [y/N]",
				}
			case paused:
				pause = &pauseView{
					Title:   "PAUSED",
					Options: pauseOptions(),
					Index:   pauseIndex,
				}
			}
		}
		return viewState{
			width:         w,
			height:        h,
			game:          g,
			mode:          mode,
			level:         cfg.Level,
			pixel:         pixel,
			flipped:       flipped,
			player:        player,
			playerKnown:   true,
			thinking:      thinking || hintBusy,
			spinner:       spinnerFrames[spinnerFrame%len(spinnerFrames)],
			strikes:       strikes,
			maxStrikes:    maxStrikes(mode),
			buffer:        buffer,
			message:       message,
			messageStyle:  messageStyle,
			hintText:      hintText,
			engineText:    engineText,
			hintFrom:      hintFrom,
			hintTo:        hintTo,
			stats:         stats,
			historyScroll: historyScroll,
			historyAuto:   historyAuto,
			pending:       pending != nil,
			pause:         pause,
		}
	}
	helpBackdrop = func(w, h int) *canvas {
		return renderCanvas(viewFor(w, h, false))
	}
	render := func() {
		w, h := session.Size()
		_, _ = io.WriteString(session.output, renderView(viewFor(w, h, true)))
	}

	ticker := time.NewTicker(110 * time.Millisecond)
	defer ticker.Stop()

	if g.Turn() != player {
		startEngine()
	} else {
		resetAttempt()
	}
	render()

	for !finished && fatal == nil && action == PlayFinished && !g.IsOver() {
		select {
		case k, ok := <-keyCh:
			if !ok {
				action = PlayQuit
				continue
			}
			handleKey(k)
		case <-settle.C():
			submit(false)
		case <-ticker.C:
			if !thinking && !hintBusy {
				continue
			}
			spinnerFrame++
		case r := <-engineCh:
			engineBusy = false
			thinking = false
			if r.err != nil {
				fatal = fmt.Errorf("engine: %w", r.err)
				continue
			}
			if r.move == nil {
				fatal = errors.New("engine: no move")
				continue
			}
			res, err := g.ApplyMove(r.move)
			if err != nil {
				fatal = fmt.Errorf("engine: %w", err)
				continue
			}
			buffer = ""
			engineText = "engine: " + res.CanonicalSAN
			resetHints()
			historyAuto = true
			resetAttempt()
		case r := <-hintCh:
			hintBusy = false
			switch {
			case r.err != nil:
				hintText = "hint: " + r.err.Error()
			case r.move == nil || hintPly != g.Position().Ply():
				hintText = ""
			default:
				hintMove = r.move
				hintSAN = (chess.AlgebraicNotation{}).Encode(g.Position(), r.move)
				hintLevel = 1
				hintsUsed++
				stats.Streak = 0
				hintText = ""
				if text, ok := hint.Move(g.Position(), hintMove, hintSAN, hintLevel); ok {
					hintText = text
				}
				updateHintSquares()
			}
		case <-session.Resizes():
		}
		if !finished && fatal == nil && action == PlayFinished && !g.IsOver() {
			render()
		}
	}

	settle.Stop()
	engineMu <- struct{}{}
	<-engineMu

	if pending != nil && action != PlayFinished {
		p := pending
		pending = nil
		_ = logAttempt(Attempt{
			Typed:      p.typed,
			Result:     p.logYes,
			Declined:   true,
			Keystrokes: p.keystrokes,
			Backspaces: p.backspaces,
			MSFirstKey: p.msFirstKey,
			MSTotal:    p.msTotal,
			HintLevel:  p.hintLevel,
		})
		resetAttempt()
	}

	statsOut := GameStats{
		Accepted:   stats.Accepted,
		Exact:      stats.Exact,
		Errors:     stats.Errors,
		BestStreak: stats.BestStreak,
		Strikes:    strikes,
		Hints:      hintsUsed,
	}
	outcome := PlayOutcome{Action: action, Stats: statsOut, Flipped: flipped, Mistakes: mistakes}
	if action != PlayFinished {
		outcome.Reason = "abandoned"
		outcome.Result = "abandoned"
		return outcome, fatal
	}
	if fatal != nil {
		return outcome, fatal
	}

	if finished {
		outcome.Reason = finishReason
		outcome.Result = finishResult
		return outcome, nil
	}

	outcome.Reason = boardResultReason(g)
	outcome.Result = boardResult(g, player)
	return outcome, nil
}

func maxStrikes(mode GameMode) int {
	if mode == ModeScoreSheet {
		return MaxStrikes
	}
	return 0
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

func historyPage(session *Session) int {
	w, h := session.Size()
	return historyVisible(computeLayout(w, h))
}

// needsSuffixGrace holds back an automatic submission when the typed move is
// valid but only differs from its canonical form by a check or mate suffix.
// Without it, typing Qg7 can submit before the player reaches #.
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
