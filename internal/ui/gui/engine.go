package gui

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/engine"
	"github.com/patrix/chess-scribe/internal/progress"
	"github.com/patrix/chess-scribe/internal/store"
	"github.com/patrix/chess-scribe/internal/ui/tui/themes"
)

const themeSettingKey = "theme"

// EngineClient is the subset of internal/engine.Engine the GUI needs. Tests
// can substitute a deterministic implementation.
type EngineClient interface {
	BestMove(*chess.Position) (*chess.Move, error)
	Close() error
}

type EngineFactory func(path string, level int) (EngineClient, error)

type Options struct {
	EnginePath    string
	DBPath        string
	PGNPath       string
	FEN           string
	Level         int
	Color         chess.Color
	Mode          string
	Theme         string
	Start         string
	EngineFactory EngineFactory
	Emit          func(State)
	Quit          func()
}

type gameSettings struct {
	Mode  string
	Level int
	Color chess.Color
}

type dailyIntroState struct {
	Date      time.Time
	DateLabel string
	Completed *SprintScoreView
	Streak    int
	Best      int
}

// App owns the database, the active screen, and any in-flight session.
type App struct {
	mu   sync.Mutex
	opts Options
	st   *store.Store

	screen        string
	themeID       string
	themeSelected string
	themeOriginal string
	rev           uint64
	closed        bool

	engineReady  bool
	enginePath   string
	settings     gameSettings
	setupMessage string
	notice       *NoticeView

	game     *gameSession
	gameOver *GameOverView

	sprintIntro  *SprintIntroView
	sprintTop    []SprintScoreView
	run          *runSession
	sprintResult *SprintResultView

	dailyIntro  *dailyIntroState
	dailyResult *DailyResultView

	drillSetup   *drillSetupState
	drill        *drillSession
	drillSummary *DrillSummaryView

	progress *ProgressView

	tokenSeq int
	bgWG     sync.WaitGroup
}

func defaultEngineFactory(path string, level int) (EngineClient, error) {
	return engine.New(path, level)
}

// New opens the local library and prepares the initial screen.
func New(opts Options) (*App, error) {
	if opts.EnginePath == "" {
		opts.EnginePath = engine.DefaultPath
	}
	if _, ok := engine.ProfileForLevel(opts.Level); !ok {
		opts.Level = engine.DefaultLevel
	}
	if opts.Color != chess.Black {
		opts.Color = chess.White
	}
	if opts.Mode != ModeScoreSheet {
		opts.Mode = ModeFreePlay
	}
	if opts.EngineFactory == nil {
		opts.EngineFactory = defaultEngineFactory
	}
	dbPath := opts.DBPath
	if dbPath == "" {
		var err error
		dbPath, err = store.DefaultPath()
		if err != nil {
			return nil, err
		}
	}
	st, err := store.Open(dbPath)
	if err != nil {
		return nil, err
	}
	a := &App{
		opts:       opts,
		st:         st,
		enginePath: opts.EnginePath,
		settings: gameSettings{
			Mode:  opts.Mode,
			Level: opts.Level,
			Color: opts.Color,
		},
	}
	if err := a.applyInitialThemeLocked(opts.Theme); err != nil {
		_ = st.Close()
		return nil, err
	}
	a.engineReady = engineAvailable(opts.EnginePath)
	a.screen = ScreenHome
	switch strings.ToLower(strings.TrimSpace(opts.Start)) {
	case "play":
		a.screen = ScreenSetup
	case "sprint":
		a.openSprintIntroLocked()
	case "daily":
		a.openDailyIntroLocked()
	case "drill":
		a.openDrillSetupLocked(false)
	case "progress":
		a.openProgressLocked()
	case "theme":
		a.openThemeLocked()
	}
	return a, nil
}

func (a *App) applyInitialThemeLocked(override string) error {
	name := strings.TrimSpace(override)
	if name == "" {
		stored, err := a.st.Setting(themeSettingKey)
		if err != nil {
			return err
		}
		name = stored
	}
	if name != "" {
		if item, ok := themes.Lookup(name); ok {
			a.themeID = item.ID
			return nil
		}
		if strings.TrimSpace(override) != "" {
			return fmt.Errorf("unknown theme %q", override)
		}
	}
	a.themeID = themes.Default().ID
	return nil
}

func engineAvailable(path string) bool {
	if path == "" {
		path = engine.DefaultPath
	}
	if strings.ContainsAny(path, `/\`) {
		info, err := os.Stat(path)
		return err == nil && !info.IsDir()
	}
	_, err := exec.LookPath(path)
	return err == nil
}

// Close abandons any active session, waits for background engine work, and
// closes the database.
func (a *App) Close() {
	a.mu.Lock()
	if a.closed {
		a.mu.Unlock()
		return
	}
	a.closed = true
	if gs := a.game; gs != nil {
		a.stopSettleLocked(&gs.settleGen, &gs.settleTimer)
		if gs.pending != nil {
			p := gs.pending
			gs.pending = nil
			_ = a.logAttemptLocked(gs, attempt{
				Typed:      p.typed,
				Result:     p.logYes,
				Declined:   true,
				Keystrokes: p.keystrokes,
				Backspaces: p.backspaces,
				MSFirstKey: p.msFirstKey,
				MSTotal:    p.msTotal,
				HintLevel:  p.hintLevel,
			})
		}
		if gs.sessionID != 0 {
			_ = a.st.EndGame(gs.sessionID, "abandoned", gs.strikes)
		}
		a.game = nil
		a.cleanupGame(gs)
	}
	if a.run != nil {
		a.stopRunLocked(a.run)
		a.run = nil
	}
	if ds := a.drill; ds != nil {
		a.stopSettleLocked(&ds.settleGen, &ds.settleTimer)
		if ds.sessionID != 0 {
			_ = a.st.EndSession(ds.sessionID, "")
		}
		a.drill = nil
	}
	a.mu.Unlock()
	a.bgWG.Wait()
	if a.st != nil {
		_ = a.st.Close()
	}
}

func (a *App) publish() State {
	a.mu.Lock()
	a.rev++
	snap := a.snapshotLocked(a.rev)
	emit := a.opts.Emit
	closed := a.closed
	a.mu.Unlock()
	if emit != nil && !closed {
		emit(snap)
	}
	return snap
}

func (a *App) stateNoEmit() State {
	a.mu.Lock()
	a.rev++
	snap := a.snapshotLocked(a.rev)
	a.mu.Unlock()
	return snap
}

// GetState returns the current view snapshot.
func (a *App) GetState() State {
	return a.stateNoEmit()
}

func (a *App) snapshotLocked(rev uint64) State {
	state := State{
		Rev:     rev,
		Screen:  a.screen,
		ThemeID: a.themeID,
		Notice:  a.notice,
	}
	switch a.screen {
	case ScreenHome:
		home := a.homeViewLocked()
		state.Home = &home
	case ScreenSetup:
		state.Setup = a.setupViewLocked()
	case ScreenGame:
		if a.game != nil {
			state.Game = a.gameViewLocked(a.game)
		}
	case ScreenGameOver:
		state.GameOver = a.gameOver
	case ScreenSprintIntro:
		state.SprintIntro = a.sprintIntro
	case ScreenRun:
		if a.run != nil {
			state.Run = a.runViewLocked(a.run)
		}
	case ScreenSprintResult:
		state.SprintResult = a.sprintResult
	case ScreenDailyIntro:
		if a.dailyIntro != nil {
			state.DailyIntro = &DailyIntroView{
				DateLabel:       a.dailyIntro.DateLabel,
				Completed:       a.dailyIntro.Completed,
				Streak:          a.dailyIntro.Streak,
				Best:            a.dailyIntro.Best,
				DurationSeconds: 60,
			}
		}
	case ScreenDailyResult:
		state.DailyResult = a.dailyResult
	case ScreenDrillSetup:
		if a.drillSetup != nil {
			state.DrillSetup = a.drillSetupViewLocked(a.drillSetup)
		}
	case ScreenDrill:
		if a.drill != nil {
			state.Drill = a.drillViewLocked(a.drill)
		}
	case ScreenDrillSummary:
		state.DrillSummary = a.drillSummary
	case ScreenProgress:
		state.Progress = a.progress
	case ScreenTheme:
		state.Theme = &ThemeView{Selected: a.themeSelected, Original: a.themeOriginal}
	}
	return state
}

func (a *App) homeViewLocked() HomeView {
	stats := ""
	newPlayer := true
	if p, err := a.st.Progress(time.Now()); err == nil {
		if p.Current.Accepted > 0 || p.Current.GamesCompleted > 0 || p.Current.DrillSessions > 0 {
			parts := make([]string, 0, 3)
			if p.Current.Accepted > 0 {
				parts = append(parts, fmt.Sprintf("30d exact %.0f%%", p.Current.ExactRate()*100))
			}
			if p.Current.GamesCompleted > 0 {
				parts = append(parts, fmt.Sprintf("%d %s", p.Current.GamesCompleted, plural(p.Current.GamesCompleted, "game", "games")))
			}
			if p.Current.DrillSessions > 0 {
				parts = append(parts, fmt.Sprintf("%d %s", p.Current.DrillSessions, plural(p.Current.DrillSessions, "drill", "drills")))
			}
			stats = strings.Join(parts, " · ")
			newPlayer = false
		}
	}
	if best, err := a.st.SprintBest(); err == nil && best > 0 {
		if stats != "" {
			stats += " · "
		}
		stats += fmt.Sprintf("sprint best %d", best)
		newPlayer = false
	}
	if streak, err := a.st.DailyStreak(time.Now().Format("2006-01-02")); err == nil && streak > 0 {
		if stats != "" {
			stats += " · "
		}
		stats += fmt.Sprintf("daily %dd streak", streak)
		newPlayer = false
	}
	if stats == "" {
		stats = "No games yet"
	}
	engineLine := fmt.Sprintf("Stockfish ready · next game level %d", a.settings.Level)
	if !a.engineReady {
		path := a.enginePath
		if path == "" {
			path = engine.DefaultPath
		}
		engineLine = "Stockfish missing at " + path + " — Free Play needs it."
	}
	return HomeView{
		Stats:       stats,
		EngineLine:  engineLine,
		EngineReady: a.engineReady,
		NewPlayer:   newPlayer,
		Tip:         tipFor(time.Now()),
	}
}

func (a *App) setupViewLocked() *SetupView {
	path := a.enginePath
	if path == "" {
		path = engine.DefaultPath
	}
	return &SetupView{
		Mode:        a.settings.Mode,
		ModeLabel:   modeLabel(a.settings.Mode),
		Level:       a.settings.Level,
		LevelBlurb:  levelBlurb(a.settings.Level),
		PlayerColor: colorWord(a.settings.Color),
		EngineReady: a.engineReady,
		EnginePath:  path,
		Message:     a.setupMessage,
	}
}

// HomeChoose navigates from the home menu.
func (a *App) HomeChoose(choice string) State {
	quit := false
	a.mu.Lock()
	switch strings.ToLower(strings.TrimSpace(choice)) {
	case "free", "free-play", "freeplay":
		a.settings.Mode = ModeFreePlay
		a.setupMessage = ""
		a.screen = ScreenSetup
	case "score-sheet", "score_sheet", "sheet", "strict":
		a.settings.Mode = ModeScoreSheet
		a.setupMessage = ""
		a.screen = ScreenSetup
	case "sprint":
		a.openSprintIntroLocked()
	case "daily":
		a.openDailyIntroLocked()
	case "drill":
		a.openDrillSetupLocked(false)
	case "progress":
		a.openProgressLocked()
	case "theme":
		a.openThemeLocked()
	case "quit":
		quit = true
	}
	snap := a.stateUnlockedForReturn()
	a.mu.Unlock()
	if quit && a.opts.Quit != nil {
		a.opts.Quit()
	}
	if quit {
		return snap
	}
	return a.publish()
}

func (a *App) stateUnlockedForReturn() State {
	a.rev++
	return a.snapshotLocked(a.rev)
}

// GoHome returns to the home screen, abandoning any active session.
func (a *App) GoHome() State {
	a.mu.Lock()
	a.goHomeLocked()
	a.mu.Unlock()
	return a.publish()
}

func (a *App) goHomeLocked() {
	if gs := a.game; gs != nil {
		a.stopSettleLocked(&gs.settleGen, &gs.settleTimer)
		if gs.pending != nil {
			p := gs.pending
			gs.pending = nil
			_ = a.logAttemptLocked(gs, attempt{
				Typed:      p.typed,
				Result:     p.logYes,
				Declined:   true,
				Keystrokes: p.keystrokes,
				Backspaces: p.backspaces,
				MSFirstKey: p.msFirstKey,
				MSTotal:    p.msTotal,
				HintLevel:  p.hintLevel,
			})
		}
		if gs.sessionID != 0 {
			_ = a.st.EndGame(gs.sessionID, "abandoned", gs.strikes)
		}
		a.game = nil
		a.cleanupGame(gs)
	}
	if a.run != nil {
		a.stopRunLocked(a.run)
		a.run = nil
	}
	if ds := a.drill; ds != nil {
		a.stopSettleLocked(&ds.settleGen, &ds.settleTimer)
		if ds.sessionID != 0 {
			_ = a.st.EndSession(ds.sessionID, "")
		}
		a.drill = nil
	}
	a.gameOver = nil
	a.sprintResult = nil
	a.dailyResult = nil
	a.drillSummary = nil
	a.progress = nil
	a.drillSetup = nil
	a.dailyIntro = nil
	a.sprintIntro = nil
	a.notice = nil
	a.screen = ScreenHome
}

// SetupSetLevel updates the level on the setup card.
func (a *App) SetupSetLevel(level int) State {
	if level < engine.LevelMin {
		level = engine.LevelMin
	}
	if level > engine.LevelMax {
		level = engine.LevelMax
	}
	a.mu.Lock()
	a.settings.Level = level
	a.setupMessage = ""
	a.mu.Unlock()
	return a.publish()
}

// SetupAdjustLevel moves the level by delta within 1-12.
func (a *App) SetupAdjustLevel(delta int) State {
	a.mu.Lock()
	level := a.settings.Level + delta
	if level < engine.LevelMin {
		level = engine.LevelMin
	}
	if level > engine.LevelMax {
		level = engine.LevelMax
	}
	a.settings.Level = level
	a.setupMessage = ""
	a.mu.Unlock()
	return a.publish()
}

// SetupSetColor switches the player's colour.
func (a *App) SetupSetColor(color string) State {
	a.mu.Lock()
	if strings.ToLower(strings.TrimSpace(color)) == "black" {
		a.settings.Color = chess.Black
	} else {
		a.settings.Color = chess.White
	}
	a.setupMessage = ""
	a.mu.Unlock()
	return a.publish()
}

// SetupSetMode switches between Free Play and Score Sheet.
func (a *App) SetupSetMode(mode string) State {
	a.mu.Lock()
	if mode == ModeScoreSheet {
		a.settings.Mode = ModeScoreSheet
	} else {
		a.settings.Mode = ModeFreePlay
	}
	a.setupMessage = ""
	a.mu.Unlock()
	return a.publish()
}

// DismissNotice closes a notice and lands on home.
func (a *App) DismissNotice() State {
	a.mu.Lock()
	a.notice = nil
	a.screen = ScreenHome
	a.mu.Unlock()
	return a.publish()
}

func (a *App) openSprintIntroLocked() {
	top, _ := a.sprintTopLocked()
	a.sprintTop = top
	a.sprintIntro = &SprintIntroView{Top: top, DurationSeconds: 60}
	a.screen = ScreenSprintIntro
}

func (a *App) sprintTopLocked() ([]SprintScoreView, error) {
	runs, err := a.st.SprintTop(5)
	top := make([]SprintScoreView, 0)
	if err != nil {
		return top, err
	}
	for _, run := range runs {
		top = append(top, SprintScoreView{
			Score:      run.Score,
			Exact:      run.Exact,
			BestStreak: run.BestStreak,
			At:         run.StartedAt.Format(time.RFC3339),
		})
	}
	return top, nil
}

func (a *App) openDailyIntroLocked() {
	now := time.Now()
	date := now.Format("2006-01-02")
	completed, err := a.st.DailyRun(date)
	if err != nil {
		a.notice = &NoticeView{Title: "DAILY UNAVAILABLE", Message: err.Error()}
		a.screen = ScreenHome
		return
	}
	streak, err := a.st.DailyStreak(date)
	if err != nil {
		a.notice = &NoticeView{Title: "DAILY UNAVAILABLE", Message: err.Error()}
		a.screen = ScreenHome
		return
	}
	best, err := a.st.DailyBest()
	if err != nil {
		a.notice = &NoticeView{Title: "DAILY UNAVAILABLE", Message: err.Error()}
		a.screen = ScreenHome
		return
	}
	state := &dailyIntroState{
		Date:      now,
		DateLabel: now.Format("Mon 2 Jan"),
		Streak:    streak,
		Best:      best,
	}
	if completed != nil {
		state.Completed = &SprintScoreView{
			Score:      completed.Score,
			Exact:      completed.Exact,
			BestStreak: completed.BestStreak,
			At:         completed.StartedAt.Format(time.RFC3339),
		}
	}
	a.dailyIntro = state
	a.screen = ScreenDailyIntro
}

func (a *App) openProgressLocked() {
	stats, err := a.st.Progress(time.Now())
	if err != nil {
		a.notice = &NoticeView{Title: "PROGRESS UNAVAILABLE", Message: err.Error()}
		a.screen = ScreenHome
		return
	}
	report := progress.Build(stats)
	view := &ProgressView{
		Exact:          MetricView{Value: report.Exact.Value, Trend: report.Exact.Trend, Sample: report.Exact.Sample},
		Errors:         MetricView{Value: report.Errors.Value, Trend: report.Errors.Trend, Sample: report.Errors.Sample},
		Drill:          MetricView{Value: report.Drill.Value, Trend: report.Drill.Trend, Sample: report.Drill.Sample},
		GamesCompleted: report.GamesCompleted,
		CleanSheets:    report.CleanSheets,
		Modes:          make([]ModeRowView, 0, len(report.Modes)),
		Classes:        make([]ClassRowView, 0, len(report.Classes)),
	}
	for _, row := range report.Modes {
		view.Modes = append(view.Modes, ModeRowView{
			Label:       row.Label,
			Exact:       row.Exact,
			Games:       row.Games,
			Errors:      row.Errors,
			CleanSheets: row.CleanSheets,
		})
	}
	for _, row := range report.Classes {
		view.Classes = append(view.Classes, ClassRowView{
			Label: row.Label,
			Count: row.Count,
			Trend: row.Trend,
			Note:  row.Note,
		})
	}
	a.progress = view
	a.screen = ScreenProgress
}

func (a *App) openThemeLocked() {
	if a.themeID == "" {
		a.themeID = themes.Default().ID
	}
	a.themeOriginal = a.themeID
	a.themeSelected = a.themeID
	a.screen = ScreenTheme
}

// ThemePreview applies a theme live without saving it.
func (a *App) ThemePreview(id string) State {
	a.mu.Lock()
	if a.screen == ScreenTheme {
		if item, ok := themes.Lookup(id); ok {
			a.themeSelected = item.ID
			a.themeID = item.ID
		}
	}
	a.mu.Unlock()
	return a.publish()
}

// ThemeApply saves the selected theme and returns home.
func (a *App) ThemeApply() State {
	notice := (*NoticeView)(nil)
	a.mu.Lock()
	if a.themeSelected == "" {
		a.themeSelected = a.themeID
	}
	if a.themeSelected != a.themeOriginal {
		if err := a.st.SetSetting(themeSettingKey, a.themeSelected); err != nil {
			notice = &NoticeView{Title: "THEME NOT SAVED", Message: err.Error()}
		}
	}
	a.themeOriginal = a.themeSelected
	a.themeID = a.themeSelected
	a.screen = ScreenHome
	a.notice = notice
	a.mu.Unlock()
	return a.publish()
}

// ThemeCancel restores the original theme and returns home.
func (a *App) ThemeCancel() State {
	a.mu.Lock()
	if a.themeOriginal != "" {
		a.themeID = a.themeOriginal
		a.themeSelected = a.themeOriginal
	}
	a.screen = ScreenHome
	a.mu.Unlock()
	return a.publish()
}

// requestQuit invokes the host quit callback when configured.
func (a *App) requestQuit() {
	if a.opts.Quit != nil {
		a.opts.Quit()
	}
}
