package store

import (
	"testing"
	"time"

	"github.com/patrix/chess-scribe/internal/san"
)

func TestRecentErrors(t *testing.T) {
	st, err := Open(t.TempDir() + "/scribe.db")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = st.Close() }()
	sessionID := testSession(t, st)

	if err := st.Record(sessionID, Submission{
		Ply:        1,
		FENBefore:  "fen-1",
		Typed:      "e5",
		Outcome:    san.Rejected,
		ErrorClass: san.ChessError,
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.Record(sessionID, Submission{
		Ply:          1,
		FENBefore:    "fen-1",
		Typed:        "e4",
		ResolvedUCI:  "e2e4",
		CanonicalSAN: "e4",
		Outcome:      san.Exact,
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.Record(sessionID, Submission{
		Ply:        2,
		FENBefore:  "fen-2",
		Typed:      "Qh5",
		Outcome:    san.Rejected,
		ErrorClass: san.ChessError,
	}); err != nil {
		t.Fatal(err)
	}

	replays, err := st.RecentErrors(10)
	if err != nil {
		t.Fatalf("RecentErrors: %v", err)
	}
	if len(replays) != 1 {
		t.Fatalf("RecentErrors = %+v, want one replayable error", replays)
	}
	got := replays[0]
	if got.FEN != "fen-1" || got.UCI != "e2e4" || got.SAN != "e4" || got.Class != san.ChessError {
		t.Fatalf("replay = %+v", got)
	}
}

func TestProgress(t *testing.T) {
	st, err := Open(t.TempDir() + "/scribe.db")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = st.Close() }()

	currentPlay := testSession(t, st)
	record(t, st, currentPlay, san.Exact, "", "e2e4", "e4")
	record(t, st, currentPlay, san.Inexact, san.LongAlgebraic, "g1f3", "Nf3")
	record(t, st, currentPlay, san.Rejected, san.ChessError, "", "")
	if err := st.EndSession(currentPlay, "win"); err != nil {
		t.Fatal(err)
	}

	drillID, err := st.StartSession(Session{
		Mode:      "drill",
		StartFEN:  "fen",
		DrillType: "transcribe",
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, ms := range []int{1000, 3000, 2000} {
		if err := st.Record(drillID, Submission{
			Ply:       1,
			FENBefore: "fen",
			Typed:     "e4",
			Outcome:   san.Exact,
			MSTotal:   ms,
		}); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.EndSession(drillID, ""); err != nil {
		t.Fatal(err)
	}

	previousID := testSession(t, st)
	record(t, st, previousID, san.Exact, "", "d2d4", "d4")
	record(t, st, previousID, san.Rejected, san.ChessError, "", "")
	if err := st.EndSession(previousID, "loss"); err != nil {
		t.Fatal(err)
	}

	now := time.Now().UTC().Add(time.Second)
	previousTime := now.AddDate(0, 0, -45).Format(time.RFC3339Nano)
	if _, err := st.db.Exec(`UPDATE session SET started_at = ?, ended_at = ? WHERE id = ?`, previousTime, previousTime, previousID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec(`UPDATE submission SET created_at = ? WHERE session_id = ?`, previousTime, previousID); err != nil {
		t.Fatal(err)
	}

	progress, err := st.Progress(now)
	if err != nil {
		t.Fatalf("Progress: %v", err)
	}

	cur := progress.Current
	if cur.Accepted != 2 || cur.Exact != 1 || cur.Errors != 2 {
		t.Errorf("current play metrics = %+v", cur)
	}
	if cur.DrillCount != 3 || cur.DrillMedianMS != 2000 {
		t.Errorf("current drill metrics = count %d median %d", cur.DrillCount, cur.DrillMedianMS)
	}
	if cur.GamesCompleted != 1 {
		t.Errorf("current games = %d, want 1", cur.GamesCompleted)
	}
	if cur.Classes[san.ChessError] != 1 || cur.Classes[san.LongAlgebraic] != 1 {
		t.Errorf("current classes = %+v", cur.Classes)
	}

	prev := progress.Previous
	if prev.Accepted != 1 || prev.Exact != 1 || prev.Errors != 1 {
		t.Errorf("previous play metrics = %+v", prev)
	}
	if prev.GamesCompleted != 1 {
		t.Errorf("previous games = %d, want 1", prev.GamesCompleted)
	}
	if prev.Classes[san.ChessError] != 1 {
		t.Errorf("previous classes = %+v", prev.Classes)
	}
	if prev.DrillCount != 0 {
		t.Errorf("previous drills = %d, want 0", prev.DrillCount)
	}
}

func TestMedian(t *testing.T) {
	tests := []struct {
		values []int
		want   int
	}{
		{nil, 0},
		{[]int{5}, 5},
		{[]int{3, 1, 2}, 2},
		{[]int{4, 1, 3, 2}, 2},
		{[]int{3000, 1000, 2000}, 2000},
	}
	for _, tc := range tests {
		if got := median(tc.values); got != tc.want {
			t.Errorf("median(%v) = %d, want %d", tc.values, got, tc.want)
		}
	}
}

func TestRecentErrorsIncludesInexact(t *testing.T) {
	st, err := Open(t.TempDir() + "/scribe.db")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = st.Close() }()
	sessionID := testSession(t, st)

	if err := st.Record(sessionID, Submission{
		Ply:          1,
		FENBefore:    "fen-1",
		Typed:        "Nd2",
		ResolvedUCI:  "b1d2",
		CanonicalSAN: "Nbd2",
		Outcome:      san.Inexact,
		ErrorClass:   san.DisambiguationMissing,
	}); err != nil {
		t.Fatal(err)
	}
	replays, err := st.RecentErrors(10)
	if err != nil {
		t.Fatalf("RecentErrors: %v", err)
	}
	if len(replays) != 1 {
		t.Fatalf("RecentErrors = %+v, want one inexact replay", replays)
	}
	if replays[0].SAN != "Nbd2" || replays[0].Class != san.DisambiguationMissing {
		t.Fatalf("replay = %+v", replays[0])
	}
}

func TestSessionReplayable(t *testing.T) {
	st, err := Open(t.TempDir() + "/scribe.db")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = st.Close() }()

	empty := testSession(t, st)
	if replayable, err := st.SessionReplayable(empty); err != nil || replayable {
		t.Fatalf("empty session replayable = %v, %v", replayable, err)
	}

	rejected := testSession(t, st)
	if err := st.Record(rejected, Submission{
		Ply:        1,
		FENBefore:  "fen",
		Typed:      "Ke2",
		Outcome:    san.Rejected,
		ErrorClass: san.ChessError,
	}); err != nil {
		t.Fatal(err)
	}
	if replayable, err := st.SessionReplayable(rejected); err != nil || replayable {
		t.Fatalf("rejected-only session replayable = %v, %v", replayable, err)
	}

	inexact := testSession(t, st)
	if err := st.Record(inexact, Submission{
		Ply:          1,
		FENBefore:    "fen",
		Typed:        "Nd2",
		ResolvedUCI:  "b1d2",
		CanonicalSAN: "Nbd2",
		Outcome:      san.Inexact,
		ErrorClass:   san.DisambiguationMissing,
	}); err != nil {
		t.Fatal(err)
	}
	if replayable, err := st.SessionReplayable(inexact); err != nil || !replayable {
		t.Fatalf("inexact session replayable = %v, %v", replayable, err)
	}
}

func TestSessionReplayableAfterRetry(t *testing.T) {
	st, err := Open(t.TempDir() + "/scribe.db")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = st.Close() }()
	sessionID := testSession(t, st)

	if err := st.Record(sessionID, Submission{
		Ply:        1,
		FENBefore:  "fen",
		Typed:      "Ke2",
		Outcome:    san.Rejected,
		ErrorClass: san.ChessError,
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.Record(sessionID, Submission{
		Ply:          1,
		FENBefore:    "fen",
		Typed:        "e4",
		ResolvedUCI:  "e2e4",
		CanonicalSAN: "e4",
		Outcome:      san.Exact,
	}); err != nil {
		t.Fatal(err)
	}
	if replayable, err := st.SessionReplayable(sessionID); err != nil || !replayable {
		t.Fatalf("retried session replayable = %v, %v", replayable, err)
	}
}

func TestProgressModesAndCleanSheets(t *testing.T) {
	st, err := Open(t.TempDir() + "/scribe.db")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = st.Close() }()

	free := testSession(t, st)
	record(t, st, free, san.Exact, "", "e2e4", "e4")
	if err := st.EndGame(free, "win", 0); err != nil {
		t.Fatal(err)
	}

	cleanSheet, err := st.StartSession(Session{
		Mode:     "play",
		Variant:  "score-sheet",
		StartFEN: "fen",
		Level:    5,
	})
	if err != nil {
		t.Fatal(err)
	}
	record(t, st, cleanSheet, san.Exact, "", "d2d4", "d4")
	if err := st.EndGame(cleanSheet, "win", 0); err != nil {
		t.Fatal(err)
	}

	failedSheet, err := st.StartSession(Session{
		Mode:     "play",
		Variant:  "score-sheet",
		StartFEN: "fen",
		Level:    5,
	})
	if err != nil {
		t.Fatal(err)
	}
	record(t, st, failedSheet, san.Rejected, san.ChessError, "", "")
	if err := st.EndGame(failedSheet, "loss", 3); err != nil {
		t.Fatal(err)
	}

	progress, err := st.Progress(time.Now().UTC().Add(time.Second))
	if err != nil {
		t.Fatalf("Progress: %v", err)
	}
	if progress.Current.CleanSheets != 1 {
		t.Errorf("clean sheets = %d, want 1", progress.Current.CleanSheets)
	}
	if progress.CurrentModes.FreePlay.Games != 1 || progress.CurrentModes.FreePlay.Exact != 1 {
		t.Errorf("free play modes = %+v", progress.CurrentModes.FreePlay)
	}
	sheet := progress.CurrentModes.ScoreSheet
	if sheet.Games != 2 || sheet.CleanSheets != 1 {
		t.Errorf("score sheet modes = %+v", sheet)
	}
	if sheet.Accepted != 1 || sheet.Exact != 1 || sheet.Errors != 1 {
		t.Errorf("score sheet submissions = %+v", sheet)
	}
}
