package tui

import (
	"errors"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"golang.org/x/term"
)

// Session owns the raw-terminal state shared by interactive screens. It uses
// the alternate screen, watches for resize, and restores the terminal and
// cursor when closed.
type Session struct {
	input     *os.File
	output    io.Writer
	state     *term.State
	keys      <-chan Key
	resize    chan os.Signal
	closeOnce sync.Once
	closeErr  error
}

// OpenSession enters the alternate screen, puts the terminal in raw mode,
// hides the cursor, and starts reading keys. Callers must close the session
// before exiting.
func OpenSession(input *os.File, output io.Writer) (*Session, error) {
	if input == nil {
		return nil, errors.New("tui: no input")
	}
	if output == nil {
		return nil, errors.New("tui: no output")
	}
	state, err := term.MakeRaw(int(input.Fd()))
	if err != nil {
		return nil, err
	}

	s := &Session{input: input, output: output, state: state}
	_, _ = io.WriteString(output, enterAltScreenSeq)
	hideCursor(output)

	s.resize = make(chan os.Signal, 1)
	watchResize(s.resize)

	ch := make(chan Key, 64)
	go decodeKeys(input, ch)
	s.keys = ch
	return s, nil
}

// Keys yields decoded key presses. The channel closes when input ends.
func (s *Session) Keys() <-chan Key {
	return s.keys
}

// Resizes fires when the terminal changes size.
func (s *Session) Resizes() <-chan os.Signal {
	return s.resize
}

// Size reports the current terminal size, falling back to 80x24.
func (s *Session) Size() (int, int) {
	width, height, err := term.GetSize(int(s.input.Fd()))
	if err != nil || width <= 0 || height <= 0 {
		return 80, 24
	}
	return width, height
}

// Close restores the cursor, leaves the alternate screen, and restores the
// original terminal mode.
func (s *Session) Close() error {
	s.closeOnce.Do(func() {
		stopResize(s.resize)
		showCursor(s.output)
		_, _ = io.WriteString(s.output, leaveAltScreenSeq)
		s.closeErr = term.Restore(int(s.input.Fd()), s.state)
	})
	return s.closeErr
}

// SettleTimer fires once after a delay elapses without being reset. Reset and
// Stop are safe to call when the timer is not running.
type SettleTimer struct {
	delay time.Duration
	timer *time.Timer
	ch    <-chan time.Time
}

func NewSettleTimer(delay time.Duration) *SettleTimer {
	return &SettleTimer{delay: delay}
}

// Reset restarts the countdown.
func (t *SettleTimer) Reset() {
	t.ResetAfter(t.delay)
}

// ResetAfter restarts the countdown with a one-off delay. The normal delay is
// used again on the next Reset.
func (t *SettleTimer) ResetAfter(delay time.Duration) {
	t.Stop()
	t.timer = time.NewTimer(delay)
	t.ch = t.timer.C
}

// Stop cancels the countdown.
func (t *SettleTimer) Stop() {
	if t.timer != nil {
		t.timer.Stop()
		t.timer = nil
	}
	t.ch = nil
}

// C is the channel that receives the expiry time. It is nil while stopped.
func (t *SettleTimer) C() <-chan time.Time {
	return t.ch
}

const (
	hideCursorSeq     = "\x1b[?25l"
	showCursorSeq     = "\x1b[?25h"
	enterAltScreenSeq = "\x1b[?1049h"
	leaveAltScreenSeq = "\x1b[?1049l"
	clearScreenSeq    = "\x1b[2J\x1b[H"
)

func hideCursor(w io.Writer) {
	_, _ = io.WriteString(w, hideCursorSeq)
}

func showCursor(w io.Writer) {
	_, _ = io.WriteString(w, showCursorSeq)
}

func crlf(s string) string {
	return strings.ReplaceAll(s, "\n", "\r\n")
}
