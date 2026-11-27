// Package tui is the raw-terminal front end. It owns key handling, the
// settle timer, and rendering; game and notation logic live elsewhere.
package tui

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/corentings/chess/v2"
	"golang.org/x/term"

	"github.com/patrix/chess-scribe/internal/board"
	"github.com/patrix/chess-scribe/internal/complete"
	"github.com/patrix/chess-scribe/internal/game"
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
}

// Recorder persists one submission. A nil recorder disables logging.
type Recorder func(Attempt) error

type engineResult struct {
	move *chess.Move
	err  error
}

type pendingCorrection struct {
	res        san.Result
	typed      string
	keystrokes int
	backspaces int
	msFirstKey int
	msTotal    int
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

func Play(g *game.Game, input *os.File, output io.Writer, player chess.Color, bestMove EngineFunc, record Recorder) (int, error) {
	if g == nil {
		return 1, errors.New("tui: no game")
	}
	if input == nil {
		return 1, errors.New("tui: no input")
	}
	oldState, err := term.MakeRaw(int(input.Fd()))
	if err != nil {
		return 1, err
	}
	defer func() { _ = term.Restore(int(input.Fd()), oldState) }()
	fmt.Fprint(output, "\x1b[?25l")
	defer fmt.Fprint(output, "\x1b[?25h")

	buffer := ""
	status := ""
	engineStatus := ""
	boardDirty := true
	var pending *pendingCorrection
	engineBusy := false
	fatal := false
	quit := false
	engineCh := make(chan engineResult, 1)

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

	keyCh := make(chan byte, 32)
	go readKeys(input, keyCh)

	var timer *time.Timer
	var timerC <-chan time.Time
	stopTimer := func() {
		if timer != nil {
			timer.Stop()
			timer = nil
		}
		timerC = nil
	}
	resetTimer := func() {
		stopTimer()
		timer = time.NewTimer(complete.SettleDelay)
		timerC = timer.C
	}

	startEngine := func() {
		if bestMove == nil {
			fatal = true
			status = "engine: not configured"
			return
		}
		if engineBusy {
			return
		}
		engineBusy = true
		engineStatus = "engine thinking…"
		pos := g.Position()
		go func() {
			move, err := bestMove(pos)
			engineCh <- engineResult{move: move, err: err}
		}()
	}

	apply := func(res san.Result, typed string, keys, backs, msFirst, msTotal int) {
		logErr := logAttempt(Attempt{
			Typed:      typed,
			Result:     res,
			Keystrokes: keys,
			Backspaces: backs,
			MSFirstKey: msFirst,
			MSTotal:    msTotal,
		})
		resetAttempt()
		if err := g.Apply(res); err != nil {
			status = "apply: " + err.Error()
			if logErr != "" {
				status += " · log: " + logErr
			}
			return
		}
		buffer = ""
		status = verdict(res)
		if logErr != "" {
			status += " · log: " + logErr
		}
		boardDirty = true
		if !g.IsOver() && g.Turn() != player {
			startEngine()
		}
	}

	submit := func() {
		stopTimer()
		if pending != nil || engineBusy || g.Turn() != player || g.IsOver() {
			return
		}
		if buffer == "" {
			return
		}
		state := complete.Analyze(g.Position(), buffer)
		switch state.Status {
		case complete.Incomplete:
			status = "Move is incomplete."
			return
		case complete.Invalid:
			status = "Not a move."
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
			})
			resetAttempt()
			buffer = ""
			status = "✗ " + res.Explanation
			if logErr != "" {
				status += " · log: " + logErr
			}
		case san.Corrected:
			pending = &pendingCorrection{
				res:        res,
				typed:      buffer,
				keystrokes: keys,
				backspaces: backs,
				msFirstKey: msFirst,
				msTotal:    msTotal,
			}
			buffer = ""
			status = "Did you mean " + res.Suggestion + "? [y/N]"
		default:
			apply(res, buffer, keys, backs, msFirst, msTotal)
		}
	}

	reanalyze := func() {
		stopTimer()
		if buffer == "" {
			return
		}
		switch complete.Analyze(g.Position(), buffer).Status {
		case complete.Complete:
			resetTimer()
		case complete.Invalid:
			status = "Not a move."
		}
	}

	handlePending := func(b byte) {
		if pending == nil {
			return
		}
		p := pending
		pending = nil
		if b == 'y' || b == 'Y' {
			apply(p.res, p.typed, p.keystrokes, p.backspaces, p.msFirstKey, p.msTotal)
			return
		}
		logErr := logAttempt(Attempt{
			Typed:      p.typed,
			Result:     p.res,
			Declined:   true,
			Keystrokes: p.keystrokes,
			Backspaces: p.backspaces,
			MSFirstKey: p.msFirstKey,
			MSTotal:    p.msTotal,
		})
		resetAttempt()
		status = "Not played."
		if logErr != "" {
			status += " · log: " + logErr
		}
	}

	escState := 0
	handleKey := func(b byte) {
		if b == 3 || b == 4 {
			quit = true
			return
		}
		if b == 27 {
			escState = 1
			return
		}
		if escState == 1 {
			if b == '[' || b == 'O' {
				escState = 2
			} else {
				escState = 0
			}
			return
		}
		if escState == 2 {
			if b >= 0x40 && b <= 0x7e {
				escState = 0
			}
			return
		}
		if pending != nil {
			handlePending(b)
			return
		}
		if engineBusy || g.Turn() != player || g.IsOver() {
			return
		}
		switch {
		case b == 13 || b == 10:
			submit()
		case b == 127 || b == 8:
			if len(buffer) > 0 {
				buffer = buffer[:len(buffer)-1]
				backspaces++
			}
			status = ""
			reanalyze()
		case b == 21:
			backspaces += len(buffer)
			buffer = ""
			stopTimer()
			status = ""
		case b >= 32 && b <= 126:
			if firstKey.IsZero() {
				firstKey = time.Now()
			}
			keystrokes++
			buffer += string(b)
			status = ""
			reanalyze()
		}
	}

	renderDynamic := func() {
		var b strings.Builder
		b.WriteString("\x1b[u\x1b[J")
		fmt.Fprintf(&b, "You: %s▌\r\n", buffer)
		if status != "" {
			b.WriteString(crlf(status))
			b.WriteString("\r\n")
		}
		if engineStatus != "" {
			b.WriteString(crlf(engineStatus))
			b.WriteString("\r\n")
		}
		b.WriteString("Auto-submits after a pause · Enter submits now · Backspace edits · Ctrl-C quits\r\n")
		_, _ = io.WriteString(output, b.String())
	}

	renderFull := func() {
		var b strings.Builder
		b.WriteString("\x1b[2J\x1b[H")
		b.WriteString(crlf(board.ASCII(g.Position())))
		fmt.Fprintf(&b, "%s to move · move %d\r\n", g.Turn().Name(), (g.Position().Ply()+1)/2)
		if history := g.History(); len(history) > 0 {
			b.WriteString(crlf(board.History(history)))
			b.WriteString("\r\n")
		}
		b.WriteString("\r\n\x1b[s")
		_, _ = io.WriteString(output, b.String())
		renderDynamic()
	}

	renderFinal := func() {
		var b strings.Builder
		b.WriteString("\x1b[2J\x1b[H")
		b.WriteString(crlf(board.ASCII(g.Position())))
		switch g.Status() {
		case chess.Checkmate:
			winner := "Black"
			if g.Turn() == chess.Black {
				winner = "White"
			}
			fmt.Fprintf(&b, "Checkmate — %s wins.\r\n", winner)
		case chess.Stalemate:
			b.WriteString("Stalemate — draw.\r\n")
		default:
			b.WriteString("Draw.\r\n")
		}
		if history := g.History(); len(history) > 0 {
			b.WriteString("\r\n")
			b.WriteString(crlf(board.History(history)))
			b.WriteString("\r\n")
		}
		_, _ = io.WriteString(output, b.String())
	}

	renderError := func() {
		fmt.Fprintf(output, "\x1b[2J\x1b[H%s\r\n%s\r\n", crlf(board.ASCII(g.Position())), crlf(status))
	}

	if g.Turn() != player {
		startEngine()
	} else {
		resetAttempt()
	}
	renderFull()
	boardDirty = false

	for !quit && !fatal && !g.IsOver() {
		select {
		case b, ok := <-keyCh:
			if !ok {
				quit = true
				continue
			}
			handleKey(b)
		case <-timerC:
			timer = nil
			timerC = nil
			submit()
		case r := <-engineCh:
			engineBusy = false
			if r.err != nil {
				fatal = true
				status = "engine: " + r.err.Error()
				engineStatus = ""
				continue
			}
			if r.move == nil {
				fatal = true
				status = "engine: no move"
				engineStatus = ""
				continue
			}
			res, err := g.ApplyMove(r.move)
			if err != nil {
				fatal = true
				status = "engine: " + err.Error()
				engineStatus = ""
				continue
			}
			buffer = ""
			engineStatus = "engine: " + res.CanonicalSAN
			boardDirty = true
			resetAttempt()
		}
		if !quit && !fatal && !g.IsOver() {
			if boardDirty {
				renderFull()
				boardDirty = false
			} else {
				renderDynamic()
			}
		}
	}

	stopTimer()
	if fatal {
		renderError()
		return 1, nil
	}
	if quit {
		if pending != nil {
			p := pending
			pending = nil
			_ = logAttempt(Attempt{
				Typed:      p.typed,
				Result:     p.res,
				Declined:   true,
				Keystrokes: p.keystrokes,
				Backspaces: p.backspaces,
				MSFirstKey: p.msFirstKey,
				MSTotal:    p.msTotal,
			})
			resetAttempt()
		}
		return 0, nil
	}
	renderFinal()
	return 0, nil
}

func readKeys(input *os.File, ch chan<- byte) {
	defer close(ch)
	buf := make([]byte, 1)
	for {
		n, err := input.Read(buf)
		if n > 0 {
			ch <- buf[0]
		}
		if err != nil {
			return
		}
	}
}

func crlf(s string) string {
	return strings.ReplaceAll(s, "\n", "\r\n")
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
