package store

import (
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/patrix/chess-scribe/internal/drill"
	"github.com/patrix/chess-scribe/internal/san"
)

func TestFinishDailyIsTransactionalAndDerivesStreakAndBest(t *testing.T) {
	st, err := Open(t.TempDir() + "/scribe.db")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = st.Close() }()

	at := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	first, err := st.FinishDaily(SprintRun{
		StartedAt: at, Duration: 60, Score: 300, Exact: 3, Misses: 1, BestStreak: 2, DailyDate: "2026-12-17",
	})
	if err != nil {
		t.Fatalf("FinishDaily first: %v", err)
	}
	if first.Streak != 1 || first.Best != 300 || !first.NewBest || first.Run.ID == 0 {
		t.Fatalf("first daily finish = %+v", first)
	}
	if _, err := st.FinishDaily(SprintRun{
		StartedAt: at, Duration: 60, Score: 500, Exact: 5, BestStreak: 5, DailyDate: "2026-12-17",
	}); !errors.Is(err, ErrDailyAlreadyScored) {
		t.Fatalf("duplicate FinishDaily error = %v, want ErrDailyAlreadyScored", err)
	}
	run, err := st.DailyRun("2026-12-17")
	if err != nil {
		t.Fatalf("DailyRun: %v", err)
	}
	if run == nil || run.Score != 300 {
		t.Fatalf("duplicate changed stored daily run: %+v", run)
	}
	second, err := st.FinishDaily(SprintRun{
		StartedAt: at.Add(24 * time.Hour), Duration: 60, Score: 250, Exact: 2, BestStreak: 2, DailyDate: "2026-12-18",
	})
	if err != nil {
		t.Fatalf("FinishDaily second: %v", err)
	}
	if second.Streak != 2 || second.Best != 300 || second.NewBest {
		t.Fatalf("second daily finish = %+v", second)
	}
	third, err := st.FinishDaily(SprintRun{
		StartedAt: at.Add(48 * time.Hour), Duration: 60, Score: 400, Exact: 4, BestStreak: 4, DailyDate: "2026-12-19",
	})
	if err != nil {
		t.Fatalf("FinishDaily third: %v", err)
	}
	if third.Streak != 3 || third.Best != 400 || !third.NewBest {
		t.Fatalf("third daily finish = %+v", third)
	}
	if _, err := st.FinishDaily(SprintRun{Duration: 60, Score: 1, DailyDate: "bad-date"}); err == nil {
		t.Fatal("invalid daily date was accepted")
	}
}

func TestFinishGameReturnsSummaryAndReplayability(t *testing.T) {
	st, err := Open(t.TempDir() + "/scribe.db")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = st.Close() }()

	sessionID, err := st.StartSession(Session{Mode: "play", PlayerColor: "white", Level: 4, StartFEN: "start"})
	if err != nil {
		t.Fatalf("StartSession: %v", err)
	}
	for i, sub := range []Submission{
		{Ply: 1, FENBefore: "f1", Typed: "e4", Outcome: san.Exact, ResolvedUCI: "e2e4", CanonicalSAN: "e4"},
		{Ply: 2, FENBefore: "f2", Typed: "Nf4", Outcome: san.Corrected, ErrorClass: san.FuzzyTypo, ResolvedUCI: "g1f3", CanonicalSAN: "Nf3"},
		{Ply: 3, FENBefore: "f2", Typed: "bxc3", Outcome: san.Inexact, ErrorClass: san.DisambiguationMissing, ResolvedUCI: "b2c3", CanonicalSAN: "bxc3"},
		{Ply: 4, FENBefore: "f4", Typed: "Ke2", Outcome: san.Rejected, ErrorClass: san.ChessError},
	} {
		sub.MSTotal = i + 1
		if err := st.Record(sessionID, sub); err != nil {
			t.Fatalf("Record: %v", err)
		}
	}
	finish, err := st.FinishGame(sessionID, "win", 2)
	if err != nil {
		t.Fatalf("FinishGame: %v", err)
	}
	if finish.Result != "win" || finish.Summary.Accepted != 3 || finish.Summary.Exact != 1 || finish.Summary.Errors != 3 || !finish.Replayable {
		t.Fatalf("finish = %+v", finish)
	}
	if len(finish.Summary.Classes) != 3 {
		t.Fatalf("classes = %+v", finish.Summary.Classes)
	}
	var result string
	var strikes int
	var endedAt sql.NullString
	if err := st.db.QueryRow(`SELECT result, strikes, ended_at FROM session WHERE id = ?`, sessionID).Scan(&result, &strikes, &endedAt); err != nil {
		t.Fatalf("read session: %v", err)
	}
	if result != "win" || strikes != 2 || !endedAt.Valid {
		t.Fatalf("session result=%q strikes=%d ended_at=%v", result, strikes, endedAt)
	}

	cleanID, err := st.StartSession(Session{Mode: "play", StartFEN: "start"})
	if err != nil {
		t.Fatalf("StartSession clean: %v", err)
	}
	if err := st.Record(cleanID, Submission{Ply: 1, FENBefore: "f", Typed: "e4", Outcome: san.Exact, ResolvedUCI: "e2e4"}); err != nil {
		t.Fatalf("Record clean: %v", err)
	}
	clean, err := st.FinishGame(cleanID, "draw", 0)
	if err != nil {
		t.Fatalf("FinishGame clean: %v", err)
	}
	if clean.Replayable || clean.Summary.Accepted != 1 || clean.Summary.Errors != 0 {
		t.Fatalf("clean finish = %+v", clean)
	}
}

func TestFinishDrillSummarizesRecordedSubmissions(t *testing.T) {
	st, err := Open(t.TempDir() + "/scribe.db")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = st.Close() }()

	sessionID, err := st.StartSession(Session{Mode: "drill", DrillType: "transcribe", StartFEN: "start"})
	if err != nil {
		t.Fatalf("StartSession: %v", err)
	}
	attempts := []Submission{
		{Ply: 1, FENBefore: "f", Typed: "e4", Outcome: san.Exact, ResolvedUCI: "e2e4", CanonicalSAN: "e4", MSTotal: 1000},
		{Ply: 2, FENBefore: "f", Typed: "Nf4", Outcome: san.Corrected, ErrorClass: san.FuzzyTypo, ResolvedUCI: "g1f3", CanonicalSAN: "Nf3", MSTotal: 2000},
		{Ply: 3, FENBefore: "f", Typed: "bxc3", Outcome: san.Inexact, ErrorClass: san.DisambiguationMissing, ResolvedUCI: "b2c3", CanonicalSAN: "bxc3", MSTotal: 3000},
		{Ply: 4, FENBefore: "f", Typed: "Ke2", Outcome: san.Rejected, ErrorClass: san.ChessError, MSTotal: 4000},
		{Ply: 5, FENBefore: "f", Typed: "Nf4", Outcome: san.Corrected, ErrorClass: san.FuzzyTypo, ResolvedUCI: "g1f3", CanonicalSAN: "Nf3", MSTotal: 5000},
	}
	for _, sub := range attempts {
		if err := st.Record(sessionID, sub); err != nil {
			t.Fatalf("Record: %v", err)
		}
	}
	summary, err := st.FinishDrill(sessionID)
	if err != nil {
		t.Fatalf("FinishDrill: %v", err)
	}
	if summary.Total != 5 || summary.Exact != 1 || summary.Inexact != 1 || summary.Corrected != 2 || summary.Rejected != 1 {
		t.Fatalf("summary counts = %+v", summary)
	}
	if summary.MedianMS != 3000 || summary.ExactRate != 20 {
		t.Fatalf("summary median/rate = %d / %v", summary.MedianMS, summary.ExactRate)
	}
	if len(summary.Classes) != 3 || summary.Classes[0] != (drill.ClassCount{Class: san.FuzzyTypo, Count: 2}) {
		t.Fatalf("summary classes = %+v", summary.Classes)
	}
	var endedAt sql.NullString
	if err := st.db.QueryRow(`SELECT ended_at FROM session WHERE id = ?`, sessionID).Scan(&endedAt); err != nil {
		t.Fatalf("read session: %v", err)
	}
	if !endedAt.Valid {
		t.Fatal("FinishDrill did not close the session")
	}

	emptyID, err := st.StartSession(Session{Mode: "drill", DrillType: "coordinate", StartFEN: "start"})
	if err != nil {
		t.Fatalf("StartSession empty: %v", err)
	}
	empty, err := st.FinishDrill(emptyID)
	if err != nil {
		t.Fatalf("FinishDrill empty: %v", err)
	}
	if empty.Total != 0 || empty.Classes == nil || len(empty.Classes) != 0 {
		t.Fatalf("empty drill summary = %+v", empty)
	}
}
