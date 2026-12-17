package session_test

import (
	"math/rand"
	"strings"
	"testing"
	"time"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/drill"
	"github.com/patrix/chess-scribe/internal/game"
	"github.com/patrix/chess-scribe/internal/san"
	"github.com/patrix/chess-scribe/internal/session"
	"github.com/patrix/chess-scribe/internal/sprint"
	"github.com/patrix/chess-scribe/internal/store"
)

func testGame(t *testing.T, fen string) *game.Game {
	t.Helper()
	g, err := game.New(fen)
	if err != nil {
		t.Fatalf("game.New(%q): %v", fen, err)
	}
	return g
}

func TestPlaySuffixGraceAndSettle(t *testing.T) {
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	var subs []store.Submission
	play := session.NewPlay(session.PlayConfig{
		Mode:             session.ModeFreePlay,
		Level:            4,
		PlayerColor:      chess.White,
		Game:             testGame(t, "7k/8/8/8/8/8/8/QK6 w - - 0 1"),
		EngineConfigured: true,
		Record: func(sub store.Submission) error {
			subs = append(subs, sub)
			return nil
		},
		Now: func() time.Time { return now },
	})

	play.SetBuffer("Qa8")
	state := play.State()
	if !state.Settle.Active {
		t.Fatal("complete move should schedule a settle")
	}
	gen := state.Settle.Gen
	now = now.Add(60 * time.Millisecond)
	if !play.Settle(gen) {
		t.Fatal("settle did not fire")
	}
	state = play.State()
	if !state.Settle.Active || state.Buffer != "Qa8" {
		t.Fatalf("suffix grace did not hold the submission: %+v", state)
	}
	graceGen := state.Settle.Gen
	now = now.Add(session.SuffixGraceDelay + time.Millisecond)
	if !play.Settle(graceGen) {
		t.Fatal("grace settle did not fire")
	}
	state = play.State()
	if state.Buffer != "" || !strings.HasPrefix(state.Message, "✓ Qa8+") {
		t.Fatalf("after grace state = %+v", state)
	}
	if len(subs) != 1 || subs[0].Outcome != san.Inexact || subs[0].CanonicalSAN != "Qa8+" {
		t.Fatalf("submissions = %+v", subs)
	}
}

func TestPlayAmbiguityAndDecline(t *testing.T) {
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	var subs []store.Submission
	play := session.NewPlay(session.PlayConfig{
		Mode:             session.ModeFreePlay,
		Level:            4,
		PlayerColor:      chess.White,
		Game:             testGame(t, "k7/8/8/8/8/2p5/1P6/4B2K w - - 0 1"),
		EngineConfigured: true,
		Record: func(sub store.Submission) error {
			subs = append(subs, sub)
			return nil
		},
		Now: func() time.Time { return now },
	})
	play.SetBuffer("bxc3")
	play.Submit()
	state := play.State()
	if state.PendingKind != "ambiguous" || !strings.Contains(state.Message, "y = bxc3") || !strings.Contains(state.Message, "n = Bxc3") {
		t.Fatalf("ambiguous prompt state = %+v", state)
	}
	play.PendingAnswer(true)
	state = play.State()
	if state.PendingKind != "" || state.Stats.Accepted != 1 || state.Stats.Errors != 1 {
		t.Fatalf("after choice state = %+v", state)
	}
	if len(subs) != 1 || subs[0].Outcome != san.Inexact || subs[0].ErrorClass != san.DisambiguationMissing || subs[0].CanonicalSAN != "bxc3" {
		t.Fatalf("submission = %+v", subs)
	}

	var declined []store.Submission
	play2 := session.NewPlay(session.PlayConfig{
		Mode:             session.ModeFreePlay,
		Level:            4,
		PlayerColor:      chess.White,
		Game:             game.NewStandard(),
		EngineConfigured: true,
		Record: func(sub store.Submission) error {
			declined = append(declined, sub)
			return nil
		},
		Now: func() time.Time { return now },
	})
	play2.SetBuffer("Nf4")
	play2.Submit()
	state = play2.State()
	if state.PendingKind != "corrected" || !strings.Contains(state.Message, "Did you mean Nf3?") {
		t.Fatalf("correction prompt state = %+v", state)
	}
	play2.PendingAnswer(false)
	state = play2.State()
	if state.PendingKind != "" || state.Message != "Not played." || state.Stats.Errors != 1 {
		t.Fatalf("after decline state = %+v", state)
	}
	if len(declined) != 1 || declined[0].Outcome != san.Rejected || declined[0].ErrorClass != san.FuzzyTypo {
		t.Fatalf("declined submission = %+v", declined)
	}
}

func TestPlayScoreSheetStrikesAndResultHelpers(t *testing.T) {
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	play := session.NewPlay(session.PlayConfig{
		Mode:             session.ModeScoreSheet,
		Level:            4,
		PlayerColor:      chess.White,
		Game:             game.NewStandard(),
		EngineConfigured: true,
		Now:              func() time.Time { return now },
	})
	for i := 0; i < session.MaxStrikes; i++ {
		play.SetBuffer("Ke2")
		play.Submit()
	}
	state := play.State()
	if !state.Finished || state.FinishReason != "strikes" || state.FinishResult != "loss" || state.Strikes != session.MaxStrikes {
		t.Fatalf("score-sheet state = %+v", state)
	}
	if state.Stats.Accepted != 0 || state.Stats.Errors != session.MaxStrikes || len(state.Mistakes) != session.MaxStrikes {
		t.Fatalf("score-sheet stats = %+v", state)
	}
	grouped := session.GroupMistakes(state.Mistakes)
	if len(grouped) != 1 || grouped[0].Count != session.MaxStrikes {
		t.Fatalf("grouped mistakes = %+v", grouped)
	}
	title, subtitle := session.GameOverText(state.FinishReason, state.FinishResult, state.Mode, state.Level, state.PlayerColor)
	if title != "SCORE SHEET FAILED" || !strings.Contains(subtitle, "Score Sheet") {
		t.Fatalf("game over text = %q / %q", title, subtitle)
	}
	next, coach := session.LevelCoach(session.ModeScoreSheet, "win", 6, 0, 0, 0, 4)
	if next != 5 || !strings.Contains(coach, "Clean sheet.") || !strings.Contains(coach, "Ready for level 5.") {
		t.Fatalf("level coach = %d %q", next, coach)
	}
}

func TestPlayEngineHintAndPause(t *testing.T) {
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	play := session.NewPlay(session.PlayConfig{
		Mode:             session.ModeFreePlay,
		Level:            4,
		PlayerColor:      chess.Black,
		Game:             game.NewStandard(),
		EngineConfigured: true,
		Now:              func() time.Time { return now },
	})
	req, ok := play.PendingEngine()
	if !ok || req.Position == nil || !play.State().Thinking {
		t.Fatalf("initial engine request = %+v ok=%v state=%+v", req, ok, play.State())
	}
	e4, err := (chess.UCINotation{}).Decode(req.Position, "e2e4")
	if err != nil {
		t.Fatal(err)
	}
	play.EngineDone(req.ID, e4, nil)
	state := play.State()
	if state.EngineText != "engine: e4" || state.Thinking || !state.PlayerTurn {
		t.Fatalf("after engine move state = %+v", state)
	}
	play.Hint()
	hintReq, ok := play.PendingHint()
	if !ok {
		t.Fatal("hint should request an engine move")
	}
	hintMove, err := (chess.UCINotation{}).Decode(hintReq.Position, "e7e5")
	if err != nil {
		t.Fatal(err)
	}
	play.HintDone(hintReq.ID, hintMove, nil)
	state = play.State()
	if state.HintLevel != 1 || state.HintText == "" {
		t.Fatalf("hint state = %+v", state)
	}
	play.Pause()
	if !play.State().Paused {
		t.Fatal("pause did not open")
	}
	wasFlipped := play.State().Flipped
	play.PauseAction("flip")
	if play.State().Paused || play.State().Flipped == wasFlipped {
		t.Fatalf("flip state = %+v", play.State())
	}
	play.Pause()
	play.PauseAction("quit")
	if play.State().Confirm != "quit" {
		t.Fatalf("confirm = %q", play.State().Confirm)
	}
	play.Confirm(true)
	if !play.State().Abandoned {
		t.Fatal("quit confirm should abandon the session")
	}
}

func TestRunScoringStageAndDeadline(t *testing.T) {
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	run, err := session.NewRun(session.RunConfig{
		Title:    "SPRINT",
		Duration: 10 * time.Second,
		Seed:     7,
		Now:      func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("NewRun: %v", err)
	}
	state := run.State()
	if state.Running || state.Remaining != 10*time.Second {
		t.Fatalf("initial run state = %+v", state)
	}
	run.Input("zz")
	state = run.State()
	if !state.Running || state.Buffer != "zz" {
		t.Fatalf("after first key = %+v", state)
	}
	run.Submit()
	state = run.State()
	if state.Score != 0 || state.Misses != 1 || state.Streak != 0 || state.FeedbackStyle != session.StyleRed {
		t.Fatalf("after miss = %+v", state)
	}
	if len(state.MissesLog) != 1 || state.MissesLog[0].Typed != "zz" {
		t.Fatalf("misses = %+v", state.MissesLog)
	}
	now = now.Add(901 * time.Millisecond)
	if !run.Tick() {
		t.Fatal("tick should update visible state")
	}
	if state := run.State(); state.Buffer != "" || state.Feedback != "" {
		t.Fatalf("after feedback expiry = %+v", state)
	}
	// Answer four problems exactly to advance from Quiet to Captures.
	wantScore := 0
	for i := 0; i < 4; i++ {
		answer := run.State().Problem.SAN
		run.Input(answer)
		run.Submit()
		state = run.State()
		wantScore += 100 + 10*i
		if state.Score != wantScore || state.Exact != i+1 {
			t.Fatalf("after exact %d state = %+v", i+1, state)
		}
		now = now.Add(351 * time.Millisecond)
		run.Tick()
	}
	if state = run.State(); state.Stage != sprint.Captures {
		t.Fatalf("stage after four exact = %v, want captures", state.Stage)
	}
	now = now.Add(11 * time.Second)
	if !run.Tick() {
		t.Fatal("deadline tick should change state")
	}
	state = run.State()
	if !state.Finished || state.Aborted {
		t.Fatalf("finished state = %+v", state)
	}
	score := run.Score()
	if score.Score != wantScore || score.Exact != 4 || score.Misses != 1 {
		t.Fatalf("score = %+v", score)
	}
}

func TestRunSuffixGraceAbortAndDaily(t *testing.T) {
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	date := time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)
	run, err := session.NewRun(session.RunConfig{
		Title:     "DAILY",
		IsDaily:   true,
		Date:      date,
		DateLabel: date.Format("Mon 2 Jan"),
		Duration:  time.Minute,
		Seed:      9,
		Now:       func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("NewRun: %v", err)
	}
	if state := run.State(); !state.IsDaily || !strings.Contains(state.DateLabel, "17 Dec") {
		t.Fatalf("daily run state = %+v", state)
	}
	run.Input("x")
	run.Esc()
	if !run.State().ConfirmQuit {
		t.Fatal("Esc while running should ask for confirmation")
	}
	run.ConfirmQuit(false)
	if run.State().ConfirmQuit {
		t.Fatal("no should close the confirmation")
	}
	run.Esc()
	run.ConfirmQuit(true)
	if state := run.State(); !state.Aborted || state.Finished {
		t.Fatalf("aborted state = %+v", state)
	}
	if session.SprintNeedsSuffixGrace(sprint.Problem{SAN: "Qa8+"}, "Qa8") != true {
		t.Fatal("suffix grace should hold Qa8 for Qa8+")
	}
	if session.SprintNeedsSuffixGrace(sprint.Problem{SAN: "Qa8+"}, "Qa8+") != false {
		t.Fatal("complete answer should not need grace")
	}
}

func TestDrillSetAutoSubmitReadingAndSummary(t *testing.T) {
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	var subs []store.Submission
	generated, err := drill.Generate(drill.Coordinate, rand.New(rand.NewSource(1)), 2, nil)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	drillSet, err := session.NewDrill(session.DrillConfig{
		Drills: generated,
		Record: func(sub store.Submission) error {
			subs = append(subs, sub)
			return nil
		},
		Now: func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("NewDrill: %v", err)
	}
	for i := 0; i < 2; i++ {
		state := drillSet.State()
		if state.Current.Kind != drill.Coordinate {
			t.Fatalf("current = %+v", state.Current)
		}
		drillSet.Input(strings.ToUpper(state.Current.Square.String()))
		state = drillSet.State()
		if !state.Settle.Active {
			t.Fatal("coordinate answer should schedule a settle")
		}
		gen := state.Settle.Gen
		now = now.Add(300 * time.Millisecond)
		if !drillSet.Settle(gen) {
			t.Fatal("drill settle did not fire")
		}
		state = drillSet.State()
		if !state.Review || !strings.HasPrefix(state.Message, "✓ ") || state.Stats.Exact != i+1 {
			t.Fatalf("review state after %d = %+v", i+1, state)
		}
		finished, err := drillSet.ReviewNext()
		if err != nil {
			t.Fatalf("ReviewNext: %v", err)
		}
		if finished != (i == 1) {
			t.Fatalf("finished after %d = %v", i+1, finished)
		}
	}
	if len(subs) != 2 {
		t.Fatalf("submissions = %d", len(subs))
	}
	summary := session.SummarizeDrill(drillSet.Attempts())
	if summary.Total != 2 || summary.Exact != 2 || summary.ExactRate != 100 || summary.MedianMS != 50 {
		t.Fatalf("summary = %+v", summary)
	}

	// Reading drill: select the piece then its destination.
	e4 := chess.Move{}
	move, err := (chess.UCINotation{}).Decode(chess.StartingPosition(), "e2e4")
	if err != nil {
		t.Fatal(err)
	}
	e4 = *move
	reading, err := session.NewDrill(session.DrillConfig{
		Drills: []drill.Drill{{
			Kind: drill.Reading,
			FEN:  chess.StartingPosition().String(),
			Move: &e4,
			UCI:  "e2e4",
			SAN:  "e4",
		}},
		Now: func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("NewDrill reading: %v", err)
	}
	reading.PickSquare("e2")
	if state := reading.State(); !state.HasSelected || state.Selected != chess.E2 {
		t.Fatalf("after picking piece = %+v", state)
	}
	reading.PickSquare("e4")
	state := reading.State()
	if !state.Review || !strings.HasPrefix(state.Message, "✓ e4") {
		t.Fatalf("after destination state = %+v", state)
	}
}

func TestDrillCorrectionHintAndDecline(t *testing.T) {
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	move, err := (chess.UCINotation{}).Decode(chess.StartingPosition(), "g1f3")
	if err != nil {
		t.Fatal(err)
	}
	item := drill.Drill{
		Kind: drill.Transcribe,
		FEN:  chess.StartingPosition().String(),
		Move: move,
		UCI:  "g1f3",
		SAN:  "Nf3",
	}
	var subs []store.Submission
	drillSet, err := session.NewDrill(session.DrillConfig{
		Drills: []drill.Drill{item},
		Record: func(sub store.Submission) error {
			subs = append(subs, sub)
			return nil
		},
		Now: func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("NewDrill: %v", err)
	}
	drillSet.Hint()
	if state := drillSet.State(); state.HintLevel != 1 || state.HintText == "" {
		t.Fatalf("hint state = %+v", state)
	}
	drillSet.Input("Nf4")
	drillSet.Submit()
	state := drillSet.State()
	if !state.Pending || !strings.Contains(state.Message, "[y/n]") {
		t.Fatalf("correction state = %+v", state)
	}
	drillSet.PendingAnswer(false)
	state = drillSet.State()
	if !state.Review || state.Stats.Rejected != 1 || state.HintLevel != 1 {
		t.Fatalf("declined state = %+v", state)
	}
	if len(subs) != 1 || subs[0].Outcome != san.Rejected || subs[0].ErrorClass != san.FuzzyTypo || subs[0].HintLevel != 1 {
		t.Fatalf("declined submission = %+v", subs)
	}
	finished, err := drillSet.ReviewNext()
	if err != nil || !finished {
		t.Fatalf("ReviewNext = %v, %v", finished, err)
	}
}
