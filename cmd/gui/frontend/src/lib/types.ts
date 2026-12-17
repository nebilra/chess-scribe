export interface ThemeDTO {
  id: string;
  name: string;
  default: boolean;
  colors: Record<string, string>;
}

export interface LevelDTO {
  level: number;
  blurb: string;
}

export interface Catalog {
  themes: ThemeDTO[];
  themeVars: Record<string, string>;
  levels: LevelDTO[];
  drillCounts: number[];
  appName: string;
  tagline: string;
}

export interface NoticeView {
  title: string;
  message: string;
}

export interface HomeView {
  stats: string;
  engineLine: string;
  engineReady: boolean;
  newPlayer: boolean;
  tip: string;
}

export interface SetupView {
  mode: string;
  modeLabel: string;
  level: number;
  levelBlurb: string;
  playerColor: string;
  engineReady: boolean;
  enginePath: string;
  message: string;
}

export interface SquareView {
  square: string;
  file: string;
  rank: number;
  piece: string;
  color: string;
  dark: boolean;
  lastMove: boolean;
  hint: boolean;
  mark: boolean;
  selected: boolean;
  check: boolean;
  overlay: string;
}

export interface BoardView {
  flipped: boolean;
  turn: string;
  inCheck: boolean;
  squares: SquareView[];
  capturedByWhite: string[];
  capturedByBlack: string[];
  material: number;
}

export interface MoveView {
  number: number;
  color: string;
  san: string;
  uci: string;
}

export interface StatsView {
  accepted: number;
  exact: number;
  errors: number;
  bestStreak: number;
  strikes: number;
  hints: number;
}

export interface PendingView {
  kind: string;
}

export interface PauseOption {
  action: string;
  label: string;
  enabled: boolean;
  danger: boolean;
}

export interface GameView {
  mode: string;
  modeLabel: string;
  level: number;
  playerColor: string;
  flipped: boolean;
  board: BoardView;
  history: MoveView[];
  input: string;
  message: string;
  messageStyle: string;
  hintText: string;
  engineText: string;
  thinking: boolean;
  strikes: number;
  maxStrikes: number;
  stats: StatsView;
  pending?: PendingView;
  paused: boolean;
  confirm: string;
  pauseOptions: PauseOption[];
  over: boolean;
  hintLevel: number;
  maxHints: number;
  playerTurn: boolean;
  canAct: boolean;
}

export interface GroupedMistake {
  typed: string;
  correct: string;
  note: string;
  count: number;
}

export interface ClassCount {
  label: string;
  count: number;
}

export interface ActionView {
  action: string;
  label: string;
  hint: string;
  primary: boolean;
  danger: boolean;
}

export interface GameOverView {
  mode: string;
  modeLabel: string;
  level: number;
  playerColor: string;
  flipped: boolean;
  board: BoardView;
  title: string;
  headline: string;
  result: string;
  subtitle: string;
  stats: StatsView;
  mistakes: GroupedMistake[];
  classes: ClassCount[];
  drillAvailable: boolean;
  nextLevel: number;
  coach: string;
  pgnPath: string;
  pgnErr: string;
  note: string;
  actions: ActionView[];
}

export interface SprintScoreView {
  score: number;
  exact: number;
  bestStreak: number;
  at: string;
}

export interface SprintIntroView {
  top: SprintScoreView[];
  durationSeconds: number;
}

export interface RunView {
  title: string;
  isDaily: boolean;
  board: BoardView;
  stage: string;
  remainingMs: number;
  deadlineUnixMs: number;
  running: boolean;
  score: number;
  streak: number;
  bestStreak: number;
  exact: number;
  misses: number;
  input: string;
  feedback: string;
  feedbackStyle: string;
  confirmQuit: boolean;
  inputLocked: boolean;
}

export interface SprintMissView {
  typed: string;
  correct: string;
}

export interface SprintResultView {
  score: number;
  exact: number;
  misses: number;
  bestStreak: number;
  durationSeconds: number;
  top: SprintScoreView[];
  newBest: boolean;
  saved: boolean;
  note: string;
  missesLog: SprintMissView[];
}

export interface DailyIntroView {
  dateLabel: string;
  completed?: SprintScoreView;
  streak: number;
  best: number;
  durationSeconds: number;
}

export interface DailySummaryView {
  streak: number;
  best: number;
  newBest: boolean;
}

export interface DailyResultView {
  dateLabel: string;
  score: number;
  exact: number;
  misses: number;
  bestStreak: number;
  summary: DailySummaryView;
  saved: boolean;
  note: string;
  missesLog: SprintMissView[];
}

export interface DrillKindView {
  kind: string;
  name: string;
  desc: string;
  available: boolean;
}

export interface DrillSetupView {
  kinds: DrillKindView[];
  counts: number[];
  selectedKind: string;
  selectedCount: number;
  errorReplayAvailable: boolean;
  message: string;
}

export interface DrillStatsView {
  exact: number;
  inexact: number;
  corrected: number;
  rejected: number;
  done: number;
}

export interface DrillView {
  kind: string;
  kindLabel: string;
  prompt: string;
  placeholder: string;
  index: number;
  total: number;
  board: BoardView;
  isReading: boolean;
  input: string;
  message: string;
  messageStyle: string;
  hintText: string;
  hintLevel: number;
  maxHints: number;
  review: boolean;
  target: string;
  pending: boolean;
  cursor: string;
  selected: string;
  hasSelected: boolean;
  stats: DrillStatsView;
}

export interface DrillSummaryView {
  total: number;
  exact: number;
  inexact: number;
  corrected: number;
  rejected: number;
  exactRate: number;
  medianMs: number;
  classes: ClassCount[];
}

export interface MetricView {
  value: string;
  trend: string;
  sample: string;
}

export interface ModeRowView {
  label: string;
  exact: string;
  games: number;
  errors: string;
  cleanSheets: number;
}

export interface ClassRowView {
  label: string;
  count: number;
  trend: string;
  note: string;
}

export interface ProgressView {
  exact: MetricView;
  errors: MetricView;
  drill: MetricView;
  gamesCompleted: number;
  cleanSheets: number;
  modes: ModeRowView[];
  classes: ClassRowView[];
}

export interface ThemeView {
  selected: string;
  original: string;
}

export interface State {
  rev: number;
  screen:
    | "home"
    | "setup"
    | "game"
    | "gameOver"
    | "sprintIntro"
    | "run"
    | "sprintResult"
    | "dailyIntro"
    | "dailyResult"
    | "drillSetup"
    | "drill"
    | "drillSummary"
    | "progress"
    | "theme";
  themeId: string;
  notice?: NoticeView;
  home?: HomeView;
  setup?: SetupView;
  game?: GameView;
  gameOver?: GameOverView;
  sprintIntro?: SprintIntroView;
  run?: RunView;
  sprintResult?: SprintResultView;
  dailyIntro?: DailyIntroView;
  dailyResult?: DailyResultView;
  drillSetup?: DrillSetupView;
  drill?: DrillView;
  drillSummary?: DrillSummaryView;
  progress?: ProgressView;
  theme?: ThemeView;
}
