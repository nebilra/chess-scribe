package tui

import (
	"fmt"
	"strings"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/board"
	"github.com/patrix/chess-scribe/internal/drill"
	"github.com/patrix/chess-scribe/internal/game"
	"github.com/patrix/chess-scribe/internal/session"
)

type drillStats struct {
	exact     int
	inexact   int
	corrected int
	rejected  int
	done      int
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
	return renderDrillCanvas(v).String()
}

func renderDrillCanvas(v drillViewState) *canvas {
	c := newCanvas(v.width, v.height)
	if v.width < minWidth || v.height < minHeight {
		c.centered(v.height/2-1, "Terminal too small", styleBold)
		c.centered(v.height/2+1, fmt.Sprintf("Need at least %dx%d, current %dx%d.", minWidth, minHeight, v.width, v.height), styleDim)
		return c
	}

	l := computeLayout(v.width, v.height)
	flipped := v.game != nil && v.game.Turn() == chess.Black
	presentation := drillBoardView(v.game, v.drill, v.review, v.cursor, v.selected, v.hasSelected)
	boardView := viewState{game: v.game, pixel: v.pixel, flipped: flipped, player: v.game.Turn(), playerKnown: true}
	context := fmt.Sprintf("DRILL · %s · %d/%d · %s to move", kindLabel(v.drill.Kind), v.index+1, v.total, v.game.Turn().Name())
	right := "target"
	if v.review {
		right = "review"
	}
	drawHeader(c, l, "SCRIBE", context, right, styleFaint)
	drawBoard(c, l, boardView, presentation)
	drawDrillPanel(c, l, v)
	drawDrillFooter(c, l, v)
	return c
}

func drillBoardView(g *game.Game, d drill.Drill, review bool, cursor, selected chess.Square, hasSelected bool) board.View {
	marks := board.NewMarks()
	switch {
	case d.Kind == drill.Coordinate:
		marks.Mark = d.Square
	case d.Kind == drill.Reading && !review:
		marks.Mark = cursor
		if hasSelected {
			marks.Selected = selected
		}
	case d.Move != nil:
		marks.LastFrom = d.Move.S1()
		marks.LastTo = d.Move.S2()
	}
	flipped := g != nil && g.Turn() == chess.Black
	return board.Build(g, flipped, marks)
}

func drawDrillPanel(c *canvas, l layout, v drillViewState) {
	r := l.sidebar
	if r.w < 8 || r.h < 12 {
		return
	}
	c.fill(r.x, r.y, r.w, r.h, activeTheme.Surface)
	for y := r.y; y < r.bottom(); y++ {
		if l.sidebarX > 0 {
			c.set(l.sidebarX-1, y, '│', styleLine)
		}
	}
	c.background(activeTheme.Surface)
	defer c.background(activeTheme.Background)

	x := r.x + 1
	w := r.w - 2
	row := r.y + 1
	inputY := r.bottom() - 5
	limit := inputY - 1
	line := func(text string, s style) {
		if row >= limit {
			return
		}
		for _, part := range wrapText(text, w) {
			if row >= limit {
				return
			}
			c.textN(x, row, w, part, s)
			row++
		}
	}

	drawSection(c, x, r.y, w, "drill")
	c.textN(x, row, w, strings.ToUpper(kindLabel(v.drill.Kind)), styleHeader)
	row++
	c.textN(x, row, w, fmt.Sprintf("%d of %d", v.index+1, v.total), styleFaint)
	row++
	drawSetProgress(c, x, row, w, v.index, v.total)
	row += 2
	if v.drill.Kind == drill.Reading && !v.review && v.hasSelected {
		c.textN(x, row, w, "from "+v.selected.String()+" · pick destination", styleInfo)
	} else if v.drill.Kind == drill.Reading && !v.review {
		c.textN(x, row, w, "cursor "+v.cursor.String(), styleInfo)
	}
	row++
	line(v.drill.Prompt(), styleNone)

	drawSection(c, x, inputY, w, "input")
	row = inputY + 1
	limit = r.bottom() - 1
	if v.review {
		answer := "Answer " + v.drill.Target()
		as := styleGreen
		if v.message != "" {
			answer = v.message
			as = v.messageStyle
		}
		line(answer, as)
		line(reviewPrompt(v.index, v.total), styleFaint)
		return
	}
	if v.buffer == "" {
		c.textN(x, row, w, "› ", styleAccent)
		c.textN(x+2, row, w-2, session.DrillPlaceholder(v.drill), styleFaint)
		row++
	} else {
		c.textN(x, row, w, "› "+v.buffer, styleBold)
		row++
	}
	if v.hintText != "" {
		line(v.hintText, styleInfo)
	} else if v.message != "" {
		line(v.message, v.messageStyle)
	} else if v.drill.Kind == drill.Reading {
		line("Pick the piece, then its destination.", styleFaint)
	} else {
		line("Answers submit automatically when complete.", styleFaint)
	}
}

// drawSetProgress shows a ten-segment bar for the current drill set, so the
// player can see how much work is left without reading the counter.
func drawSetProgress(c *canvas, x, y, w, index, total int) {
	segments := 10
	if total < segments {
		segments = total
	}
	if segments < 1 || w < segments {
		return
	}
	for i := 0; i < segments; i++ {
		glyph := '▱'
		s := styleLine
		if i < index*segments/total {
			glyph, s = '▰', styleAccent
		}
		c.set(x+i, y, glyph, s)
	}
}

func reviewPrompt(index, total int) string {
	if index+1 >= total {
		return "Enter to finish."
	}
	return "Enter for the next drill."
}

func drawDrillFooter(c *canvas, l layout, v drillViewState) {
	stats := fmt.Sprintf("exact %d · inexact %d · corrected %d · rejected %d · %d/%d",
		v.stats.exact, v.stats.inexact, v.stats.corrected, v.stats.rejected, v.stats.done, v.total)
	keys := "? hint · Ctrl-C ends the drill"
	secondary := "Backspace edits · q is input, not quit"
	if v.review {
		keys = "Enter next drill · Ctrl-C ends the drill"
		secondary = "The answer is shown in the input panel."
	} else if v.drill.Kind == drill.Reading {
		keys = "↑↓←→ move · Enter select · Backspace cancels"
		secondary = "? hint · Ctrl-C ends the drill"
	}
	drawFooter(c, l, stats, keys, secondary)
}

func kindLabel(kind drill.Kind) string {
	return strings.ReplaceAll(string(kind), "_", " ")
}
