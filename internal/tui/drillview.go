package tui

import (
	"fmt"
	"strings"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/drill"
	"github.com/patrix/chess-scribe/internal/game"
	"github.com/patrix/chess-scribe/internal/san"
)

type drillStats struct {
	exact     int
	inexact   int
	corrected int
	rejected  int
	done      int
}

func (s *drillStats) add(outcome san.Outcome) {
	switch outcome {
	case san.Exact:
		s.exact++
	case san.Inexact:
		s.inexact++
	case san.Corrected:
		s.corrected++
	default:
		s.rejected++
	}
	s.done++
}

type drillViewState struct {
	width, height int
	game          *game.Game
	drill         drill.Drill
	index, total  int
	pixel         bool
	buffer        string
	message       string
	messageStyle  style
	hintText      string
	review        bool
	cursor        chess.Square
	selected      chess.Square
	hasSelected   bool
	stats         drillStats
}

func renderDrillView(v drillViewState) string {
	c := newCanvas(v.width, v.height)
	if v.width < minWidth || v.height < minHeight {
		c.centered(v.height/2-1, "Terminal too small", styleBold)
		c.centered(v.height/2+1, fmt.Sprintf("Need at least %dx%d, current %dx%d.", minWidth, minHeight, v.width, v.height), styleDim)
		return c.String()
	}

	l := computeLayout(v.width, v.height)
	state := drillBoardState(v.game, v.drill, v.review, v.cursor, v.selected, v.hasSelected)

	boardView := viewState{game: v.game, pixel: v.pixel}
	header := fmt.Sprintf("DRILL · %s · %d/%d · %s to move",
		kindLabel(v.drill.Kind), v.index+1, v.total, v.game.Turn().Name())
	drawBoard(c, l, boardView, state, header)
	drawDivider(c, l)
	drawDrillPanel(c, l, v)
	drawInput(c, l, viewState{
		game:        v.game,
		pixel:       v.pixel,
		buffer:      v.buffer,
		placeholder: drillPlaceholder(v.drill),
		hintText:    v.hintText,
	})
	drawDrillStatus(c, l, v)
	drawDrillHelp(c, l, v)
	return c.String()
}

type drillPanelLine struct {
	text  string
	style style
}

func drillBoardState(g *game.Game, d drill.Drill, review bool, cursor, selected chess.Square, hasSelected bool) boardState {
	state := analyzeBoard(g)
	switch {
	case d.Kind == drill.Coordinate:
		state.mark = d.Square
	case d.Kind == drill.Reading && !review:
		state.mark = cursor
		if hasSelected {
			state.lastFrom = selected
		}
	case d.Move != nil:
		state.lastFrom = d.Move.S1()
		state.lastTo = d.Move.S2()
	}
	return state
}

func drawDrillPanel(c *canvas, l layout, v drillViewState) {
	c.box(l.history.x, l.history.y, l.history.w, l.history.h, styleDim)
	if l.history.h < 3 {
		return
	}
	c.text(l.history.x+2, l.history.y, " DRILL ", styleHeader)

	innerX := l.history.x + 2
	innerW := l.history.w - 4
	innerY := l.history.y + 1
	bottom := l.history.bottom() - 1
	if innerW < 1 {
		return
	}

	lines := []drillPanelLine{
		{strings.ToUpper(kindLabel(v.drill.Kind)), styleBold},
		{fmt.Sprintf("Drill %d of %d", v.index+1, v.total), styleDim},
		{"", styleNone},
		{v.drill.Prompt(), styleNone},
		{"", styleNone},
	}
	if v.review {
		answer := "Answer: " + v.drill.Target()
		answerStyle := styleGreen
		if v.message != "" {
			answer = v.message
			answerStyle = v.messageStyle
		}
		lines = append(lines,
			drillPanelLine{answer, answerStyle},
			drillPanelLine{reviewPrompt(v.index, v.total), styleDim},
		)
	} else if v.message != "" {
		lines = append(lines, drillPanelLine{v.message, v.messageStyle})
	} else if v.drill.Kind == drill.Reading {
		lines = append(lines, drillPanelLine{"Pick the piece, then its destination.", styleDim})
	} else {
		lines = append(lines, drillPanelLine{"Answers submit automatically.", styleDim})
	}

	y := innerY
	for _, line := range lines {
		if line.text == "" {
			y++
			continue
		}
		for _, wrapped := range wrapText(line.text, innerW) {
			if y >= bottom {
				return
			}
			c.textN(innerX, y, innerW, wrapped, line.style)
			y++
		}
	}
}

func reviewPrompt(index, total int) string {
	if index+1 >= total {
		return "Enter to finish."
	}
	return "Enter for the next drill."
}

func drawDrillStatus(c *canvas, l layout, v drillViewState) {
	stats := fmt.Sprintf("exact %d · inexact %d · corrected %d · rejected %d · %d/%d",
		v.stats.exact, v.stats.inexact, v.stats.corrected, v.stats.rejected, v.stats.done, v.total)
	if v.drill.Kind == drill.Reading && !v.review {
		where := "cursor " + v.cursor.String()
		if v.hasSelected {
			where = "from " + v.selected.String() + " · pick destination"
		}
		c.textN(1, l.statusY, v.width-2, where+" · "+stats, styleCyan)
		return
	}
	c.textN(1, l.statusY, v.width-2, stats, styleDim)
}

func drawDrillHelp(c *canvas, l layout, v drillViewState) {
	if v.review {
		next := "Enter next drill · Ctrl-C ends the drill"
		if v.index+1 >= v.total {
			next = "Enter to finish · Ctrl-C ends the drill"
		}
		c.text(1, l.help1Y, next, styleDim)
		c.text(1, l.help2Y, "The answer is shown in the input panel.", styleDim)
		return
	}
	if v.drill.Kind == drill.Reading {
		c.text(1, l.help1Y, "↑↓←→ move · Enter select · Backspace cancels", styleDim)
		c.text(1, l.help2Y, "? hint · Ctrl-C ends the drill", styleDim)
		return
	}
	c.text(1, l.help1Y, "? hint · Enter submits · Backspace edits", styleDim)
	c.text(1, l.help2Y, "Ctrl-C ends the drill · q is input, not quit", styleDim)
}

func kindLabel(kind drill.Kind) string {
	return strings.ReplaceAll(string(kind), "_", " ")
}

func drillPlaceholder(d drill.Drill) string {
	switch d.Kind {
	case drill.Coordinate:
		return "Type a square."
	case drill.Reading:
		return "Pick the piece, then its destination."
	default:
		return "Type the move."
	}
}

func drillVerdict(d drill.Drill, result san.Result, outcome san.Outcome) (string, style) {
	switch outcome {
	case san.Exact:
		return "✓ " + d.Target(), styleGreen
	case san.Inexact:
		return "✓ " + d.Target() + " — " + result.Explanation, styleAmber
	case san.Corrected:
		return "✓ " + d.Target() + " (corrected)", styleAmber
	default:
		return "✗ " + result.Explanation, styleRed
	}
}
