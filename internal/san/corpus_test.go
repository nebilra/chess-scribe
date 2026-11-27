package san

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

type corpusCase struct {
	Name       string     `json:"name"`
	FEN        string     `json:"fen"`
	Input      string     `json:"input"`
	Outcome    Outcome    `json:"outcome"`
	Class      ErrorClass `json:"class"`
	Canonical  string     `json:"canonical"`
	Suggestion string     `json:"suggestion"`
}

func TestGoldenCorpus(t *testing.T) {
	data, err := os.ReadFile("testdata/corpus.json")
	if err != nil {
		t.Fatalf("read corpus: %v", err)
	}
	var file struct {
		Cases []corpusCase `json:"cases"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatalf("parse corpus: %v", err)
	}
	if len(file.Cases) < 40 {
		t.Fatalf("corpus has %d cases, want at least 40", len(file.Cases))
	}

	known := []ErrorClass{
		DisambiguationMissing,
		DisambiguationWrong,
		PieceLetter,
		CaptureMarker,
		CheckSuffix,
		MateSuffix,
		CastlingZeros,
		CastlingOrder,
		PromotionSyntax,
		PawnCaptureShorthand,
		RankFileConfusion,
		LongAlgebraic,
		FuzzyTypo,
		ChessError,
		Unknown,
	}
	isKnown := make(map[ErrorClass]bool, len(known))
	for _, class := range known {
		isKnown[class] = true
	}
	seen := make(map[ErrorClass]int, len(known))

	for _, tc := range file.Cases {
		if tc.Class != "" {
			seen[tc.Class]++
		}
		t.Run(tc.Name, func(t *testing.T) {
			pos := mustPosition(t, tc.FEN)
			got := Resolve(pos, tc.Input)

			if got.Outcome != tc.Outcome {
				t.Fatalf("outcome = %q, want %q (result %+v)", got.Outcome, tc.Outcome, got)
			}
			if got.Class != tc.Class {
				t.Fatalf("class = %q, want %q (result %+v)", got.Class, tc.Class, got)
			}
			if got.CanonicalSAN != tc.Canonical {
				t.Fatalf("canonical = %q, want %q", got.CanonicalSAN, tc.Canonical)
			}
			if got.Suggestion != tc.Suggestion {
				t.Fatalf("suggestion = %q, want %q", got.Suggestion, tc.Suggestion)
			}
			if got.Explanation == "" {
				t.Fatal("explanation is empty")
			}
			if strings.ContainsAny(got.Explanation, "\r\n") {
				t.Fatalf("explanation is not one line: %q", got.Explanation)
			}

			if got.Outcome == Exact {
				if got.Class != "" {
					t.Fatalf("exact result has class %q", got.Class)
				}
				if got.Suggestion != "" {
					t.Fatalf("exact result has suggestion %q", got.Suggestion)
				}
			} else if got.Class == "" {
				t.Fatalf("%s result has an empty class", got.Outcome)
			} else if !isKnown[got.Class] {
				t.Fatalf("unknown class %q", got.Class)
			}

			if got.Outcome == Rejected {
				if got.Move != nil {
					t.Fatal("rejected result has a move")
				}
				if got.CanonicalSAN != "" {
					t.Fatalf("rejected result has canonical SAN %q", got.CanonicalSAN)
				}
			} else {
				if got.Move == nil {
					t.Fatalf("%s result has no move", got.Outcome)
				}
				if got.CanonicalSAN == "" {
					t.Fatalf("%s result has no canonical SAN", got.Outcome)
				}
			}
		})
	}

	for _, class := range known {
		if seen[class] == 0 {
			t.Errorf("corpus has no case for class %s", class)
		}
	}
}
