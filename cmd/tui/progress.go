package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/patrix/chess-scribe/internal/progress"
	"github.com/patrix/chess-scribe/internal/store"
	"github.com/patrix/chess-scribe/internal/ui/tui"
)

func runProgress(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("scribe progress", flag.ContinueOnError)
	flags.SetOutput(stderr)
	dbFlag := flags.String("db", "", "SQLite database path")
	lineFlag := flags.Bool("line", false, "force the text report")
	themeFlag := flags.String("theme", "", "TUI colour theme")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if flags.NArg() != 0 {
		fmt.Fprintln(stderr, "usage: scribe progress [--db PATH] [--line] [--theme NAME]")
		return 2
	}
	themeID, ok := parseTheme(*themeFlag)
	if !ok {
		fmt.Fprintf(stderr, "invalid theme %q: choose %s\n", *themeFlag, themeCatalog())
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
	if err := applyTheme(st, themeID); err != nil {
		fmt.Fprintf(stderr, "theme: %v\n", err)
		return 1
	}

	stats, err := st.Progress(time.Now())
	if err != nil {
		fmt.Fprintf(stderr, "progress: %v\n", err)
		return 1
	}

	report := progress.Build(stats)
	if !*lineFlag && tui.Available(stdin, stdout) {
		in, _ := stdin.(*os.File)
		if err := tui.Progress(report, in, stdout); err != nil {
			fmt.Fprintf(stderr, "tui: %v\n", err)
			return 1
		}
		return 0
	}

	printProgress(stdout, stats)
	return 0
}

func printProgress(w io.Writer, p store.Progress) {
	report := progress.Build(p)

	fmt.Fprintln(w, "Notation — last 30 days")
	fmt.Fprintln(w)
	fmt.Fprintf(w, "  exact rate        %6s   %-16s %s\n",
		report.Exact.Value, report.Exact.Trend, report.Exact.Sample)
	fmt.Fprintf(w, "  errors / 100      %5s    %-16s\n",
		report.Errors.Value, report.Errors.Trend)
	fmt.Fprintf(w, "  drill median      %6s    %-16s %s\n",
		report.Drill.Value, report.Drill.Trend, report.Drill.Sample)
	fmt.Fprintf(w, "  games completed   %d\n", report.GamesCompleted)

	if len(report.Classes) == 0 {
		return
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, "  class                    errors   trend")
	for _, row := range report.Classes {
		fmt.Fprintf(w, "  %-24s %6d   %s", row.Label, row.Count, row.Trend)
		if row.Note != "" {
			fmt.Fprint(w, "    "+row.Note)
		}
		fmt.Fprintln(w)
	}
}
