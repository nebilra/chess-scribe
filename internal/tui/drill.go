package tui

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/complete"
	"github.com/patrix/chess-scribe/internal/drill"
	"github.com/patrix/chess-scribe/internal/game"
	"github.com/patrix/chess-scribe/internal/hint"
	"github.com/patrix/chess-scribe/internal/san"
)

// DrillAttempt is one graded drill answer, in the same shape the line drill
// stores.
type DrillAttempt struct {
	Ply          int
	FEN          string
	Typed        string
	Normalized   string
	ResolvedUCI  string
	CanonicalSAN string
	Outcome      san.Outcome
	Class        san.ErrorClass
	MS           int
	HintLevel    int
}

// DrillRecorder persists one graded answer. A nil recorder disables logging.
type DrillRecorder func(DrillAttempt) error

type drillCorrection struct {
	raw       string
	result    san.Result
	ms        int
	hintLevel int
}

// Drill runs the full-screen drill loop in its own session. Callers that
// already own a session should use DrillScreen.
func Drill(drills []drill.Drill, input *os.File, output io.Writer, noPixel bool, record DrillRecorder) ([]DrillAttempt, int, error) {
	if len(drills) == 0 {
		return nil, 0, errors.New("tui: no drills")
	}
	session, err := OpenSession(input, output)
	if err != nil {
		return nil, 1, err
	}
	defer func() { _ = session.Close() }()
	return DrillScreen(session, drills, noPixel, record)
}

// DrillScreen runs the full-screen drill loop on an existing session. It
// returns the graded attempts so the caller can print the same summary as
// line mode.
func DrillScreen(session *Session, drills []drill.Drill, noPixel bool, record DrillRecorder) ([]DrillAttempt, int, error) {
	if len(drills) == 0 {
		return nil, 0, errors.New("tui: no drills")
	}
	if session == nil {
		return nil, 1, errors.New("tui: no session")
	}

	pixel := !noPixel && pixelCapable()
	buffer := ""
	message := ""
	messageStyle := styleNone
	hintText := ""
	hintLevel := 0
	review := false
	var pending *drillCorrection
	var stats drillStats
	var attempts []DrillAttempt
	var current drill.Drill
	var currentGame *game.Game
	cursor := chess.NoSquare
	selected := chess.NoSquare
	hasSelected := false
	index := 0
	drillStart := time.Now()
	done := false
	quit := false
	exitCode := 0

	settle := NewSettleTimer(complete.SettleDelay)
	keyCh := session.Keys()

	finalize := func(raw string, result san.Result, ms, hints int) {
		outcome := result.Outcome
		class := result.Class
		if outcome == san.Rejected && class == "" {
			class = san.Unknown
		}
		resolved, canonical := "", ""
		if outcome != san.Rejected || current.Kind == drill.Reading {
			resolved = current.UCI
			canonical = current.SAN
		}
		attempt := DrillAttempt{
			Ply:          index + 1,
			FEN:          current.FEN,
			Typed:        raw,
			Normalized:   current.NormalizeAnswer(raw),
			ResolvedUCI:  resolved,
			CanonicalSAN: canonical,
			Outcome:      outcome,
			Class:        class,
			MS:           ms,
			HintLevel:    hints,
		}
		logErr := ""
		if record != nil {
			if err := record(attempt); err != nil {
				logErr = err.Error()
				exitCode = 1
			}
		}
		attempts = append(attempts, attempt)
		stats.add(outcome)
		pending = nil
		review = true
		hintText = ""
		buffer = current.Target()
		message, messageStyle = drillVerdict(current, result, outcome)
		if logErr != "" {
			message += " · log: " + logErr
		}
	}

	submit := func(auto bool) {
		settle.Stop()
		if pending != nil || review {
			return
		}
		if buffer == "" {
			return
		}
		ms := int(time.Since(drillStart).Milliseconds())
		if auto {
			ms -= int(complete.SettleDelay.Milliseconds())
			if ms < 0 {
				ms = 0
			}
		}
		raw := buffer
		result := current.Grade(raw)
		if result.Outcome == san.Corrected {
			pending = &drillCorrection{raw: raw, result: result, ms: ms, hintLevel: hintLevel}
			buffer = ""
			hintText = ""
			message = "Did you mean " + current.SAN + "? [y/n]"
			messageStyle = styleAmber
			return
		}
		finalize(raw, result, ms, hintLevel)
	}

	handleCorrection := func(r rune) {
		if pending == nil {
			return
		}
		p := pending
		pending = nil
		if r == 'y' || r == 'Y' {
			finalize(p.raw, p.result, p.ms, p.hintLevel)
			return
		}
		finalize(p.raw, san.Result{
			Outcome:     san.Rejected,
			Class:       san.FuzzyTypo,
			Suggestion:  current.SAN,
			Explanation: "You declined the correction; the move is " + current.SAN + ".",
		}, p.ms, p.hintLevel)
	}

	askHint := func() {
		if hintLevel >= hint.Levels {
			hintText = "No more hints."
			return
		}
		hintLevel++
		if text, ok := current.Hint(hintLevel); ok {
			hintText = text
		}
	}

	moveCursor := func(dx, dy int) {
		if cursor == chess.NoSquare {
			cursor = drillCursor(currentGame)
		}
		file := int(cursor.File()) + dx
		rank := int(cursor.Rank()) + dy
		if file < 0 {
			file = 0
		}
		if file > 7 {
			file = 7
		}
		if rank < 0 {
			rank = 0
		}
		if rank > 7 {
			rank = 7
		}
		cursor = chess.NewSquare(chess.File(file), chess.Rank(rank))
		message = ""
		messageStyle = styleNone
	}

	handleReading := func(k Key) {
		switch k.Code {
		case KeyCtrlC, KeyCtrlD:
			quit = true
			return
		case KeyUp:
			moveCursor(0, 1)
			return
		case KeyDown:
			moveCursor(0, -1)
			return
		case KeyLeft:
			moveCursor(-1, 0)
			return
		case KeyRight:
			moveCursor(1, 0)
			return
		case KeyBackspace:
			if hasSelected {
				hasSelected = false
				selected = chess.NoSquare
				message = ""
				messageStyle = styleNone
			}
			return
		case KeyEnter:
			pos := currentGame.Position()
			if !hasSelected {
				piece := pos.Board().Piece(cursor)
				if piece.Type() == chess.NoPieceType || piece.Color() != pos.Turn() {
					message = "Pick a piece of the side to move."
					messageStyle = styleAmber
					return
				}
				selected = cursor
				hasSelected = true
				message = "Now choose the destination."
				messageStyle = styleDim
				return
			}
			if cursor == selected {
				hasSelected = false
				selected = chess.NoSquare
				message = ""
				messageStyle = styleNone
				return
			}
			from := selected
			raw := from.String() + cursor.String()
			hasSelected = false
			selected = chess.NoSquare
			finalize(raw, current.GradeUCI(raw), int(time.Since(drillStart).Milliseconds()), hintLevel)
			return
		case KeyRune:
			if k.Rune == '?' {
				askHint()
			}
		}
	}

	updateSettle := func() {
		settle.Stop()
		message = ""
		messageStyle = styleNone
		if drillReady(current, currentGame, buffer) {
			settle.Reset()
		}
	}

	handleKey := func(k Key) {
		switch k.Code {
		case KeyCtrlC, KeyCtrlD:
			quit = true
			return
		}
		if pending != nil {
			if k.Code == KeyRune && (k.Rune == 'y' || k.Rune == 'n') {
				handleCorrection(k.Rune)
			}
			return
		}
		if review {
			if k.Code == KeyEnter || (k.Code == KeyRune && k.Rune == ' ') {
				done = true
			}
			return
		}
		if current.Kind == drill.Reading {
			handleReading(k)
			return
		}
		switch k.Code {
		case KeyEnter:
			if buffer == "" {
				message = "Type an answer."
				messageStyle = styleAmber
				return
			}
			submit(false)
			return
		case KeyBackspace:
			if len(buffer) > 0 {
				buffer = buffer[:len(buffer)-1]
			}
			updateSettle()
			return
		case KeyCtrlU:
			buffer = ""
			settle.Stop()
			message = ""
			messageStyle = styleNone
			return
		case KeyRune:
		default:
			return
		}
		if k.Rune < 32 || k.Rune > 126 {
			return
		}
		if buffer == "" && k.Rune == '?' {
			askHint()
			return
		}
		buffer += string(k.Rune)
		updateSettle()
	}

	render := func() {
		width, height := session.Size()
		_, _ = io.WriteString(session.output, renderDrillView(drillViewState{
			width:        width,
			height:       height,
			game:         currentGame,
			drill:        current,
			index:        index,
			total:        len(drills),
			pixel:        pixel,
			buffer:       buffer,
			message:      message,
			messageStyle: messageStyle,
			hintText:     hintText,
			review:       review,
			cursor:       cursor,
			selected:     selected,
			hasSelected:  hasSelected,
			stats:        stats,
		}))
	}

	for index = 0; index < len(drills) && !quit; index++ {
		current = drills[index]
		nextGame, err := game.New(current.FEN)
		if err != nil {
			return attempts, 1, fmt.Errorf("tui: drill %d: %w", index+1, err)
		}
		currentGame = nextGame
		buffer = ""
		message = ""
		messageStyle = styleNone
		hintText = ""
		hintLevel = 0
		pending = nil
		review = false
		done = false
		cursor = chess.NoSquare
		selected = chess.NoSquare
		hasSelected = false
		if current.Kind == drill.Reading {
			cursor = drillCursor(currentGame)
		}
		drillStart = time.Now()
		settle.Stop()

		for !quit && !done {
			render()
			select {
			case k, ok := <-keyCh:
				if !ok {
					quit = true
					continue
				}
				handleKey(k)
			case <-settle.C():
				submit(true)
			case <-session.Resizes():
			}
		}
	}

	settle.Stop()
	return attempts, exitCode, nil
}

func drillCursor(g *game.Game) chess.Square {
	if g != nil {
		pos := g.Position()
		for rank := chess.Rank1; rank <= chess.Rank8; rank++ {
			for file := chess.FileA; file <= chess.FileH; file++ {
				square := chess.NewSquare(file, rank)
				piece := pos.Board().Piece(square)
				if piece.Type() != chess.NoPieceType && piece.Color() == pos.Turn() {
					return square
				}
			}
		}
	}
	return chess.A1
}

// drillReady reports whether the answer is complete enough to auto-submit.
func drillReady(d drill.Drill, g *game.Game, buffer string) bool {
	text := strings.TrimSpace(buffer)
	if text == "" {
		return false
	}
	if d.Kind == drill.Coordinate {
		return len(text) >= 2
	}
	if g == nil {
		return false
	}
	return complete.Analyze(g.Position(), buffer).Status == complete.Complete
}
