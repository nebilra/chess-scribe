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

type engineResult struct {
	move *chess.Move
	err  error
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

func Play(g *game.Game, input *os.File, output io.Writer, player chess.Color, bestMove EngineFunc) (int, error) {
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
	var pending *san.Result
	engineBusy := false
	fatal := false
	quit := false
	engineCh := make(chan engineResult, 1)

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

	apply := func(res san.Result) {
		if err := g.Apply(res); err != nil {
			status = "apply: " + err.Error()
			return
		}
		buffer = ""
		status = verdict(res)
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
		switch res.Outcome {
		case san.Rejected:
			buffer = ""
			status = "✗ " + res.Explanation
		case san.Corrected:
			buffer = ""
			pending = &res
			status = "Did you mean " + res.Suggestion + "? [y/n]"
		default:
			apply(res)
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
		res := *pending
		pending = nil
		if b == 'y' || b == 'Y' {
			apply(res)
			return
		}
		status = "Not played."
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
			}
			status = ""
			reanalyze()
		case b == 21:
			buffer = ""
			stopTimer()
			status = ""
		case b >= 32 && b <= 126:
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
