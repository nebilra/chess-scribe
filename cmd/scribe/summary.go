package main

import (
	"fmt"
	"io"

	"github.com/patrix/chess-scribe/internal/store"
)

func printSummary(w io.Writer, summary store.Summary, result string) {
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Session summary")
	fmt.Fprintf(w, "  result           %s\n", result)
	fmt.Fprintf(w, "  accepted moves   %d\n", summary.Accepted)
	fmt.Fprintf(w, "  exact rate       %.1f%%\n", summary.ExactRate()*100)
	fmt.Fprintf(w, "  errors / 100     %.1f\n", summary.ErrorsPer100())
	if len(summary.Classes) == 0 {
		return
	}
	fmt.Fprintf(w, "  worst class      %s (%d)\n", summary.Classes[0].Class, summary.Classes[0].Count)
	fmt.Fprintln(w)
	fmt.Fprintln(w, "  class                    errors")
	for _, class := range summary.Classes {
		fmt.Fprintf(w, "  %-24s %d\n", class.Class, class.Count)
	}
}
