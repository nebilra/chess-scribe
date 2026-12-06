// Package tui is the raw-terminal front end. It owns key handling, the
// settle timer, and rendering; game and notation logic live elsewhere.
package tui

import (
	"errors"
	"io"
	"os"
	"strconv"
	"time"

	"github.com/corentings/chess/v2"
	"golang.org/x/term"

	"github.com/patrix/chess-scribe/internal/board"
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

type engineResult struct {
	move *chess.Move
	err  error
}

type pendingChoice struct {
	// yes is played for y, no for any other key. When noPlays is false the
	// choice is a correction and no means the move is not played.
	yes        san.Result
	no         san.Result
	noPlays    bool
	typed      string
	keystrokes int
	backspaces int
	msFirstKey int
	msTotal    int
	hintLevel  int
}

func Available(stdin io.Reader, stdout io.Writer) bool {
	in, ok := stdin.(*os.File)
	if !ok || !term.IsTerminal(int(in.Fd())) {
		return false
	}
	out, ok := stdout.(*os.File)
	if !ok || !term.IsTerminal(int(out.Fd())) {
		return false
	}
	return true
}

func Play(g *game.Game, input *os.File, output io.Writer, player chess.Color, level int, bestMove EngineFunc, record Recorder, recordTakeBack func(int) error, noPixel bool) (int, error) {
	if g == nil {
		return 1, errors.New("tui: no game")
	}
	session, err := OpenSession(input, output)
	if err != nil {
		return 1, err
	}
	defer func() { _ = session.Close() }()

	pixel := !noPixel && pixelCapable()
	buffer := ""
	message := ""
	messageStyle := styleNone
	engineText := ""
	hintText := ""
	var stats tally
	historyScroll := 0
	historyAuto := true
	var pastInputs []string
	recallIndex := -1
	var pending *pendingChoice
	engineBusy := false
	hintBusy := false
	hintLevel := 0
	var hintMove *chess.Move
	hintSAN := ""
	hintPly := -1
	fatal := false
	quit := false
	engineCh := make(chan engineResult, 1)
	hintCh := make(chan engineResult, 1)
	engineMu := make(chan struct{}, 1)

	attemptStart := time.Now()
	var firstKey time.Time
	keystrokes := 0
	backspaces := 0
	resetAttempt := func() {
		attemptStart = time.Now()
		firstKey = time.Time{}
		keystrokes = 0
		backspaces = 0
	}
	captureStats := func() (int, int, int, int) {
		msFirst := 0
		if !firstKey.IsZero() {
			msFirst = int(firstKey.Sub(attemptStart).Milliseconds())
		}
		return keystrokes, backspaces, msFirst, int(time.Since(attemptStart).Milliseconds())
	}
	logAttempt := func(a Attempt) string {
		if record == nil {
			return ""
		}
		if err := record(a); err != nil {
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

	keyCh := session.Keys()
	settle := NewSettleTimer(complete.SettleDelay)

	startEngine := func() {
		if bestMove == nil {
			fatal = true
			setMessage("engine: not configured", styleRed)
			return
		}
		if engineBusy {
			return
		}
		engineBusy = true
		engineText = "engine thinking…"
		pos := g.Position()
		go func() {
			engineMu <- struct{}{}
			move, err := bestMove(pos)
			<-engineMu
			engineCh <- engineResult{move: move, err: err}
		}()
	}

	apply := func(res san.Result, typed string, keys, backs, msFirst, msTotal, hints int) {
		logErr := logAttempt(Attempt{
			Typed:      typed,
			Result:     res,
			Keystrokes: keys,
			Backspaces: backs,
			MSFirstKey: msFirst,
			MSTotal:    msTotal,
			HintLevel:  hints,
		})
		resetAttempt()
		if err := g.Apply(res); err != nil {
			setMessage("apply: "+err.Error(), styleRed)
			if logErr != "" {
				message += " · log: " + logErr
			}
			return
		}
		stats.add(res, false)
		buffer = ""
		engineText = ""
		resetHints()
		setMessage(verdict(res), verdictStyle(res))
		if logErr != "" {
			message += " · log: " + logErr
		}
		historyAuto = true
		if !g.IsOver() && g.Turn() != player {
			startEngine()
		}
	}

	submit := func() {
		settle.Stop()
		if pending != nil || engineBusy || g.Turn() != player || g.IsOver() {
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
		keys, backs, msFirst, msTotal := captureStats()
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
			buffer = ""
			setMessage("✗ "+res.Explanation, styleRed)
			if logErr != "" {
				message += " · log: " + logErr
			}
		case san.Corrected:
			pending = &pendingChoice{
				yes:        res,
				typed:      buffer,
				keystrokes: keys,
				backspaces: backs,
				msFirstKey: msFirst,
				msTotal:    msTotal,
				hintLevel:  hintLevel,
			}
			buffer = ""
			setMessage("Did you mean "+res.Suggestion+"? [y/N]", styleAmber)
		case san.Ambiguous:
			if len(res.Alternatives) != 2 {
				setMessage("✗ "+res.Explanation, styleRed)
				return
			}
			pending = &pendingChoice{
				yes:        res.Alternatives[0],
				no:         res.Alternatives[1],
				noPlays:    true,
				typed:      buffer,
				keystrokes: keys,
				backspaces: backs,
				msFirstKey: msFirst,
				msTotal:    msTotal,
				hintLevel:  hintLevel,
			}
			buffer = ""
			setMessage(res.Explanation, styleAmber)
		default:
			apply(res, buffer, keys, backs, msFirst, msTotal, hintLevel)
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

	handlePending := func(b byte) {
		if pending == nil {
			return
		}
		p := pending
		pending = nil
		if b == 'y' || b == 'Y' {
			apply(p.yes, p.typed, p.keystrokes, p.backspaces, p.msFirstKey, p.msTotal, p.hintLevel)
			return
		}
		if p.noPlays {
			apply(p.no, p.typed, p.keystrokes, p.backspaces, p.msFirstKey, p.msTotal, p.hintLevel)
			return
		}
		logErr := logAttempt(Attempt{
			Typed:      p.typed,
			Result:     p.yes,
			Declined:   true,
			Keystrokes: p.keystrokes,
			Backspaces: p.backspaces,
			MSFirstKey: p.msFirstKey,
			MSTotal:    p.msTotal,
			HintLevel:  p.hintLevel,
		})
		resetAttempt()
		stats.add(p.yes, true)
		setMessage("Not played.", styleDim)
		if logErr != "" {
			message += " · log: " + logErr
		}
	}

	askHint := func() {
		if hintBusy {
			return
		}
		if hintLevel >= hint.Levels {
			hintText = "No more hints."
			return
		}
		if hintMove == nil {
			if bestMove == nil {
				hintText = "hint: engine not configured"
				return
			}
			hintBusy = true
			hintPly = g.Position().Ply()
			hintText = "Thinking…"
			pos := g.Position()
			go func() {
				engineMu <- struct{}{}
				move, err := bestMove(pos)
				<-engineMu
				hintCh <- engineResult{move: move, err: err}
			}()
			return
		}
		hintLevel++
		if text, ok := hint.Move(g.Position(), hintMove, hintSAN, hintLevel); ok {
			hintText = text
		}
	}

	takeBack := func() {
		if pending != nil || engineBusy || g.Turn() != player || g.IsOver() {
			return
		}
		ply := g.Position().Ply()
		removed, err := g.TakeBack(player)
		if err != nil {
			setMessage("Nothing to take back.", styleDim)
			return
		}
		var logErr string
		if recordTakeBack != nil {
			if err := recordTakeBack(ply); err != nil {
				logErr = err.Error()
			}
		}
		buffer = ""
		engineText = ""
		resetHints()
		resetAttempt()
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
		setMessage("", styleNone)
		reanalyze()
	}

	scrollHistory := func(delta int) {
		w, h := session.Size()
		l := computeLayout(w, h)
		visible := l.history.h - 3
		if visible < 1 {
			visible = 1
		}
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

	handleKey := func(k Key) {
		switch k.Code {
		case KeyCtrlC, KeyCtrlD:
			quit = true
			return
		}
		if pending != nil {
			if k.Code == KeyRune {
				handlePending(byte(k.Rune))
			} else {
				handlePending(0)
			}
			return
		}
		switch k.Code {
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
			submit()
			return
		case KeyBackspace:
			if g.Turn() != player || engineBusy || g.IsOver() {
				return
			}
			if len(buffer) > 0 {
				buffer = buffer[:len(buffer)-1]
				backspaces++
			}
			recallIndex = -1
			setMessage("", styleNone)
			reanalyze()
			return
		case KeyCtrlU:
			if g.Turn() != player || engineBusy || g.IsOver() {
				return
			}
			backspaces += len(buffer)
			buffer = ""
			recallIndex = -1
			settle.Stop()
			setMessage("", styleNone)
			return
		case KeyRune:
		default:
			return
		}

		if engineBusy || g.Turn() != player || g.IsOver() {
			return
		}
		if buffer == "" && k.Rune == '?' {
			askHint()
			return
		}
		if buffer == "" && k.Rune == 'u' {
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
		recallIndex = -1
		setMessage("", styleNone)
		reanalyze()
	}

	render := func() {
		w, h := session.Size()
		_, _ = io.WriteString(output, renderView(viewState{
			width:         w,
			height:        h,
			game:          g,
			level:         level,
			pixel:         pixel,
			buffer:        buffer,
			message:       message,
			messageStyle:  messageStyle,
			hintText:      hintText,
			engineText:    engineText,
			stats:         stats,
			historyScroll: historyScroll,
			historyAuto:   historyAuto,
		}))
	}

	renderFinal := func() {
		var b []byte
		b = append(b, clearScreenSeq...)
		b = append(b, crlf(board.ASCII(g.Position()))...)
		switch g.Status() {
		case chess.Checkmate:
			winner := "Black"
			if g.Turn() == chess.Black {
				winner = "White"
			}
			b = append(b, []byte("Checkmate — "+winner+" wins.\r\n")...)
		case chess.Stalemate:
			b = append(b, []byte("Stalemate — draw.\r\n")...)
		default:
			b = append(b, []byte("Draw.\r\n")...)
		}
		if history := g.History(); len(history) > 0 {
			b = append(b, []byte("\r\n")...)
			b = append(b, crlf(board.History(history))...)
			b = append(b, []byte("\r\n")...)
		}
		_, _ = output.Write(b)
	}

	renderError := func() {
		_, _ = io.WriteString(output, clearScreenSeq+crlf(board.ASCII(g.Position()))+"\r\n"+crlf(message)+"\r\n")
	}

	if g.Turn() != player {
		startEngine()
	} else {
		resetAttempt()
	}
	render()

	for !quit && !fatal && !g.IsOver() {
		select {
		case k, ok := <-keyCh:
			if !ok {
				quit = true
				continue
			}
			handleKey(k)
		case <-settle.C():
			submit()
		case r := <-engineCh:
			engineBusy = false
			if r.err != nil {
				fatal = true
				setMessage("engine: "+r.err.Error(), styleRed)
				engineText = ""
				continue
			}
			if r.move == nil {
				fatal = true
				setMessage("engine: no move", styleRed)
				engineText = ""
				continue
			}
			res, err := g.ApplyMove(r.move)
			if err != nil {
				fatal = true
				setMessage("engine: "+err.Error(), styleRed)
				engineText = ""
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
				hintText = ""
				if text, ok := hint.Move(g.Position(), hintMove, hintSAN, hintLevel); ok {
					hintText = text
				}
			}
		case <-session.Resizes():
		}
		if !quit && !fatal && !g.IsOver() {
			render()
		}
	}

	settle.Stop()
	if fatal {
		_ = session.Close()
		renderError()
		return 1, nil
	}
	if quit {
		if pending != nil {
			p := pending
			pending = nil
			_ = logAttempt(Attempt{
				Typed:      p.typed,
				Result:     p.yes,
				Declined:   true,
				Keystrokes: p.keystrokes,
				Backspaces: p.backspaces,
				MSFirstKey: p.msFirstKey,
				MSTotal:    p.msTotal,
				HintLevel:  p.hintLevel,
			})
			resetAttempt()
		}
		return 0, nil
	}
	_ = session.Close()
	renderFinal()
	return 0, nil
}

func historyPage(session *Session) int {
	w, h := session.Size()
	l := computeLayout(w, h)
	page := l.history.h - 3
	if page < 1 {
		return 1
	}
	return page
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
