package gui

import (
	"errors"
	"github.com/patrix/chess-scribe/internal/config"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/session"
	"github.com/patrix/chess-scribe/internal/store"
	"github.com/patrix/chess-scribe/internal/themes"
)

type fakeEngine struct {
	mu     sync.Mutex
	moves  []string
	err    error
	closed bool
}

func (f *fakeEngine) BestMove(pos *chess.Position) (*chess.Move, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return nil, f.err
	}
	if len(f.moves) > 0 {
		uci := f.moves[0]
		f.moves = f.moves[1:]
		move, err := (chess.UCINotation{}).Decode(pos, uci)
		if err != nil {
			return nil, err
		}
		return move, nil
	}
	valid := pos.ValidMoves()
	if len(valid) == 0 {
		return nil, errors.New("fake engine: no legal moves")
	}
	for _, preferred := range []string{"e2e4", "e7e5"} {
		for i := range valid {
			if (chess.UCINotation{}).Encode(pos, &valid[i]) == preferred {
				move := valid[i]
				return &move, nil
			}
		}
	}
	move := valid[0]
	return &move, nil
}

func (f *fakeEngine) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = true
	return nil
}

func newFakeApp(t *testing.T, opts Options, moves ...string) *App {
	t.Helper()
	opts.DBPath = filepath.Join(t.TempDir(), "scribe.db")
	if opts.EnginePath == "" {
		opts.EnginePath = "fake-stockfish"
	}
	if opts.Level == 0 {
		opts.Level = 4
	}
	if opts.Mode == "" {
		opts.Mode = ModeFreePlay
	}
	opts.EngineFactory = func(path string, level int) (EngineClient, error) {
		return &fakeEngine{moves: append([]string(nil), moves...)}, nil
	}
	app, err := New(opts)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(app.Close)
	app.mu.Lock()
	app.engineReady = true
	app.mu.Unlock()
	return app
}

func waitFor(t *testing.T, app *App, desc string, cond func(State) bool) State {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		state := app.GetState()
		if cond(state) {
			return state
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s; last state screen=%q", desc, state.Screen)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func enterGame(t *testing.T, app *App, mode string) State {
	t.Helper()
	state := app.homeChoose(mode)
	if state.Screen != ScreenSetup {
		t.Fatalf("HomeChoose(%q) screen = %q, want setup", mode, state.Screen)
	}
	state = app.setupStart()
	if state.Screen != ScreenGame || state.Game == nil {
		t.Fatalf("SetupStart screen = %q, want game (setup msg %q)", state.Screen, setupMessage(state))
	}
	return state
}

func setupMessage(state State) string {
	if state.Setup != nil {
		return state.Setup.Message
	}
	return ""
}

func TestHomeAndSetup(t *testing.T) {
	app := newFakeApp(t, Options{})
	state := app.GetState()
	if state.Screen != ScreenHome || state.Home == nil {
		t.Fatalf("initial state = %+v", state)
	}
	if state.Home.Stats != "No games yet" || !state.Home.NewPlayer {
		t.Fatalf("home = %+v", state.Home)
	}
	if state.Home.Tip == "" {
		t.Fatal("home tip empty")
	}
	state = app.homeChoose("score-sheet")
	if state.Screen != ScreenSetup || state.Setup.Mode != ModeScoreSheet {
		t.Fatalf("setup = %+v", state.Setup)
	}
	state = app.setupAdjustLevel(3)
	if state.Setup.Level != 7 {
		t.Fatalf("level = %d, want 7", state.Setup.Level)
	}
	state = app.setupSetLevel(99)
	if state.Setup.Level != 12 {
		t.Fatalf("clamped level = %d, want 12", state.Setup.Level)
	}
	state = app.setupSetLevel(-4)
	if state.Setup.Level != 1 {
		t.Fatalf("clamped level = %d, want 1", state.Setup.Level)
	}
	state = app.setupSetColor("black")
	if state.Setup.PlayerColor != "black" {
		t.Fatalf("color = %q", state.Setup.PlayerColor)
	}
	state = app.setupSetMode(ModeFreePlay)
	if state.Setup.Mode != ModeFreePlay || state.Setup.ModeLabel != "Free Play" {
		t.Fatalf("mode = %+v", state.Setup)
	}
	state = app.goHome()
	if state.Screen != ScreenHome {
		t.Fatalf("GoHome screen = %q", state.Screen)
	}
}

func TestSetupRequiresEngine(t *testing.T) {
	app := newFakeApp(t, Options{})
	app.engineReady = false
	state := app.homeChoose("free")
	if state.Setup.EngineReady {
		t.Fatal("setup should report engine missing")
	}
	state = app.setupStart()
	if state.Screen != ScreenSetup || !strings.Contains(state.Setup.Message, "Stockfish is required") {
		t.Fatalf("state = %+v setup=%+v", state, state.Setup)
	}
}

func TestGameAutoSubmitAndEngineReply(t *testing.T) {
	app := newFakeApp(t, Options{}, "e7e5")
	state := enterGame(t, app, "free")
	if len(state.Game.Board.Squares) != 64 {
		t.Fatalf("board squares = %d", len(state.Game.Board.Squares))
	}
	if state.Game.Board.Turn != "white" || !state.Game.PlayerTurn {
		t.Fatalf("turn = %q playerTurn=%v", state.Game.Board.Turn, state.Game.PlayerTurn)
	}
	// A complete move auto-submits after the settle delay.
	state = app.gameSetBuffer("e4")
	if state.Game.Input != "e4" {
		t.Fatalf("input = %q", state.Game.Input)
	}
	state = waitFor(t, app, "engine reply", func(s State) bool {
		return s.Screen == ScreenGame && s.Game != nil && len(s.Game.History) == 2
	})
	if state.Game.History[0].SAN != "e4" || state.Game.History[1].SAN != "e5" {
		t.Fatalf("history = %+v", state.Game.History)
	}
	if state.Game.EngineText != "engine: e5" {
		t.Fatalf("engine text = %q", state.Game.EngineText)
	}
	if state.Game.Stats.Accepted != 1 || state.Game.Stats.Exact != 1 || state.Game.Stats.BestStreak != 1 {
		t.Fatalf("stats = %+v", state.Game.Stats)
	}
	if state.Game.Input != "" || state.Game.PlayerTurn != true {
		t.Fatalf("after reply input=%q turn=%v", state.Game.Input, state.Game.PlayerTurn)
	}
	last := 0
	for _, sq := range state.Game.Board.Squares {
		if sq.LastMove {
			last++
		}
	}
	if last != 2 {
		t.Fatalf("last move highlighted squares = %d, want 2", last)
	}
}

func TestGameInexactAndCorrection(t *testing.T) {
	app := newFakeApp(t, Options{}, "e7e5")
	enterGame(t, app, "free")

	state := app.gameSetBuffer("e2e4")
	state = app.gameSubmit()
	if !strings.Contains(state.Game.Message, "Long algebraic") || state.Game.MessageStyle != "amber" {
		t.Fatalf("inexact message = %q style=%q", state.Game.Message, state.Game.MessageStyle)
	}
	if len(state.Game.History) < 1 || state.Game.History[0].SAN != "e4" {
		t.Fatalf("history after inexact = %+v", state.Game.History)
	}
	state = waitFor(t, app, "engine e5", func(s State) bool {
		return s.Screen == ScreenGame && s.Game != nil && len(s.Game.History) == 2
	})
	if state.Game.Stats.Accepted != 1 || state.Game.Stats.Exact != 0 || state.Game.Stats.Errors != 1 {
		t.Fatalf("stats = %+v", state.Game.Stats)
	}

	state = app.gameSetBuffer("Nf4")
	state = app.gameSubmit()
	if state.Game.Pending == nil || state.Game.Pending.Kind != "corrected" {
		t.Fatalf("pending = %+v message=%q", state.Game.Pending, state.Game.Message)
	}
	if !strings.Contains(state.Game.Message, "Did you mean Nf3?") {
		t.Fatalf("message = %q", state.Game.Message)
	}
	state = app.gamePendingAnswer(true)
	if state.Game.Pending != nil {
		t.Fatal("pending not cleared")
	}
	if len(state.Game.History) < 3 || state.Game.History[2].SAN != "Nf3" ||
		!strings.Contains(state.Game.Message, "Nf3 (corrected)") {
		t.Fatalf("history=%+v message=%q", state.Game.History, state.Game.Message)
	}
}

func TestGameCorrectionDeclinedScoresStrike(t *testing.T) {
	app := newFakeApp(t, Options{}, "e7e5")
	enterGame(t, app, "score-sheet")
	state := app.gameSetBuffer("Nf4")
	state = app.gameSubmit()
	if state.Game.Pending == nil {
		t.Fatal("expected correction prompt")
	}
	if !strings.Contains(state.Game.Message, "strike 1/3") {
		t.Fatalf("message = %q", state.Game.Message)
	}
	state = app.gamePendingAnswer(false)
	if state.Game.Pending != nil {
		t.Fatal("pending should clear after decline")
	}
	if state.Game.Strikes != 1 || state.Game.Stats.Errors != 1 || state.Game.Stats.Accepted != 0 {
		t.Fatalf("strikes=%d stats=%+v", state.Game.Strikes, state.Game.Stats)
	}
	if !strings.Contains(state.Game.Message, "Not played.") {
		t.Fatalf("message = %q", state.Game.Message)
	}
	if len(state.Game.History) != 0 {
		t.Fatalf("declined move should not be played: %+v", state.Game.History)
	}
}

func TestGameAmbiguityChoice(t *testing.T) {
	const both = "k7/8/8/8/8/2p5/1P6/4B2K w - - 0 1"
	app := newFakeApp(t, Options{FEN: both})
	enterGame(t, app, "free")
	state := app.gameSetBuffer("bxc3")
	state = app.gameSubmit()
	if state.Game.Pending == nil || state.Game.Pending.Kind != "ambiguous" {
		t.Fatalf("pending = %+v message=%q", state.Game.Pending, state.Game.Message)
	}
	if !strings.Contains(state.Game.Message, "y = bxc3 · n = Bxc3") {
		t.Fatalf("message = %q", state.Game.Message)
	}
	state = app.gamePendingAnswer(false)
	if state.Game.Pending != nil {
		t.Fatal("pending not cleared")
	}
	if len(state.Game.History) < 1 || state.Game.History[0].SAN != "Bxc3" {
		t.Fatalf("history = %+v", state.Game.History)
	}
}

func TestScoreSheetThreeStrikes(t *testing.T) {
	app := newFakeApp(t, Options{})
	enterGame(t, app, "score-sheet")
	state := app.gameHint()
	if !strings.Contains(state.Game.Message, "No hints in Score Sheet") {
		t.Fatalf("hint message = %q", state.Game.Message)
	}
	for i := 0; i < session.MaxStrikes; i++ {
		app.gameSetBuffer("Ke2")
		state = app.gameSubmit()
	}
	if state.Screen != ScreenGameOver || state.GameOver == nil {
		t.Fatalf("screen = %q", state.Screen)
	}
	if state.GameOver.Title != "SCORE SHEET FAILED" || state.GameOver.Stats.Strikes != session.MaxStrikes {
		t.Fatalf("game over = %+v", state.GameOver)
	}
	if len(state.GameOver.Mistakes) != 1 || state.GameOver.Mistakes[0].Count != session.MaxStrikes {
		t.Fatalf("mistakes = %+v", state.GameOver.Mistakes)
	}
	state = app.gameOverAction("setup")
	if state.Screen != ScreenSetup {
		t.Fatalf("setup action screen = %q", state.Screen)
	}
}

func TestFreePlayHintTakebackPauseResignAndRematch(t *testing.T) {
	app := newFakeApp(t, Options{}, "e7e5")
	enterGame(t, app, "free")

	app.gameSetBuffer("e4")
	app.gameSubmit()
	waitFor(t, app, "engine e5", func(s State) bool {
		return s.Game != nil && len(s.Game.History) == 2
	})

	state := app.gameTakeBack()
	if len(state.Game.History) != 0 || !strings.Contains(state.Game.Message, "2 plies") {
		t.Fatalf("takeback history=%+v message=%q", state.Game.History, state.Game.Message)
	}

	state = app.gameHint()
	if state.Game.Thinking != true && state.Game.HintText == "" {
		t.Fatalf("hint state = %+v", state.Game)
	}
	state = waitFor(t, app, "hint level 1", func(s State) bool {
		return s.Game != nil && strings.Contains(s.Game.HintText, "The piece is a pawn")
	})
	if state.Game.HintLevel != 1 {
		t.Fatalf("hint level = %d", state.Game.HintLevel)
	}
	state = app.gameHint()
	if state.Game.HintText != "It starts on e2." || state.Game.HintLevel != 2 {
		t.Fatalf("hint level 2 = %q level=%d", state.Game.HintText, state.Game.HintLevel)
	}
	hinted := 0
	for _, sq := range state.Game.Board.Squares {
		if sq.Hint {
			hinted++
		}
	}
	if hinted != 1 {
		t.Fatalf("hint highlighted squares = %d, want 1", hinted)
	}
	state = app.gameHint()
	if !strings.Contains(state.Game.HintText, "Write e4") || state.Game.HintLevel != 3 {
		t.Fatalf("hint level 3 = %q level=%d", state.Game.HintText, state.Game.HintLevel)
	}
	state = app.gameHint()
	if state.Game.HintText != "No more hints." {
		t.Fatalf("hint cap = %q", state.Game.HintText)
	}
	if state.Game.Stats.Hints != 3 {
		t.Fatalf("hints used = %d, want 3", state.Game.Stats.Hints)
	}

	state = app.gamePause()
	if !state.Game.Paused {
		t.Fatal("game should be paused")
	}
	if len(state.Game.PauseOptions) != 7 {
		t.Fatalf("pause options = %+v", state.Game.PauseOptions)
	}
	state = app.gamePauseAction("flip")
	if state.Game.Paused || state.Game.Flipped == false {
		t.Fatalf("flip paused=%v flipped=%v", state.Game.Paused, state.Game.Flipped)
	}
	state = app.gamePause()
	state = app.gamePauseAction("quit")
	if state.Game.Confirm != "quit" {
		t.Fatalf("confirm = %q", state.Game.Confirm)
	}
	state = app.gameConfirm(false)
	if state.Game.Confirm != "" || !state.Game.Paused {
		t.Fatalf("after decline confirm=%q paused=%v", state.Game.Confirm, state.Game.Paused)
	}
	state = app.gamePauseAction("resign")
	state = app.gameConfirm(true)
	if state.Screen != ScreenGameOver || state.GameOver.Title != "RESIGNED — Stockfish wins" || state.GameOver.Result != "Stockfish wins" {
		t.Fatalf("game over = screen %q %+v", state.Screen, state.GameOver)
	}
	if len(state.GameOver.Actions) == 0 || state.GameOver.Actions[0].Action != "rematch" {
		t.Fatalf("actions = %+v", state.GameOver.Actions)
	}
	state = app.gameOverAction("rematch")
	if state.Screen != ScreenGame || state.Game == nil || state.Game.Level != 4 {
		t.Fatalf("rematch state = %+v", state)
	}
	// Quit to menu from the pause menu abandons the game.
	app.gamePause()
	app.gamePauseAction("quit")
	state = app.gameConfirm(true)
	if state.Screen != ScreenHome {
		t.Fatalf("quit-to-menu screen = %q", state.Screen)
	}
}

func TestTakeBackNothingAndScoreSheetRefuses(t *testing.T) {
	app := newFakeApp(t, Options{})
	enterGame(t, app, "score-sheet")
	state := app.gameTakeBack()
	if !strings.Contains(state.Game.Message, "No takebacks in Score Sheet") {
		t.Fatalf("message = %q", state.Game.Message)
	}
	app.goHome()
	enterGame(t, app, "free")
	state = app.gameTakeBack()
	if !strings.Contains(state.Game.Message, "Nothing to take back") {
		t.Fatalf("message = %q", state.Game.Message)
	}
}

func TestGameCheckmateGameOverAndPGN(t *testing.T) {
	pgnPath := filepath.Join(t.TempDir(), "game.pgn")
	app := newFakeApp(t, Options{PGNPath: pgnPath}, "e7e5", "d8h4")
	enterGame(t, app, "free")
	app.gameSetBuffer("f2f3")
	app.gameSubmit()
	waitFor(t, app, "engine e5", func(s State) bool {
		return s.Game != nil && len(s.Game.History) == 2
	})
	app.gameSetBuffer("g2g4")
	app.gameSubmit()
	state := waitFor(t, app, "checkmate", func(s State) bool {
		return s.Screen == ScreenGameOver
	})
	if state.GameOver.Title != "CHECKMATE — Stockfish wins" || state.GameOver.Result != "Stockfish wins" || state.GameOver.Headline != "CHECKMATE" {
		t.Fatalf("game over = %+v", state.GameOver)
	}
	if !state.GameOver.Board.InCheck {
		t.Fatal("final board should show check")
	}
	if state.GameOver.PGNPath != pgnPath || state.GameOver.PGNErr != "" {
		t.Fatalf("pgn path=%q err=%q", state.GameOver.PGNPath, state.GameOver.PGNErr)
	}
	data, err := os.ReadFile(pgnPath)
	if err != nil {
		t.Fatalf("read pgn: %v", err)
	}
	if !strings.Contains(string(data), "1. f3 e5 2. g4 Qh4#") {
		t.Fatalf("pgn = %s", data)
	}
	txt := string(data)
	if !strings.Contains(txt, "[Level \"4\"]") {
		t.Fatalf("pgn missing level: %s", txt)
	}
}

func TestLevelCoach(t *testing.T) {
	next, coach := session.LevelCoach(ModeScoreSheet, "win", 6, 0, 0, 0, 4)
	if next != 5 || !strings.Contains(coach, "Clean sheet.") || !strings.Contains(coach, "Ready for level 5.") {
		t.Fatalf("next=%d coach=%q", next, coach)
	}
	next, _ = session.LevelCoach(ModeFreePlay, "win", 6, 0, 0, 0, 12)
	if next != 0 {
		t.Fatalf("at max level next=%d, want 0", next)
	}
}

func TestGameErrorReplayAvailableAndDrillAction(t *testing.T) {
	app := newFakeApp(t, Options{}, "e7e5", "b8c6")
	enterGame(t, app, "free")
	app.gameSetBuffer("e2e4")
	state := app.gameSubmit()
	if state.Game.MessageStyle != "amber" {
		t.Fatalf("want inexact accepted move, got %q", state.Game.Message)
	}
	waitFor(t, app, "engine reply", func(s State) bool {
		return s.Game != nil && len(s.Game.History) == 2
	})
	// Move a second time with an inexact long-algebraic move and finish via resign.
	app.gameSetBuffer("g1f3")
	app.gameSubmit()
	waitFor(t, app, "engine reply 2", func(s State) bool {
		return s.Game != nil && len(s.Game.History) == 4
	})
	app.gamePause()
	app.gamePauseAction("resign")
	state = app.gameConfirm(true)
	if !state.GameOver.DrillAvailable {
		t.Fatalf("drill should be available for replay: %+v", state.GameOver)
	}
	hasDrill := false
	for _, act := range state.GameOver.Actions {
		if act.Action == "drill" {
			hasDrill = true
		}
	}
	if !hasDrill {
		t.Fatalf("actions missing drill: %+v", state.GameOver.Actions)
	}
	state = app.gameOverAction("drill")
	if state.Screen != ScreenDrillSetup || state.DrillSetup == nil {
		t.Fatalf("screen = %q", state.Screen)
	}
	if !state.DrillSetup.ErrorReplayAvailable || state.DrillSetup.SelectedKind != "error_replay" {
		t.Fatalf("drill setup = %+v", state.DrillSetup)
	}
}

func TestSprintRunScoringAndResult(t *testing.T) {
	app := newFakeApp(t, Options{})
	state := app.homeChoose("sprint")
	if state.Screen != ScreenSprintIntro || state.SprintIntro == nil || len(state.SprintIntro.Top) != 0 {
		t.Fatalf("sprint intro = %+v", state.SprintIntro)
	}
	state = app.sprintStart()
	if state.Screen != ScreenRun || state.Run == nil || state.Run.Running {
		t.Fatalf("run state = %+v", state.Run)
	}
	app.mu.Lock()
	sanAnswer := app.run.run.State().Problem.SAN
	app.mu.Unlock()
	if sanAnswer == "" {
		t.Fatal("empty sprint answer")
	}
	state = app.sprintInput(sanAnswer)
	if !state.Run.Running || state.Run.Input != sanAnswer {
		t.Fatalf("after input running=%v input=%q", state.Run.Running, state.Run.Input)
	}
	state = app.sprintSubmit()
	if state.Run.Score != 100 || state.Run.Exact != 1 || state.Run.Streak != 1 || state.Run.BestStreak != 1 {
		t.Fatalf("after exact submit run = %+v", state.Run)
	}
	if !strings.HasPrefix(state.Run.Feedback, "✓") {
		t.Fatalf("feedback = %q", state.Run.Feedback)
	}
	if !state.Run.InputLocked {
		t.Fatal("input should lock during feedback")
	}
	// Force the clock to expire to reach the result screen quickly.
	app.mu.Lock()
	app.now = func() time.Time { return time.Now().Add(2 * time.Minute) }
	app.mu.Unlock()
	state = waitFor(t, app, "sprint result", func(s State) bool {
		return s.Screen == ScreenSprintResult
	})
	if state.SprintResult == nil || state.SprintResult.Score != 100 || !state.SprintResult.Saved || !state.SprintResult.NewBest {
		t.Fatalf("sprint result = %+v", state.SprintResult)
	}
	if len(state.SprintResult.Top) != 1 || state.SprintResult.Top[0].Score != 100 {
		t.Fatalf("top = %+v", state.SprintResult.Top)
	}
	if state.SprintResult.Note != "" {
		t.Fatalf("note = %q", state.SprintResult.Note)
	}
	state = app.sprintAgain()
	if state.Screen != ScreenRun || state.Run.Score != 0 {
		t.Fatalf("again state = %+v", state.Run)
	}
	state = app.sprintEsc()
	if state.Screen != ScreenHome {
		t.Fatalf("esc from idle run screen = %q", state.Screen)
	}
	state = app.homeChoose("sprint")
	if len(state.SprintIntro.Top) != 1 || state.SprintIntro.Top[0].Score != 100 {
		t.Fatalf("intro top after save = %+v", state.SprintIntro.Top)
	}
}

func TestSprintMissAndAbort(t *testing.T) {
	app := newFakeApp(t, Options{})
	app.homeChoose("sprint")
	app.sprintStart()
	state := app.sprintInput("zz")
	if !state.Run.Running {
		t.Fatal("first key should start clock")
	}
	state = app.sprintSubmit()
	if state.Run.Score != 0 || state.Run.Misses != 1 || state.Run.Streak != 0 {
		t.Fatalf("after miss run = %+v", state.Run)
	}
	if !strings.HasPrefix(state.Run.Feedback, "✗") {
		t.Fatalf("feedback = %q", state.Run.Feedback)
	}
	state = app.sprintEsc()
	if !state.Run.ConfirmQuit {
		t.Fatal("expected end-run confirmation")
	}
	state = app.sprintConfirmQuit(false)
	if state.Run.ConfirmQuit {
		t.Fatal("confirmation should close on no")
	}
	state = app.sprintEsc()
	state = app.sprintConfirmQuit(true)
	if state.Screen != ScreenHome {
		t.Fatalf("abort screen = %q", state.Screen)
	}
	// Aborted runs are not saved.
	state = app.homeChoose("sprint")
	if len(state.SprintIntro.Top) != 0 {
		t.Fatalf("aborted run should not be saved: %+v", state.SprintIntro.Top)
	}
}

func TestSprintZeroScoreNotSaved(t *testing.T) {
	app := newFakeApp(t, Options{})
	app.homeChoose("sprint")
	app.sprintStart()
	app.sprintInput("x")
	app.sprintSubmit()
	app.mu.Lock()
	app.now = func() time.Time { return time.Now().Add(2 * time.Minute) }
	app.mu.Unlock()
	state := waitFor(t, app, "sprint result", func(s State) bool { return s.Screen == ScreenSprintResult })
	if state.SprintResult.Saved || state.SprintResult.Note == "" || len(state.SprintResult.Top) != 0 {
		t.Fatalf("result = %+v", state.SprintResult)
	}
	if len(state.SprintResult.MissesLog) != 1 {
		t.Fatalf("misses log = %+v", state.SprintResult.MissesLog)
	}
}

func TestDailySheetOncePerDay(t *testing.T) {
	app := newFakeApp(t, Options{})
	state := app.homeChoose("daily")
	if state.Screen != ScreenDailyIntro || state.DailyIntro == nil || state.DailyIntro.Completed != nil {
		t.Fatalf("daily intro = %+v", state.DailyIntro)
	}
	state = app.dailyStart()
	if state.Screen != ScreenRun || state.Run == nil || !state.Run.IsDaily || state.Run.Title != "DAILY" {
		t.Fatalf("daily run = %+v", state.Run)
	}
	app.mu.Lock()
	answer := app.run.run.State().Problem.SAN
	app.mu.Unlock()
	app.sprintInput(answer)
	app.sprintSubmit()
	app.mu.Lock()
	app.now = func() time.Time { return time.Now().Add(2 * time.Minute) }
	app.mu.Unlock()
	state = waitFor(t, app, "daily result", func(s State) bool { return s.Screen == ScreenDailyResult })
	if state.DailyResult == nil || state.DailyResult.Score != 100 || !state.DailyResult.Saved {
		t.Fatalf("daily result = %+v", state.DailyResult)
	}
	if state.DailyResult.Summary.Streak != 1 || state.DailyResult.Summary.Best != 100 || !state.DailyResult.Summary.NewBest {
		t.Fatalf("summary = %+v", state.DailyResult.Summary)
	}
	state = app.goHome()
	if state.Screen != ScreenHome {
		t.Fatalf("home screen = %q", state.Screen)
	}
	state = app.homeChoose("daily")
	if state.DailyIntro.Completed == nil || state.DailyIntro.Completed.Score != 100 || state.DailyIntro.Streak != 1 {
		t.Fatalf("daily intro after completion = %+v", state.DailyIntro)
	}
	state = app.dailyStart()
	if state.Screen != ScreenDailyIntro {
		t.Fatalf("second daily start should stay on intro, got %q", state.Screen)
	}
}

func TestDrillCoordinateAutoSubmitAndSummary(t *testing.T) {
	app := newFakeApp(t, Options{})
	state := app.homeChoose("drill")
	if state.Screen != ScreenDrillSetup || len(state.DrillSetup.Kinds) != 5 || len(state.DrillSetup.Counts) != 4 {
		t.Fatalf("drill setup = %+v", state.DrillSetup)
	}
	state = app.drillSetupSelectKind("coordinate")
	state = app.drillSetupSelectCount(5)
	if state.DrillSetup.SelectedKind != "coordinate" || state.DrillSetup.SelectedCount != 5 {
		t.Fatalf("setup selection = %+v", state.DrillSetup)
	}
	state = app.drillSetupStart()
	if state.Screen != ScreenDrill || state.Drill == nil || state.Drill.Total != 5 || state.Drill.Kind != "coordinate" {
		t.Fatalf("drill start = %+v", state.Drill)
	}
	marked := 0
	for _, sq := range state.Drill.Board.Squares {
		if sq.Mark {
			marked++
		}
	}
	if marked != 1 {
		t.Fatalf("marked squares = %d, want 1", marked)
	}
	app.mu.Lock()
	target := app.drill.drill.State().Current.Target()
	app.mu.Unlock()
	state = app.drillInput(target)
	state = waitFor(t, app, "coordinate review", func(s State) bool {
		return s.Drill != nil && s.Drill.Review
	})
	if !strings.Contains(state.Drill.Message, "✓") || state.Drill.Stats.Exact != 1 {
		t.Fatalf("review = %+v", state.Drill)
	}
	state = app.drillEnd()
	if state.Screen != ScreenDrillSummary || state.DrillSummary == nil || state.DrillSummary.Total != 1 {
		t.Fatalf("summary = %+v", state.DrillSummary)
	}
	if state.DrillSummary.Exact != 1 || state.DrillSummary.ExactRate != 100 {
		t.Fatalf("summary numbers = %+v", state.DrillSummary)
	}
	state = app.goHome()
	if state.Screen != ScreenHome {
		t.Fatalf("home = %q", state.Screen)
	}
}

func TestDrillReadingSelectionAndCursor(t *testing.T) {
	app := newFakeApp(t, Options{})
	app.homeChoose("drill")
	app.drillSetupSelectKind("reading")
	app.drillSetupSelectCount(5)
	state := app.drillSetupStart()
	if state.Drill.Kind != "reading" || !state.Drill.IsReading {
		t.Fatalf("drill = %+v", state.Drill)
	}
	app.mu.Lock()
	uci := app.drill.drill.State().Current.UCI
	from := uci[:2]
	to := uci[2:4]
	app.mu.Unlock()

	opponentFirst := ""
	for _, sq := range state.Drill.Board.Squares {
		if sq.Piece != "" && sq.Color != state.Drill.Board.Turn {
			opponentFirst = sq.Square
			break
		}
	}
	if opponentFirst == "" {
		t.Fatal("no opponent piece on first reading board")
	}
	state = app.drillPickSquare(opponentFirst)
	if state.Drill.HasSelected || !strings.Contains(state.Drill.Message, "Pick a piece of the side to move") {
		t.Fatalf("picking opponent piece should warn: %+v", state.Drill)
	}
	state = app.drillPickSquare(from)
	if !state.Drill.HasSelected || state.Drill.Selected != from {
		t.Fatalf("select from = %+v", state.Drill)
	}
	state = app.drillCancelSelection()
	if state.Drill.HasSelected {
		t.Fatal("selection should cancel")
	}
	state = app.drillPickSquare(from)
	state = app.drillPickSquare(to)
	if !state.Drill.Review || state.Drill.Stats.Exact != 1 {
		t.Fatalf("reading answer review = %+v", state.Drill)
	}
	state = app.drillReviewNext()
	if state.Drill.Index != 1 || state.Drill.Review {
		t.Fatalf("next drill = %+v", state.Drill)
	}
	// Cursor keyboard movement clamps to the board.
	state = app.drillMoveCursor(-20, 20)
	if state.Drill.Cursor != "a8" {
		t.Fatalf("cursor = %q, want a8", state.Drill.Cursor)
	}
	// Picking a square holding the opponent's piece warns.
	opponentSquare := ""
	for _, sq := range state.Drill.Board.Squares {
		if sq.Piece != "" && sq.Color != state.Drill.Board.Turn {
			opponentSquare = sq.Square
			break
		}
	}
	if opponentSquare == "" {
		t.Fatal("no opponent piece on board")
	}
	state = app.drillPickSquare(opponentSquare)
	if !strings.Contains(state.Drill.Message, "Pick a piece of the side to move") {
		t.Fatalf("message = %q", state.Drill.Message)
	}
}

func TestDrillTranscribePendingAndHint(t *testing.T) {
	app := newFakeApp(t, Options{})
	app.homeChoose("drill")
	state := app.drillSetupStart()
	if state.Drill.Kind != "transcribe" {
		t.Fatalf("kind = %q", state.Drill.Kind)
	}
	app.mu.Lock()
	answer := app.drill.drill.State().Current.SAN
	app.mu.Unlock()
	state = app.drillHint()
	if !strings.Contains(state.Drill.HintText, "The piece is a") || state.Drill.HintLevel != 1 {
		t.Fatalf("hint = %+v", state.Drill)
	}
	state = app.drillInput(answer)
	state = app.drillSubmit()
	if !state.Drill.Review || !strings.Contains(state.Drill.Message, "✓") {
		t.Fatalf("review = %+v", state.Drill)
	}
	if state.Drill.Target != answer {
		t.Fatalf("target = %q, want %q", state.Drill.Target, answer)
	}
}

func TestDrillCoordinateFullSetSummary(t *testing.T) {
	app := newFakeApp(t, Options{})
	app.homeChoose("drill")
	app.drillSetupSelectKind("coordinate")
	app.drillSetupSelectCount(5)
	state := app.drillSetupStart()
	for i := 0; i < 5; i++ {
		if state.Screen != ScreenDrill || state.Drill == nil || state.Drill.Index != i {
			t.Fatalf("drill %d state = %+v", i, state.Drill)
		}
		app.mu.Lock()
		target := app.drill.drill.State().Current.Target()
		app.mu.Unlock()
		app.drillInput(target)
		state = waitFor(t, app, "coordinate review", func(s State) bool {
			return s.Drill != nil && s.Drill.Review
		})
		if state.Drill.Stats.Exact != i+1 {
			t.Fatalf("exact after drill %d = %d", i, state.Drill.Stats.Exact)
		}
		state = app.drillReviewNext()
	}
	if state.Screen != ScreenDrillSummary || state.DrillSummary == nil {
		t.Fatalf("final state = %+v", state)
	}
	if state.DrillSummary.Total != 5 || state.DrillSummary.Exact != 5 || state.DrillSummary.ExactRate != 100 {
		t.Fatalf("summary = %+v", state.DrillSummary)
	}
	if state.DrillSummary.Classes == nil {
		t.Fatal("summary classes should be a non-nil empty slice")
	}
}

func TestDrillErrorReplayUnavailable(t *testing.T) {
	app := newFakeApp(t, Options{})
	state := app.homeChoose("drill")
	if state.DrillSetup.ErrorReplayAvailable {
		t.Fatal("fresh library has no errors to replay")
	}
	state = app.drillSetupSelectKind("error_replay")
	state = app.drillSetupStart()
	if state.Screen != ScreenDrillSetup || !strings.Contains(state.DrillSetup.Message, "No replayable errors") {
		t.Fatalf("message = %q screen=%q", state.DrillSetup.Message, state.Screen)
	}
}

func TestProgressAndThemePersistence(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "scribe.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	if err := st.SetSetting(config.ThemeSettingKey, "nord"); err != nil {
		t.Fatalf("SetSetting: %v", err)
	}
	_ = st.Close()
	app, err := New(Options{DBPath: dbPath, EnginePath: "missing-engine", Level: 4, Color: chess.White, Mode: ModeFreePlay})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(app.Close)
	if state := app.GetState(); state.ThemeID != "nord" {
		t.Fatalf("loaded theme = %q, want nord", state.ThemeID)
	}
	if _, ok := themes.Lookup("nord"); !ok {
		t.Fatal("nord theme missing from catalogue")
	}
	app.homeChoose("theme")
	state := app.themePreview("gruvbox")
	if state.Theme.Selected != "gruvbox" || state.ThemeID != "gruvbox" {
		t.Fatalf("preview = %+v theme=%q", state.Theme, state.ThemeID)
	}
	state = app.themeCancel()
	if state.Screen != ScreenHome || state.ThemeID != "nord" {
		t.Fatalf("cancel screen=%q theme=%q", state.Screen, state.ThemeID)
	}
	app.homeChoose("theme")
	app.themePreview("dracula")
	state = app.themeApply()
	if state.Screen != ScreenHome || state.ThemeID != "dracula" {
		t.Fatalf("apply screen=%q theme=%q", state.Screen, state.ThemeID)
	}
	app.mu.Lock()
	stored, err := app.st.Setting(config.ThemeSettingKey)
	app.mu.Unlock()
	if err != nil || stored != "dracula" {
		t.Fatalf("stored theme = %q err=%v", stored, err)
	}
	state = app.homeChoose("progress")
	if state.Screen != ScreenProgress || state.Progress == nil || len(state.Progress.Modes) != 2 {
		t.Fatalf("progress = %+v", state.Progress)
	}
	if state.Progress.Classes == nil || state.Progress.Modes == nil {
		t.Fatalf("progress slices must be non-nil for the frontend: %+v", state.Progress)
	}
}

func TestProgressAfterPlayedGame(t *testing.T) {
	app := newFakeApp(t, Options{}, "e7e5")
	enterGame(t, app, "free")
	app.gameSetBuffer("e4")
	app.gameSubmit()
	waitFor(t, app, "engine reply", func(s State) bool {
		return s.Game != nil && len(s.Game.History) == 2
	})
	app.gamePause()
	app.gamePauseAction("resign")
	app.gameConfirm(true)
	app.gameOverAction("home")
	state := app.GetState()
	if !strings.Contains(state.Home.Stats, "30d exact 100%") || !strings.Contains(state.Home.Stats, "1 game") {
		t.Fatalf("home stats = %q", state.Home.Stats)
	}
	state = app.homeChoose("progress")
	if state.Progress == nil || state.Progress.Exact.Value != "100%" || state.Progress.GamesCompleted != 1 {
		t.Fatalf("progress = %+v", state.Progress)
	}
	if len(state.Progress.Modes) != 2 || state.Progress.Modes[0].Games != 1 {
		t.Fatalf("modes = %+v", state.Progress.Modes)
	}
}

func TestCatalog(t *testing.T) {
	cat := Bootstrap()
	if len(cat.Themes) != 7 || len(cat.Levels) != 12 {
		t.Fatalf("catalog themes=%d levels=%d", len(cat.Themes), len(cat.Levels))
	}
	if cat.Themes[0].ID != "slate" || !cat.Themes[0].Default {
		t.Fatalf("first theme = %+v", cat.Themes[0])
	}
	for _, theme := range cat.Themes {
		if theme.Colors["background"] == "" || theme.Colors["boardLight"] == "" {
			t.Fatalf("theme %s missing colours", theme.ID)
		}
	}
	if len(cat.DrillCounts) != 4 || cat.DrillCounts[0] != 5 {
		t.Fatalf("drill counts = %+v", cat.DrillCounts)
	}
}

func TestNoticeOnInvalidFEN(t *testing.T) {
	app := newFakeApp(t, Options{FEN: "not a fen"})
	enterGameExpectNotice := app.homeChoose("free")
	if enterGameExpectNotice.Screen != ScreenSetup {
		t.Fatalf("screen = %q", enterGameExpectNotice.Screen)
	}
	state := app.setupStart()
	if state.Notice == nil || state.Notice.Title != "INVALID POSITION" || state.Screen != ScreenHome {
		t.Fatalf("state = %+v notice=%+v", state, state.Notice)
	}
	state = app.dismissNotice()
	if state.Notice != nil || state.Screen != ScreenHome {
		t.Fatalf("after dismiss = %+v", state)
	}
}
