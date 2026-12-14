package tui

import (
	"fmt"
	"strings"

	"github.com/patrix/chess-scribe/internal/progress"
)

const (
	progressMetricsY = 1
	progressMetricsH = 6
	progressModesY   = progressMetricsY + progressMetricsH
	progressModesH   = 5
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
	c.text(2, 0, "PROGRESS", styleHeader)

	boxW := v.width - 4
	c.box(2, progressMetricsY, boxW, progressMetricsH, styleDim)
	c.text(4, progressMetricsY, " LAST 30 DAYS ", styleHeader)

	innerX := 4
	innerW := boxW - 4
	rowY := progressMetricsY + 1
	drawProgressMetric(c, innerX, rowY, innerW, "exact rate", v.report.Exact.Value,
		v.report.Exact.Trend, progressTrendStyle(v.report.Exact.Trend, true), v.report.Exact.Sample)
	drawProgressMetric(c, innerX, rowY+1, innerW, "errors / 100", v.report.Errors.Value,
		v.report.Errors.Trend, progressTrendStyle(v.report.Errors.Trend, false), "")
	drawProgressMetric(c, innerX, rowY+2, innerW, "drill median", v.report.Drill.Value,
		v.report.Drill.Trend, progressTrendStyle(v.report.Drill.Trend, false), v.report.Drill.Sample)
	drawProgressMetric(c, innerX, rowY+3, innerW, "games completed", fmt.Sprintf("%d", v.report.GamesCompleted),
		"", styleDim, "")
	drawProgressModes(c, v)
	drawProgressClasses(c, v)

	c.textN(1, l.statusY, v.width-2, "Read-only report · values come from the submission log.", styleDim)
	c.text(1, l.help1Y, "↑/↓ or j/k scroll classes · q or Esc returns", styleDim)
	c.text(1, l.help2Y, "Trends compare the last 30 days with the 30 before.", styleDim)
	return c.String()
}

func drawProgressMetric(c *canvas, x, y, w int, label, value, trend string, trendStyle style, sample string) {
	c.textN(x, y, 18, label, styleNone)
	c.textN(x+18, y, 6, fmt.Sprintf("%6s", value), styleBold)
	if trend != "" {
		c.textN(x+26, y, 14, trend, trendStyle)
	}
	if sample != "" {
		c.textN(x+41, y, w-41, sample, styleDim)
	}
}

func drawProgressClasses(c *canvas, v progressViewState) {
	box := progressClassRect(v.width, v.height)
	c.box(box.x, box.y, box.w, box.h, styleDim)
	if box.h < 4 {
		return
	}
	c.text(box.x+2, box.y, " CLASSES ", styleHeader)

	innerX := box.x + 2
	innerW := box.w - 4
	c.textN(innerX, box.y+1, 24, "class", styleDim)
	c.textN(innerX+25, box.y+1, 6, "errors", styleDim)
	c.textN(innerX+34, box.y+1, innerW-34, "trend", styleDim)

	if len(v.report.Classes) == 0 {
		c.textN(innerX, box.y+2, innerW, "No errors recorded in the last 30 days.", styleDim)
		return
	}

	visible := box.h - 3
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
		y := box.y + 2 + i
		c.textN(innerX, y, 24, row.Label, styleNone)
		c.textN(innerX+25, y, 6, fmt.Sprintf("%6d", row.Count), styleNone)
		c.textN(innerX+34, y, 1, row.Trend, progressTrendStyle(row.Trend, false))
		if row.Note != "" {
			c.textN(innerX+38, y, innerW-38, row.Note, styleDim)
		}
	}

	if maxScroll > 0 {
		if offset > 0 {
			c.set(box.x+box.w-3, box.y, '↑', styleDim)
		}
		if offset < maxScroll {
			c.set(box.x+box.w-3, box.y+box.h-1, '↓', styleDim)
		}
	}
}

func drawProgressModes(c *canvas, v progressViewState) {
	c.box(2, progressModesY, v.width-4, progressModesH, styleDim)
	c.text(4, progressModesY, " BY MODE ", styleHeader)
	innerX := 4
	innerW := v.width - 8
	c.textN(innerX, progressModesY+1, 14, "mode", styleDim)
	c.textN(innerX+15, progressModesY+1, 6, "exact", styleDim)
	c.textN(innerX+23, progressModesY+1, 6, "games", styleDim)
	c.textN(innerX+31, progressModesY+1, 10, "errors/100", styleDim)
	c.textN(innerX+43, progressModesY+1, innerW-43, "clean", styleDim)
	for i, row := range v.report.Modes {
		if i >= 2 {
			break
		}
		y := progressModesY + 2 + i
		c.textN(innerX, y, 14, row.Label, styleNone)
		c.textN(innerX+15, y, 6, fmt.Sprintf("%6s", row.Exact), styleBold)
		c.textN(innerX+23, y, 6, fmt.Sprintf("%6d", row.Games), styleNone)
		c.textN(innerX+31, y, 10, fmt.Sprintf("%10s", row.Errors), styleNone)
		clean := "—"
		if row.CleanSheets > 0 {
			clean = fmt.Sprintf("%d", row.CleanSheets)
		}
		c.textN(innerX+43, y, innerW-43, clean, styleDim)
	}
}

func progressClassRect(width, height int) rect {
	l := computeLayout(width, height)
	y := progressModesY + progressModesH
	return rect{x: 2, y: y, w: width - 4, h: l.contentH - y}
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
		return styleDim
	}
}
