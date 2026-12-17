// Package gui is the desktop application core. It mirrors the TUI's session
// state and rules while exposing serialisable view snapshots instead of
// terminal frames. Chess, notation, engine, drill, sprint, and storage logic
// all live in the shared internal packages.
package gui

import "time"

const (
	ModeFreePlay   = "free"
	ModeScoreSheet = "score-sheet"
)

func modeLabel(mode string) string {
	if mode == ModeScoreSheet {
		return "Score Sheet"
	}
	return "Free Play"
}

func modeVariant(mode string) string {
	if mode == ModeScoreSheet {
		return "score-sheet"
	}
	return "free"
}

const (
	ScreenHome         = "home"
	ScreenSetup        = "setup"
	ScreenGame         = "game"
	ScreenGameOver     = "gameOver"
	ScreenSprintIntro  = "sprintIntro"
	ScreenRun          = "run"
	ScreenSprintResult = "sprintResult"
	ScreenDailyIntro   = "dailyIntro"
	ScreenDailyResult  = "dailyResult"
	ScreenDrillSetup   = "drillSetup"
	ScreenDrill        = "drill"
	ScreenDrillSummary = "drillSummary"
	ScreenProgress     = "progress"
	ScreenTheme        = "theme"
)

// State is the complete view snapshot for the current screen.
type State struct {
	Rev          uint64            `json:"rev"`
	Screen       string            `json:"screen"`
	ThemeID      string            `json:"themeId"`
	Notice       *NoticeView       `json:"notice,omitempty"`
	Home         *HomeView         `json:"home,omitempty"`
	Setup        *SetupView        `json:"setup,omitempty"`
	Game         *GameView         `json:"game,omitempty"`
	GameOver     *GameOverView     `json:"gameOver,omitempty"`
	SprintIntro  *SprintIntroView  `json:"sprintIntro,omitempty"`
	Run          *RunView          `json:"run,omitempty"`
	SprintResult *SprintResultView `json:"sprintResult,omitempty"`
	DailyIntro   *DailyIntroView   `json:"dailyIntro,omitempty"`
	DailyResult  *DailyResultView  `json:"dailyResult,omitempty"`
	DrillSetup   *DrillSetupView   `json:"drillSetup,omitempty"`
	Drill        *DrillView        `json:"drill,omitempty"`
	DrillSummary *DrillSummaryView `json:"drillSummary,omitempty"`
	Progress     *ProgressView     `json:"progress,omitempty"`
	Theme        *ThemeView        `json:"theme,omitempty"`
}

type NoticeView struct {
	Title   string `json:"title"`
	Message string `json:"message"`
}

type HomeView struct {
	Stats       string `json:"stats"`
	EngineLine  string `json:"engineLine"`
	EngineReady bool   `json:"engineReady"`
	NewPlayer   bool   `json:"newPlayer"`
	Tip         string `json:"tip"`
}

type SetupView struct {
	Mode        string `json:"mode"`
	ModeLabel   string `json:"modeLabel"`
	Level       int    `json:"level"`
	LevelBlurb  string `json:"levelBlurb"`
	PlayerColor string `json:"playerColor"`
	EngineReady bool   `json:"engineReady"`
	EnginePath  string `json:"enginePath"`
	Message     string `json:"message"`
}

type SquareView struct {
	Square   string `json:"square"`
	File     string `json:"file"`
	Rank     int    `json:"rank"`
	Piece    string `json:"piece"`
	Color    string `json:"color"`
	Dark     bool   `json:"dark"`
	LastMove bool   `json:"lastMove"`
	Hint     bool   `json:"hint"`
	Mark     bool   `json:"mark"`
	Selected bool   `json:"selected"`
	Check    bool   `json:"check"`
}

type BoardView struct {
	FEN             string       `json:"fen"`
	Flipped         bool         `json:"flipped"`
	Turn            string       `json:"turn"`
	InCheck         bool         `json:"inCheck"`
	Squares         []SquareView `json:"squares"`
	CapturedByWhite []string     `json:"capturedByWhite"`
	CapturedByBlack []string     `json:"capturedByBlack"`
	Material        int          `json:"material"`
	MaterialLabel   string       `json:"materialLabel"`
}

type MoveView struct {
	Number int    `json:"number"`
	Color  string `json:"color"`
	SAN    string `json:"san"`
	UCI    string `json:"uci"`
}

type StatsView struct {
	Accepted   int `json:"accepted"`
	Exact      int `json:"exact"`
	Errors     int `json:"errors"`
	BestStreak int `json:"bestStreak"`
	Strikes    int `json:"strikes"`
	Hints      int `json:"hints"`
}

type PendingView struct {
	Kind string `json:"kind"` // corrected or ambiguous
}

type PauseOption struct {
	Action  string `json:"action"`
	Label   string `json:"label"`
	Enabled bool   `json:"enabled"`
	Danger  bool   `json:"danger"`
}

type GameView struct {
	Mode         string        `json:"mode"`
	ModeLabel    string        `json:"modeLabel"`
	Level        int           `json:"level"`
	PlayerColor  string        `json:"playerColor"`
	Flipped      bool          `json:"flipped"`
	Board        BoardView     `json:"board"`
	History      []MoveView    `json:"history"`
	Input        string        `json:"input"`
	Message      string        `json:"message"`
	MessageStyle string        `json:"messageStyle"`
	HintText     string        `json:"hintText"`
	EngineText   string        `json:"engineText"`
	Thinking     bool          `json:"thinking"`
	Strikes      int           `json:"strikes"`
	MaxStrikes   int           `json:"maxStrikes"`
	Stats        StatsView     `json:"stats"`
	Pending      *PendingView  `json:"pending,omitempty"`
	Paused       bool          `json:"paused"`
	Confirm      string        `json:"confirm"`
	PauseOptions []PauseOption `json:"pauseOptions"`
	Over         bool          `json:"over"`
	HintLevel    int           `json:"hintLevel"`
	MaxHints     int           `json:"maxHints"`
	PlayerTurn   bool          `json:"playerTurn"`
	CanAct       bool          `json:"canAct"`
}

type GroupedMistake struct {
	Typed   string `json:"typed"`
	Correct string `json:"correct"`
	Note    string `json:"note"`
	Count   int    `json:"count"`
}

type ClassCount struct {
	Label string `json:"label"`
	Count int    `json:"count"`
}

type ActionView struct {
	Action  string `json:"action"`
	Label   string `json:"label"`
	Hint    string `json:"hint"`
	Primary bool   `json:"primary"`
	Danger  bool   `json:"danger"`
}

type GameOverView struct {
	Mode           string           `json:"mode"`
	ModeLabel      string           `json:"modeLabel"`
	Level          int              `json:"level"`
	PlayerColor    string           `json:"playerColor"`
	Flipped        bool             `json:"flipped"`
	Board          BoardView        `json:"board"`
	Title          string           `json:"title"`
	Headline       string           `json:"headline"`
	Result         string           `json:"result"`
	Subtitle       string           `json:"subtitle"`
	Stats          StatsView        `json:"stats"`
	Mistakes       []GroupedMistake `json:"mistakes"`
	Classes        []ClassCount     `json:"classes"`
	DrillAvailable bool             `json:"drillAvailable"`
	NextLevel      int              `json:"nextLevel"`
	Coach          string           `json:"coach"`
	PGNPath        string           `json:"pgnPath"`
	PGNErr         string           `json:"pgnErr"`
	Note           string           `json:"note"`
	Actions        []ActionView     `json:"actions"`
}

type SprintScoreView struct {
	Score      int    `json:"score"`
	Exact      int    `json:"exact"`
	BestStreak int    `json:"bestStreak"`
	At         string `json:"at"`
}

type SprintIntroView struct {
	Top             []SprintScoreView `json:"top"`
	DurationSeconds int               `json:"durationSeconds"`
}

type RunView struct {
	Title          string    `json:"title"`
	IsDaily        bool      `json:"isDaily"`
	Board          BoardView `json:"board"`
	Stage          string    `json:"stage"`
	RemainingMS    int       `json:"remainingMs"`
	DeadlineUnixMS int64     `json:"deadlineUnixMs"`
	Running        bool      `json:"running"`
	Score          int       `json:"score"`
	Streak         int       `json:"streak"`
	BestStreak     int       `json:"bestStreak"`
	Exact          int       `json:"exact"`
	Misses         int       `json:"misses"`
	Input          string    `json:"input"`
	Feedback       string    `json:"feedback"`
	FeedbackStyle  string    `json:"feedbackStyle"`
	ConfirmQuit    bool      `json:"confirmQuit"`
	InputLocked    bool      `json:"inputLocked"`
}

type SprintMissView struct {
	Typed   string `json:"typed"`
	Correct string `json:"correct"`
}

type SprintResultView struct {
	Score           int               `json:"score"`
	Exact           int               `json:"exact"`
	Misses          int               `json:"misses"`
	BestStreak      int               `json:"bestStreak"`
	DurationSeconds int               `json:"durationSeconds"`
	Top             []SprintScoreView `json:"top"`
	NewBest         bool              `json:"newBest"`
	Saved           bool              `json:"saved"`
	Note            string            `json:"note"`
	MissesLog       []SprintMissView  `json:"missesLog"`
}

type DailyIntroView struct {
	DateLabel       string           `json:"dateLabel"`
	Completed       *SprintScoreView `json:"completed,omitempty"`
	Streak          int              `json:"streak"`
	Best            int              `json:"best"`
	DurationSeconds int              `json:"durationSeconds"`
}

type DailySummaryView struct {
	Streak  int  `json:"streak"`
	Best    int  `json:"best"`
	NewBest bool `json:"newBest"`
}

type DailyResultView struct {
	DateLabel  string           `json:"dateLabel"`
	Score      int              `json:"score"`
	Exact      int              `json:"exact"`
	Misses     int              `json:"misses"`
	BestStreak int              `json:"bestStreak"`
	Summary    DailySummaryView `json:"summary"`
	Saved      bool             `json:"saved"`
	Note       string           `json:"note"`
	MissesLog  []SprintMissView `json:"missesLog"`
}

type DrillKindView struct {
	Kind      string `json:"kind"`
	Name      string `json:"name"`
	Desc      string `json:"desc"`
	Available bool   `json:"available"`
}

type DrillSetupView struct {
	Kinds                []DrillKindView `json:"kinds"`
	Counts               []int           `json:"counts"`
	SelectedKind         string          `json:"selectedKind"`
	SelectedCount        int             `json:"selectedCount"`
	ErrorReplayAvailable bool            `json:"errorReplayAvailable"`
	Message              string          `json:"message"`
}

type DrillStatsView struct {
	Exact     int `json:"exact"`
	Inexact   int `json:"inexact"`
	Corrected int `json:"corrected"`
	Rejected  int `json:"rejected"`
	Done      int `json:"done"`
}

type DrillView struct {
	Kind         string         `json:"kind"`
	KindLabel    string         `json:"kindLabel"`
	Prompt       string         `json:"prompt"`
	Placeholder  string         `json:"placeholder"`
	Index        int            `json:"index"`
	Total        int            `json:"total"`
	Board        BoardView      `json:"board"`
	IsReading    bool           `json:"isReading"`
	Input        string         `json:"input"`
	Message      string         `json:"message"`
	MessageStyle string         `json:"messageStyle"`
	HintText     string         `json:"hintText"`
	HintLevel    int            `json:"hintLevel"`
	MaxHints     int            `json:"maxHints"`
	Review       bool           `json:"review"`
	Target       string         `json:"target"`
	Pending      bool           `json:"pending"`
	Cursor       string         `json:"cursor"`
	Selected     string         `json:"selected"`
	HasSelected  bool           `json:"hasSelected"`
	Stats        DrillStatsView `json:"stats"`
}

type DrillSummaryView struct {
	Total     int          `json:"total"`
	Exact     int          `json:"exact"`
	Inexact   int          `json:"inexact"`
	Corrected int          `json:"corrected"`
	Rejected  int          `json:"rejected"`
	ExactRate int          `json:"exactRate"`
	MedianMS  int          `json:"medianMs"`
	Classes   []ClassCount `json:"classes"`
}

type MetricView struct {
	Value  string `json:"value"`
	Trend  string `json:"trend"`
	Sample string `json:"sample"`
}

type ModeRowView struct {
	Label       string `json:"label"`
	Exact       string `json:"exact"`
	Games       int    `json:"games"`
	Errors      string `json:"errors"`
	CleanSheets int    `json:"cleanSheets"`
}

type ClassRowView struct {
	Label string `json:"label"`
	Count int    `json:"count"`
	Trend string `json:"trend"`
	Note  string `json:"note"`
}

type ProgressView struct {
	Exact          MetricView     `json:"exact"`
	Errors         MetricView     `json:"errors"`
	Drill          MetricView     `json:"drill"`
	GamesCompleted int            `json:"gamesCompleted"`
	CleanSheets    int            `json:"cleanSheets"`
	Modes          []ModeRowView  `json:"modes"`
	Classes        []ClassRowView `json:"classes"`
}

type ThemeView struct {
	Selected string `json:"selected"`
	Original string `json:"original"`
}

type ThemeDTO struct {
	ID      string            `json:"id"`
	Name    string            `json:"name"`
	Default bool              `json:"default"`
	Colors  map[string]string `json:"colors"`
}

type LevelDTO struct {
	Level int    `json:"level"`
	Blurb string `json:"blurb"`
}

type Catalog struct {
	Themes      []ThemeDTO `json:"themes"`
	Levels      []LevelDTO `json:"levels"`
	DrillCounts []int      `json:"drillCounts"`
	AppName     string     `json:"appName"`
	Tagline     string     `json:"tagline"`
}

var notationTips = []string{
	"Nbd2 names the file when both knights can reach d2.",
	"A capture writes the origin file: exd5, never ed5.",
	"Castling uses the letter O: O-O and O-O-O.",
	"Promotion takes an equals sign: e8=Q, never e8Q.",
	"Check is + and mate is #; neither changes the move.",
	"! and ? are commentary, not part of the notation.",
}

func tipFor(t time.Time) string {
	return notationTips[t.YearDay()%len(notationTips)]
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func colorName(color string) string {
	if color == "black" {
		return "Black"
	}
	return "White"
}

func levelBlurb(level int) string {
	switch {
	case level <= 1:
		return "first steps"
	case level == 2:
		return "just learning"
	case level == 3:
		return "casual"
	case level == 4:
		return "club beginner"
	case level == 5:
		return "improving"
	case level == 6:
		return "steady club player"
	case level == 7:
		return "strong club player"
	case level == 8:
		return "tournament player"
	case level == 9:
		return "expert · about 1800"
	case level == 10:
		return "master · about 1900"
	case level == 11:
		return "strong master · 1950"
	default:
		return "maximum · 2000"
	}
}
