// Package complete classifies a partially typed move buffer so a UI can decide
// when to submit it. It is pure: timers and key handling belong to the caller.
package complete

import (
	"strings"
	"time"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/san"
)

type Status int

const (
	// Incomplete means more characters can still form a move.
	Incomplete Status = iota
	// Complete means the buffer is a syntactically complete move token.
	// Result may still be a rejection; the caller decides what to show.
	Complete
	// Invalid means the buffer cannot become a move in this notation.
	Invalid
)

type State struct {
	Status Status
	Result san.Result
}

// SettleDelay is the suggested wait after a Complete buffer before submitting,
// so a third o/0 or a check suffix can still arrive.
const SettleDelay = 250 * time.Millisecond

const allowedChars = "abcdefgh12345678KQRBNPkqrbnpx=+#-0O"

func Analyze(pos *chess.Position, buffer string) State {
	if strings.TrimSpace(buffer) == "" {
		return State{Status: Incomplete}
	}

	text := san.Normalize(buffer)
	if text == "" {
		return State{Status: Invalid}
	}
	for i := 0; i < len(text); i++ {
		if !strings.ContainsRune(allowedChars, rune(text[i])) {
			return State{Status: Invalid}
		}
	}

	if !san.IsCompleteShape(text) {
		return State{Status: Incomplete}
	}

	result := san.Resolve(pos, buffer)
	if result.Outcome == san.Rejected {
		if result.Class == san.PromotionSyntax {
			return State{Status: Incomplete}
		}
		if pos != nil {
			for _, move := range pos.ValidMoves() {
				uci := (chess.UCINotation{}).Encode(pos, &move)
				if len(uci) > len(text) && strings.HasPrefix(uci, text) {
					return State{Status: Incomplete}
				}
			}
		}
	}
	return State{Status: Complete, Result: result}
}
