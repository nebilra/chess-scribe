package drill

import (
	"math"
	"sort"

	"github.com/patrix/chess-scribe/internal/san"
)

// Attempt is one graded drill answer, in the shape stored in the submission log.
type Attempt struct {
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

// ClassCount is one ranked error class on a drill summary.
type ClassCount struct {
	Class san.ErrorClass
	Count int
}

// Summary is the computed end-of-set report.
type Summary struct {
	Total     int
	Exact     int
	Inexact   int
	Corrected int
	Rejected  int
	ExactRate float64
	MedianMS  int
	Classes   []ClassCount
}

// Summarize computes the drill-set summary from graded attempts.
func Summarize(attempts []Attempt) Summary {
	summary := Summary{Total: len(attempts), Classes: make([]ClassCount, 0)}
	if len(attempts) == 0 {
		return summary
	}
	counts := make(map[san.Outcome]int)
	classes := make(map[san.ErrorClass]int)
	times := make([]int, 0, len(attempts))
	for _, attempt := range attempts {
		counts[attempt.Outcome]++
		times = append(times, attempt.MS)
		if attempt.Class != "" {
			classes[attempt.Class]++
		}
	}
	sort.Ints(times)
	median := times[len(times)/2]
	if len(times)%2 == 0 {
		median = (times[len(times)/2-1] + times[len(times)/2]) / 2
	}
	summary.Exact = counts[san.Exact]
	summary.Inexact = counts[san.Inexact]
	summary.Corrected = counts[san.Corrected]
	summary.Rejected = counts[san.Rejected]
	summary.MedianMS = median
	summary.ExactRate = math.Round(float64(summary.Exact) / float64(len(attempts)) * 100)
	sorted := make([]ClassCount, 0, len(classes))
	for class, count := range classes {
		sorted = append(sorted, ClassCount{Class: class, Count: count})
	}
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].Count != sorted[j].Count {
			return sorted[i].Count > sorted[j].Count
		}
		return sorted[i].Class < sorted[j].Class
	})
	summary.Classes = sorted
	return summary
}
