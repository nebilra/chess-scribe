package main

import (
	"flag"
	"fmt"
	"io"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/patrix/chess-scribe/internal/san"
	"github.com/patrix/chess-scribe/internal/store"
)

func runProgress(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("scribe progress", flag.ContinueOnError)
	flags.SetOutput(stderr)
	dbFlag := flags.String("db", "", "SQLite database path")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if flags.NArg() != 0 {
		fmt.Fprintln(stderr, "usage: scribe progress [--db PATH]")
		return 2
	}

	dbPath := *dbFlag
	if dbPath == "" {
		var err error
		dbPath, err = store.DefaultPath()
		if err != nil {
			fmt.Fprintf(stderr, "database: %v\n", err)
			return 1
		}
	}
	st, err := store.Open(dbPath)
	if err != nil {
		fmt.Fprintf(stderr, "database: %v\n", err)
		return 1
	}
	defer func() { _ = st.Close() }()

	progress, err := st.Progress(time.Now())
	if err != nil {
		fmt.Fprintf(stderr, "progress: %v\n", err)
		return 1
	}
	printProgress(stdout, progress)
	return 0
}

func printProgress(w io.Writer, progress store.Progress) {
	cur := progress.Current
	prev := progress.Previous

	fmt.Fprintln(w, "Notation — last 30 days")
	fmt.Fprintln(w)
	fmt.Fprintf(w, "  exact rate        %5.0f%%   %-16s n = %d moves\n",
		cur.ExactRate()*100, exactTrend(cur, prev), cur.Accepted)
	fmt.Fprintf(w, "  errors / 100      %5.1f    %-16s\n",
		cur.ErrorsPer100(), errorsTrend(cur, prev))
	fmt.Fprintf(w, "  drill median      %6s    %-16s n = %d drills\n",
		duration(cur.DrillMedianMS, cur.DrillCount), drillTrend(cur, prev), cur.DrillCount)
	fmt.Fprintf(w, "  games completed   %d\n", cur.GamesCompleted)

	rows := classRows(cur, prev)
	if len(rows) == 0 {
		return
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, "  class                    errors   trend")
	for _, row := range rows {
		label := classLabel(row.class)
		arrow := "—"
		if row.class != san.ChessError {
			arrow = classArrow(row.current, row.previous)
		}
		fmt.Fprintf(w, "  %-24s %6d   %s", label, row.current, arrow)
		if row.class == san.ChessError {
			fmt.Fprint(w, "    (not a notation problem)")
		}
		fmt.Fprintln(w)
	}
}

func classLabel(class san.ErrorClass) string {
	switch class {
	case san.ChessError:
		return "chess errors"
	case san.DisambiguationMissing:
		return "disambiguation"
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

type classRow struct {
	class             san.ErrorClass
	current, previous int
}

func classRows(cur, prev store.Metrics) []classRow {
	classes := make(map[san.ErrorClass]bool)
	for class := range cur.Classes {
		classes[class] = true
	}
	for class := range prev.Classes {
		classes[class] = true
	}
	rows := make([]classRow, 0, len(classes))
	for class := range classes {
		rows = append(rows, classRow{class: class, current: cur.Classes[class], previous: prev.Classes[class]})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].class == san.ChessError {
			return false
		}
		if rows[j].class == san.ChessError {
			return true
		}
		if rows[i].current != rows[j].current {
			return rows[i].current > rows[j].current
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
