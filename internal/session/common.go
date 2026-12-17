// Package session owns the rules and state machines shared by the terminal,
// desktop, and line-based front ends. It has no terminal, web, or goroutine
// dependencies; adapters feed it input and time, run engine work, and render
// its state.
package session

import (
	"strings"
	"time"

	"github.com/patrix/chess-scribe/internal/san"
	"github.com/patrix/chess-scribe/internal/store"
)

// Style names a semantic message style. Front ends map these to their own
// palette tokens.
type Style string

const (
	StyleNone  Style = "none"
	StyleDim   Style = "dim"
	StyleAmber Style = "amber"
	StyleRed   Style = "red"
	StyleCyan  Style = "cyan"
	StyleGreen Style = "green"
)

// Recorder persists one prepared submission. Front ends typically pass
// store.Store.Record with the active session ID.
type Recorder func(store.Submission) error

// SettleState describes a pending automatic submission. Adapters schedule a
// timer for At and call Settle(Gen) when it fires.
type SettleState struct {
	Active bool
	Gen    uint64
	At     time.Time
}

type settleTracker struct {
	active bool
	gen    uint64
	at     time.Time
}

func (s *settleTracker) stop() {
	s.active = false
	s.gen++
}

func (s *settleTracker) schedule(at time.Time) {
	s.active = true
	s.gen++
	s.at = at
}

func (s *settleTracker) state() SettleState {
	return SettleState{Active: s.active, Gen: s.gen, At: s.at}
}

func (s *settleTracker) matches(gen uint64) bool {
	return s.active && s.gen == gen
}

// Tally counts finalised game attempts.
type Tally struct {
	Accepted   int
	Exact      int
	Errors     int
	Streak     int
	BestStreak int
}

// Add updates the tally. Accepted means the move was played; errors are every
// non-exact outcome including rejected and declined submissions.
func (t *Tally) Add(res san.Result, declined bool) {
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

func (t Tally) ExactRate() float64 {
	if t.Accepted == 0 {
		return 0
	}
	return float64(t.Exact) / float64(t.Accepted)
}

// Mistake is one non-exact attempt kept for result review.
type Mistake struct {
	Typed   string
	Correct string
	Note    string
}

func filterPrintable(text string) string {
	var b strings.Builder
	for _, r := range text {
		if r >= 32 && r <= 126 {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func clockOr(now func() time.Time) func() time.Time {
	if now != nil {
		return now
	}
	return time.Now
}

// Plural picks the singular or plural word for a count.
func Plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// LevelBlurb returns the short description shown for an engine level.
func LevelBlurb(level int) string {
	switch {
	case level <= 1:
		return "first steps"
	case level == 2:
		return "just learning"
	case level == 3:
		return "casual"
	case level == 4:
		return "club beginner"
	case level == 5:
		return "improving"
	case level == 6:
		return "steady club player"
	case level == 7:
		return "strong club player"
	case level == 8:
		return "tournament player"
	case level == 9:
		return "expert · about 1800"
	case level == 10:
		return "master · about 1900"
	case level == 11:
		return "strong master · 1950"
	default:
		return "maximum · 2000"
	}
}

var notationTips = []string{
	"Nbd2 names the file when both knights can reach d2.",
	"A capture writes the origin file: exd5, never ed5.",
	"Castling uses the letter O: O-O and O-O-O.",
	"Promotion takes an equals sign: e8=Q, never e8Q.",
	"Check is + and mate is #; neither changes the move.",
	"! and ? are commentary, not part of the notation.",
}

// TipFor returns the rotating notation tip for a date.
func TipFor(t time.Time) string {
	return notationTips[t.YearDay()%len(notationTips)]
}
