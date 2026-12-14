// Package progress turns stored metrics into the values shared by the text
// report and the full-screen progress view.
package progress

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/patrix/chess-scribe/internal/san"
	"github.com/patrix/chess-scribe/internal/store"
)

// Metric is one headline value with its comparison to the previous window.
type Metric struct {
	Value  string
	Trend  string
	Sample string
}

// ClassRow is one error class in the current window.
type ClassRow struct {
	Label string
	Count int
	Trend string
	Note  string

	class san.ErrorClass
}

// ModeRow is one game mode's 30-day summary.
type ModeRow struct {
	Label       string
	Exact       string
	Games       int
	Errors      string
	CleanSheets int
}

// Report is the display form of a 30-day comparison.
type Report struct {
	Exact          Metric
	Errors         Metric
	Drill          Metric
	GamesCompleted int
	CleanSheets    int
	Modes          []ModeRow
	Classes        []ClassRow
}

func Build(p store.Progress) Report {
	cur, prev := p.Current, p.Previous
	return Report{
		Exact: Metric{
			Value:  fmt.Sprintf("%.0f%%", cur.ExactRate()*100),
			Trend:  exactTrend(cur, prev),
			Sample: fmt.Sprintf("n = %d moves", cur.Accepted),
		},
		Errors: Metric{
			Value: fmt.Sprintf("%.1f", cur.ErrorsPer100()),
			Trend: errorsTrend(cur, prev),
		},
		Drill: Metric{
			Value:  duration(cur.DrillMedianMS, cur.DrillCount),
			Trend:  drillTrend(cur, prev),
			Sample: fmt.Sprintf("n = %d drills", cur.DrillCount),
		},
		GamesCompleted: cur.GamesCompleted,
		CleanSheets:    cur.CleanSheets,
		Modes:          modeRows(p.CurrentModes),
		Classes:        classRows(cur, prev),
	}
}

func modeRows(cur store.ModeMetrics) []ModeRow {
	return []ModeRow{
		modeRow("Free Play", cur.FreePlay, false),
		modeRow("Score Sheet", cur.ScoreSheet, true),
	}
}

func modeRow(label string, cur store.ModeStats, clean bool) ModeRow {
	exact := "—"
	if cur.Accepted > 0 {
		exact = fmt.Sprintf("%.0f%%", cur.ExactRate()*100)
	}
	errors := "—"
	if cur.Accepted > 0 {
		errors = fmt.Sprintf("%.1f", cur.ErrorsPer100())
	}
	row := ModeRow{
		Label:  label,
		Exact:  exact,
		Games:  cur.Games,
		Errors: errors,
	}
	if clean {
		row.CleanSheets = cur.CleanSheets
	}
	return row
}

// ClassLabel is the display name for an error class.
func ClassLabel(class san.ErrorClass) string {
	switch class {
	case san.ChessError:
		return "chess errors"
	case san.DisambiguationMissing, san.DisambiguationWrong:
		return "disambiguation"
	case san.ReadingError:
		return "reading"
	default:
		return strings.ReplaceAll(string(class), "_", " ")
	}
}

func exactTrend(cur, prev store.Metrics) string {
	if prev.Accepted == 0 {
		return "—"
	}
	return movement(cur.ExactRate()*100, prev.ExactRate()*100, " pts", 0)
}

func errorsTrend(cur, prev store.Metrics) string {
	if prev.Accepted == 0 {
		return "—"
	}
	return movement(cur.ErrorsPer100(), prev.ErrorsPer100(), "", 1)
}

func drillTrend(cur, prev store.Metrics) string {
	if prev.DrillCount == 0 || cur.DrillCount == 0 {
		return "—"
	}
	return movement(float64(cur.DrillMedianMS)/1000, float64(prev.DrillMedianMS)/1000, "s", 1)
}

func movement(cur, prev float64, unit string, decimals int) string {
	delta := cur - prev
	if delta == 0 {
		return "→"
	}
	arrow := "↑"
	if delta < 0 {
		arrow = "↓"
	}
	return fmt.Sprintf("%s %.*f%s", arrow, decimals, math.Abs(delta), unit)
}

func duration(ms, count int) string {
	if count == 0 {
		return "—"
	}
	return fmt.Sprintf("%.1fs", float64(ms)/1000)
}

func classRows(cur, prev store.Metrics) []ClassRow {
	classes := make(map[san.ErrorClass]bool)
	for class := range cur.Classes {
		classes[class] = true
	}
	for class := range prev.Classes {
		classes[class] = true
	}
	rows := make([]ClassRow, 0, len(classes))
	for class := range classes {
		row := ClassRow{Label: ClassLabel(class), Count: cur.Classes[class], class: class}
		if class == san.ChessError {
			row.Trend = "—"
			row.Note = "(not a notation problem)"
		} else {
			row.Trend = classArrow(cur.Classes[class], prev.Classes[class])
		}
		rows = append(rows, row)
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].class == san.ChessError {
			return false
		}
		if rows[j].class == san.ChessError {
			return true
		}
		if rows[i].Count != rows[j].Count {
			return rows[i].Count > rows[j].Count
		}
		return rows[i].class < rows[j].class
	})
	return rows
}

func classArrow(current, previous int) string {
	switch {
	case current > previous:
		return "↑"
	case current < previous:
		return "↓"
	default:
		return "→"
	}
}
