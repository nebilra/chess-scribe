package gui

import (
	"time"

	"github.com/patrix/chess-scribe/internal/session"
)

// settleBinding schedules one session's pending automatic submission. The
// session owns the deadline and generation; the binding only maps its active
// timer onto time.AfterFunc.
type settleBinding struct {
	timer *time.Timer
	gen   uint64
	token int
}

func (b *settleBinding) stop() {
	if b.timer != nil {
		b.timer.Stop()
		b.timer = nil
	}
	b.gen = 0
	b.token = 0
}

func (b *settleBinding) sync(token int, settle session.SettleState, onFire func(int, uint64)) {
	if !settle.Active {
		b.stop()
		return
	}
	if b.timer != nil && b.gen == settle.Gen && b.token == token {
		return
	}
	if b.timer != nil {
		b.timer.Stop()
	}
	b.token = token
	b.gen = settle.Gen
	gen := settle.Gen
	delay := time.Until(settle.At)
	if delay < 0 {
		delay = 0
	}
	b.timer = time.AfterFunc(delay, func() {
		onFire(token, gen)
	})
}
