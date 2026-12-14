package sprint

import (
	"math/rand"
	"strings"
	"testing"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/san"
)

func testBank(t *testing.T) *Bank {
	t.Helper()
	bank, err := NewBank(rand.New(rand.NewSource(7)), 12)
	if err != nil {
		t.Fatalf("NewBank: %v", err)
	}
	return bank
}

func TestBankCoversEveryStage(t *testing.T) {
	bank := testBank(t)
	for stage := Quiet; stage <= Mixed; stage++ {
		if len(bank.byStage[stage]) == 0 {
			t.Fatalf("stage %d is empty", stage)
		}
	}
}

func TestProblemsGradeTheirOwnSAN(t *testing.T) {
	bank := testBank(t)
	for stage := Quiet; stage <= Disambiguation; stage++ {
		for i := 0; i < 40; i++ {
			problem, err := bank.Next(stage)
			if err != nil {
				t.Fatal(err)
			}
			pos, err := problem.Position()
			if err != nil {
				t.Fatalf("stage %d position: %v", stage, err)
			}
			move, err := problem.Move()
			if err != nil {
				t.Fatalf("stage %d move: %v", stage, err)
			}
			if got := (chess.UCINotation{}).Encode(pos, move); got != problem.UCI {
				t.Fatalf("stage %d move = %s, want %s", stage, got, problem.UCI)
			}
			result, exact := problem.Grade(problem.SAN)
			if !exact || result.Outcome != san.Exact {
				t.Fatalf("stage %d: SAN %q did not grade exact: %+v", stage, problem.SAN, result)
			}
			if _, exact := problem.Grade("zzz"); exact {
				t.Fatalf("stage %d: nonsense answer graded exact", stage)
			}
		}
	}
}

func TestStageShapes(t *testing.T) {
	bank := testBank(t)
	seenCastle, seenPromotion := false, false
	for i := 0; i < 120; i++ {
		quiet, _ := bank.Next(Quiet)
		if strings.ContainsAny(quiet.SAN, "x=+#") || strings.HasPrefix(quiet.SAN, "O-O") {
			t.Fatalf("quiet problem is not quiet: %q", quiet.SAN)
		}
		capture, _ := bank.Next(Captures)
		if !strings.Contains(capture.SAN, "x") {
			t.Fatalf("capture problem is not a capture: %q", capture.SAN)
		}
		disambig, _ := bank.Next(Disambiguation)
		if !HasDisambiguation(disambig.SAN) {
			t.Fatalf("disambiguation problem has no disambiguator: %q", disambig.SAN)
		}
		special, _ := bank.Next(Special)
		if strings.HasPrefix(special.SAN, "O-O") {
			seenCastle = true
		}
		if strings.Contains(special.SAN, "=") {
			seenPromotion = true
		}
	}
	if !seenCastle {
		t.Error("no castling problem generated")
	}
	if !seenPromotion {
		t.Error("no promotion problem generated")
	}
}

func TestScoring(t *testing.T) {
	if got := Points(0); got != 100 {
		t.Errorf("Points(0) = %d, want 100", got)
	}
	if got := Points(4); got != 140 {
		t.Errorf("Points(4) = %d, want 140", got)
	}
	if got := Points(10); got != 200 {
		t.Errorf("Points(10) = %d, want 200", got)
	}
	if got := Points(25); got != 200 {
		t.Errorf("Points(25) = %d, want 200", got)
	}
	if got := MissPenalty(30); got != 0 {
		t.Errorf("MissPenalty(30) = %d, want 0", got)
	}
	if got := MissPenalty(200); got != 150 {
		t.Errorf("MissPenalty(200) = %d, want 150", got)
	}
}

func TestHasDisambiguation(t *testing.T) {
	cases := map[string]bool{
		"Nf3":   false,
		"Nbd2":  true,
		"Nxe5":  false,
		"Nbxd2": true,
		"R1e2":  true,
		"Rae1":  true,
		"Qd4d7": true,
		"O-O":   false,
		"exd5":  false,
		"Nbd2+": true,
		"Nf3#":  false,
	}
	for token, want := range cases {
		if got := HasDisambiguation(token); got != want {
			t.Errorf("HasDisambiguation(%q) = %v, want %v", token, got, want)
		}
	}
}
