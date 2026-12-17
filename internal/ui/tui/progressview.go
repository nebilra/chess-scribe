package tui

import (
	"fmt"
	"strings"

	"github.com/patrix/chess-scribe/internal/progress"
)

type progressViewState struct {
	width, height int
	report        progress.Report
	scroll        int
}

func renderProgressView(v progressViewState) string {
	c := newCanvas(v.width, v.height)
	if v.width < minWidth || v.height < minHeight {
		c.centered(v.height/2-1, "Terminal too small", styleBold)
		c.centered(v.height/2+1, fmt.Sprintf("Need at least %dx%d, current %dx%d.", minWidth, minHeight, v.width, v.height), styleDim)
		return c.String()
	}

	l := computeLayout(v.width, v.height)
	drawHeader(c, l, "PROGRESS", "the last 30 days, against the 30 before", "read only", styleFaint)
	c.fill(0, l.contentY, v.width, l.contentH, activeTheme.Surface)
	c.background(activeTheme.Surface)
	defer c.background(activeTheme.Background)

	top := l.contentY
	x := 2
	w := v.width - 4
	drawSection(c, x, top, w, "last 30 days")
	innerX := x
	innerW := w
	rowY := top + 2
	drawProgressMetric(c, innerX, rowY, innerW, "exact rate", v.report.Exact.Value,
		v.report.Exact.Trend, progressTrendStyle(v.report.Exact.Trend, true), v.report.Exact.Sample)
	drawProgressMetric(c, innerX, rowY+1, innerW, "errors / 100", v.report.Errors.Value,
		v.report.Errors.Trend, progressTrendStyle(v.report.Errors.Trend, false), "")
	drawProgressMetric(c, innerX, rowY+2, innerW, "drill median", v.report.Drill.Value,
		v.report.Drill.Trend, progressTrendStyle(v.report.Drill.Trend, false), v.report.Drill.Sample)
	drawProgressMetric(c, innerX, rowY+3, innerW, "games completed", fmt.Sprintf("%d", v.report.GamesCompleted),
		"", styleDim, "")

	modesY := top + 6
	drawSection(c, x, modesY, w, "by mode")
	drawProgressModes(c, v, x, modesY+2, w)
	classesY := top + 12
	drawProgressClasses(c, v, x, classesY, w, l.contentY+l.contentH)

	drawFooter(c, l, "Trends compare the last 30 days with the 30 before.", "", "↑/↓ or j/k scroll classes · q or Esc returns")
	return c.String()
}

func drawProgressMetric(c *canvas, x, y, w int, label, value, trend string, trendStyle style, sample string) {
	labelW := 18
	c.textN(x, y, labelW, label, styleFaint)
	c.textN(x+labelW, y, 7, fmt.Sprintf("%6s", value), styleBold)
	if trend != "" {
		c.textN(x+labelW+8, y, 12, trend, trendStyle)
	}
	if sample != "" && w > 42 {
		c.textN(x+labelW+22, y, w-(labelW+22), sample, styleFaint)
	}
}

func drawProgressClasses(c *canvas, v progressViewState, x, y, w, bottom int) {
	drawSection(c, x, y, w, "error classes")
	headerY := y + 1
	if headerY >= bottom {
		return
	}
	height := bottom - y
	c.textN(x, headerY, 26, "CLASS", styleFaint)
	c.textN(x+27, headerY, 7, "ERRORS", styleFaint)
	c.textN(x+36, headerY, 8, "TREND", styleFaint)
	if w > 48 {
		c.textN(x+46, headerY, w-46, "NOTE", styleFaint)
	}

	if len(v.report.Classes) == 0 {
		c.textN(x, headerY+1, w, "No errors recorded in the last 30 days.", styleGreen)
		return
	}

	visible := height - 3
	if visible < 1 {
		visible = 1
	}
	offset, maxScroll := historyWindow(len(v.report.Classes), visible, v.scroll, false)
	for i := 0; i < visible; i++ {
		index := offset + i
		if index >= len(v.report.Classes) {
			break
		}
		row := v.report.Classes[index]
		y := headerY + 1 + i
		c.textN(x, y, 26, row.Label, styleNone)
		c.textN(x+27, y, 7, fmt.Sprintf("%6d", row.Count), styleNone)
		c.textN(x+36, y, 2, row.Trend, progressTrendStyle(row.Trend, false))
		if row.Note != "" && w > 48 {
			c.textN(x+46, y, w-46, row.Note, styleFaint)
		}
	}

	if maxScroll > 0 {
		indicator := fmt.Sprintf("%d/%d", offset+1, maxScroll+1)
		c.textN(x+w-len(indicator), y, len(indicator), indicator, styleFaint)
		if offset > 0 {
			c.set(x+w-len(indicator)-2, y, '↑', styleFaint)
		}
		if offset < maxScroll {
			c.set(x+w-len(indicator)-2, y, '↓', styleFaint)
		}
	}
}

func drawProgressModes(c *canvas, v progressViewState, x, y, w int) {
	c.textN(x, y, 14, "MODE", styleFaint)
	c.textN(x+15, y, 7, "EXACT", styleFaint)
	c.textN(x+23, y, 7, "GAMES", styleFaint)
	c.textN(x+31, y, 11, "ERR/100", styleFaint)
	c.textN(x+43, y, 9, "clean", styleFaint)
	for i, row := range v.report.Modes {
		if i >= 2 {
			break
		}
		rowY := y + 1 + i
		c.textN(x, rowY, 14, row.Label, styleNone)
		c.textN(x+15, rowY, 7, fmt.Sprintf("%6s", row.Exact), styleBold)
		c.textN(x+23, rowY, 7, fmt.Sprintf("%6d", row.Games), styleNone)
		c.textN(x+31, rowY, 11, fmt.Sprintf("%10s", row.Errors), styleNone)
		clean := "—"
		if row.CleanSheets > 0 {
			clean = fmt.Sprintf("%d", row.CleanSheets)
		}
		c.textN(x+43, rowY, 9, clean, styleFaint)
	}
}

func progressClassRect(width, height int) rect {
	l := computeLayout(width, height)
	classesY := l.contentY + 12
	return rect{x: 2, y: classesY, w: width - 4, h: l.contentY + l.contentH - classesY}
}

func progressClassWindow(width, height, scroll, total int) (int, int) {
	box := progressClassRect(width, height)
	visible := box.h - 3
	if visible < 1 {
		visible = 1
	}
	return historyWindow(total, visible, scroll, false)
}

// progressTrendStyle colours a trend by whether its direction is an
// improvement: exact rate wants up, error and time metrics want down.
func progressTrendStyle(trend string, upGood bool) style {
	switch {
	case strings.HasPrefix(trend, "↑"):
		if upGood {
			return styleGreen
		}
		return styleRed
	case strings.HasPrefix(trend, "↓"):
		if upGood {
			return styleRed
		}
		return styleGreen
	default:
		return styleFaint
	}
}
