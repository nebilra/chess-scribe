package tui

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/game"
	"github.com/patrix/chess-scribe/internal/san"
	"github.com/patrix/chess-scribe/internal/session"
)

func playTestSession(t *testing.T) (*Session, chan Key, *bytes.Buffer) {
	t.Helper()
	f, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatalf("open /dev/null: %v", err)
	}
	t.Cleanup(func() { _ = f.Close() })
	keys := make(chan Key, 64)
	output := &bytes.Buffer{}
	return &Session{input: f, output: output, keys: keys}, keys, output
}

func sendKeys(keys chan Key, tokens ...any) {
	for _, token := range tokens {
		switch value := token.(type) {
		case Key:
			keys <- value
		case string:
			for _, r := range value {
				keys <- Key{Code: KeyRune, Rune: r}
			}
		}
	}
}

func waitPlay(t *testing.T, done chan PlayOutcome) PlayOutcome {
	t.Helper()
	select {
	case outcome := <-done:
		return outcome
	case <-time.After(3 * time.Second):
		t.Fatal("Play did not return")
		return PlayOutcome{}
	}
}

func TestPlayScoreSheetThreeStrikes(t *testing.T) {
	session, keys, _ := playTestSession(t)
	done := make(chan PlayOutcome, 1)
	go func() {
		outcome, err := Play(session, game.NewStandard(), PlayConfig{
			Mode:        ModeScoreSheet,
			Level:       4,
			PlayerColor: chess.White,
		})
		if err != nil {
			t.Errorf("Play: %v", err)
		}
		done <- outcome
	}()

	for i := 0; i < MaxStrikes; i++ {
		sendKeys(keys, "Ke2", Key{Code: KeyEnter})
	}
	outcome := waitPlay(t, done)
	if outcome.Reason != "strikes" || outcome.Result != "loss" {
		t.Fatalf("outcome = %+v, want strikes/loss", outcome)
	}
	if outcome.Stats.Strikes != MaxStrikes {
		t.Fatalf("strikes = %d, want %d", outcome.Stats.Strikes, MaxStrikes)
	}
	if outcome.Stats.Accepted != 0 {
		t.Fatalf("accepted = %d, want 0", outcome.Stats.Accepted)
	}
	if len(outcome.Mistakes) != MaxStrikes {
		t.Fatalf("mistakes = %d, want %d", len(outcome.Mistakes), MaxStrikes)
	}
}

func TestPlayResign(t *testing.T) {
	session, keys, _ := playTestSession(t)
	done := make(chan PlayOutcome, 1)
	go func() {
		outcome, err := Play(session, game.NewStandard(), PlayConfig{
			Level:       4,
			PlayerColor: chess.White,
		})
		if err != nil {
			t.Errorf("Play: %v", err)
		}
		done <- outcome
	}()

	sendKeys(keys, Key{Code: KeyEsc}, Key{Code: KeyDown}, Key{Code: KeyDown}, Key{Code: KeyDown}, Key{Code: KeyDown}, Key{Code: KeyEnter}, "y")
	outcome := waitPlay(t, done)
	if outcome.Reason != "resigned" || outcome.Result != "loss" {
		t.Fatalf("outcome = %+v, want resigned/loss", outcome)
	}
}

func TestPlayQuit(t *testing.T) {
	session, keys, _ := playTestSession(t)
	done := make(chan PlayOutcome, 1)
	go func() {
		outcome, err := Play(session, game.NewStandard(), PlayConfig{
			Level:       4,
			PlayerColor: chess.White,
		})
		if err != nil {
			t.Errorf("Play: %v", err)
		}
		done <- outcome
	}()

	keys <- Key{Code: KeyCtrlC}
	outcome := waitPlay(t, done)
	if outcome.Action != PlayQuit || outcome.Result != "abandoned" {
		t.Fatalf("outcome = %+v, want quit/abandoned", outcome)
	}
}

func TestPlayScoreSheetRejectsHints(t *testing.T) {
	session, keys, output := playTestSession(t)
	done := make(chan PlayOutcome, 1)
	go func() {
		outcome, err := Play(session, game.NewStandard(), PlayConfig{
			Mode:        ModeScoreSheet,
			Level:       4,
			PlayerColor: chess.White,
		})
		if err != nil {
			t.Errorf("Play: %v", err)
		}
		done <- outcome
	}()

	keys <- Key{Code: KeyRune, Rune: '?'}
	time.Sleep(20 * time.Millisecond)
	keys <- Key{Code: KeyCtrlC}
	waitPlay(t, done)
	if !bytes.Contains(output.Bytes(), []byte("No hints in Score Sheet")) {
		t.Fatal("score sheet did not reject the hint")
	}
}

func TestNeedsSuffixGrace(t *testing.T) {
	tests := []struct {
		result san.Result
		buffer string
		want   bool
	}{
		{san.Result{Outcome: san.Inexact, CanonicalSAN: "Qg7#"}, "Qg7", true},
		{san.Result{Outcome: san.Inexact, CanonicalSAN: "Nf3+"}, "Nf3", true},
		{san.Result{Outcome: san.Inexact, CanonicalSAN: "Nbd2"}, "Nd2", false},
		{san.Result{Outcome: san.Exact, CanonicalSAN: "Qg7#"}, "Qg7#", false},
		{san.Result{Outcome: san.Inexact, CanonicalSAN: "e4"}, "e2e4", false},
	}
	for _, tc := range tests {
		if got := session.NeedsSuffixGrace(tc.result, tc.buffer); got != tc.want {
			t.Errorf("session.NeedsSuffixGrace(%q, %q) = %v, want %v", tc.result.CanonicalSAN, tc.buffer, got, tc.want)
		}
	}
}

func TestPlayScoreSheetCorrectionDecline(t *testing.T) {
	session, keys, _ := playTestSession(t)
	done := make(chan PlayOutcome, 1)
	go func() {
		outcome, err := Play(session, game.NewStandard(), PlayConfig{
			Mode:        ModeScoreSheet,
			Level:       4,
			PlayerColor: chess.White,
		})
		if err != nil {
			t.Errorf("Play: %v", err)
		}
		done <- outcome
	}()

	sendKeys(keys, "Nf6", Key{Code: KeyEnter})
	keys <- Key{Code: KeyRune, Rune: 'N'} // knight prefix, must not decline
	time.Sleep(20 * time.Millisecond)
	keys <- Key{Code: KeyRune, Rune: 'n'}
	time.Sleep(20 * time.Millisecond)
	keys <- Key{Code: KeyCtrlC}
	outcome := waitPlay(t, done)
	if outcome.Stats.Strikes != 1 {
		t.Fatalf("strikes = %d, want 1 after one declined correction", outcome.Stats.Strikes)
	}
	if outcome.Stats.Errors != 1 {
		t.Fatalf("errors = %d, want 1", outcome.Stats.Errors)
	}
}

func TestGameOverActions(t *testing.T) {
	tests := []struct {
		key  Key
		want GameOverAction
	}{
		{Key{Code: KeyEnter}, GameOverRematch},
		{Key{Code: KeyEsc}, GameOverHome},
		{Key{Code: KeyRune, Rune: 'n'}, GameOverSetup},
		{Key{Code: KeyRune, Rune: 'q'}, GameOverQuit},
	}
	for _, tc := range tests {
		session, keys, _ := playTestSession(t)
		g := game.NewStandard()
		keys <- tc.key
		got, err := GameOver(session, GameOverOptions{
			Game:  g,
			Mode:  ModeFreePlay,
			Level: 4,
			Title: "DRAW",
			Stats: GameStats{},
		})
		if err != nil {
			t.Fatalf("GameOver: %v", err)
		}
		if got != tc.want {
			t.Errorf("key %+v returned %v, want %v", tc.key, got, tc.want)
		}
	}
}

func TestPlayQuitToMenu(t *testing.T) {
	session, keys, _ := playTestSession(t)
	done := make(chan PlayOutcome, 1)
	go func() {
		outcome, err := Play(session, game.NewStandard(), PlayConfig{
			Level:       4,
			PlayerColor: chess.White,
		})
		if err != nil {
			t.Errorf("Play: %v", err)
		}
		done <- outcome
	}()

	sendKeys(keys, Key{Code: KeyEsc})
	for i := 0; i < 6; i++ {
		keys <- Key{Code: KeyDown}
	}
	keys <- Key{Code: KeyEnter}
	keys <- Key{Code: KeyRune, Rune: 'y'}
	outcome := waitPlay(t, done)
	if outcome.Action != PlayHome || outcome.Result != "abandoned" {
		t.Fatalf("outcome = %+v, want home/abandoned", outcome)
	}
}

func TestGameOverDrillAction(t *testing.T) {
	session, keys, _ := playTestSession(t)
	keys <- Key{Code: KeyRune, Rune: 'd'}
	got, err := GameOver(session, GameOverOptions{
		Game:           game.NewStandard(),
		Mode:           ModeFreePlay,
		Level:          4,
		Title:          "DRAW",
		Stats:          GameStats{Errors: 2},
		DrillAvailable: true,
	})
	if err != nil {
		t.Fatalf("GameOver: %v", err)
	}
	if got != GameOverDrill {
		t.Fatalf("d returned %v, want drill", got)
	}
}

func TestGroupMistakes(t *testing.T) {
	got := groupMistakes([]Mistake{
		{Typed: "Ke2", Note: "occupied"},
		{Typed: "Nd2", Correct: "Nbd2"},
		{Typed: "Ke2", Note: "occupied"},
	})
	if len(got) != 2 {
		t.Fatalf("groups = %d, want 2", len(got))
	}
	if got[0].Typed != "Ke2" || got[0].Count != 2 {
		t.Fatalf("first group = %+v", got[0])
	}
	if got[1].Typed != "Nd2" || got[1].Count != 1 {
		t.Fatalf("second group = %+v", got[1])
	}
}

func TestGameOverLevelAction(t *testing.T) {
	session, keys, _ := playTestSession(t)
	keys <- Key{Code: KeyRune, Rune: 'l'}
	got, err := GameOver(session, GameOverOptions{
		Game:      game.NewStandard(),
		Mode:      ModeFreePlay,
		Level:     5,
		Title:     "CHECKMATE — you win",
		NextLevel: 6,
	})
	if err != nil {
		t.Fatalf("GameOver: %v", err)
	}
	if got != GameOverLevel {
		t.Fatalf("l returned %v, want level up", got)
	}
}

func TestRenderGameOverLevelCoach(t *testing.T) {
	out := stripANSI(renderGameOverView(90, 28, GameOverOptions{
		Game:      game.NewStandard(),
		Mode:      ModeScoreSheet,
		Level:     5,
		Title:     "CHECKMATE — you win",
		Stats:     GameStats{Accepted: 8, Exact: 8, BestStreak: 8},
		NextLevel: 6,
		Coach:     "Clean sheet. Ready for level 6.",
	}))
	for _, want := range []string{"Clean sheet", "level 6"} {
		if !strings.Contains(out, want) {
			t.Errorf("result screen does not contain %q", want)
		}
	}
}

func TestPlayQuitToMenuVim(t *testing.T) {
	session, keys, _ := playTestSession(t)
	done := make(chan PlayOutcome, 1)
	go func() {
		outcome, err := Play(session, game.NewStandard(), PlayConfig{
			Level:       4,
			PlayerColor: chess.White,
		})
		if err != nil {
			t.Errorf("Play: %v", err)
		}
		done <- outcome
	}()

	sendKeys(keys, Key{Code: KeyEsc})
	for i := 0; i < 6; i++ {
		keys <- Key{Code: KeyRune, Rune: 'j'}
	}
	keys <- Key{Code: KeyEnter}
	keys <- Key{Code: KeyRune, Rune: 'y'}
	outcome := waitPlay(t, done)
	if outcome.Action != PlayHome {
		t.Fatalf("action = %v, want home", outcome.Action)
	}
}
