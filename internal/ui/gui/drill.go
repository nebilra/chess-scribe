package gui

import (
	"math"
	"math/rand"
	"sort"
	"strings"
	"time"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/complete"
	"github.com/patrix/chess-scribe/internal/drill"
	"github.com/patrix/chess-scribe/internal/game"
	"github.com/patrix/chess-scribe/internal/hint"
	"github.com/patrix/chess-scribe/internal/progress"
	"github.com/patrix/chess-scribe/internal/san"
	"github.com/patrix/chess-scribe/internal/store"
)

var drillKinds = []struct {
	kind drill.Kind
	name string
	desc string
}{
	{drill.Transcribe, "Transcribe", "write the highlighted move"},
	{drill.Ambiguity, "Ambiguity", "choose the disambiguator"},
	{drill.Coordinate, "Coordinate", "name the highlighted square"},
	{drill.Reading, "Reading", "read SAN, play the move"},
	{drill.ErrorReplay, "Error replay", "retry your own mistakes"},
}

var drillCounts = []int{5, 10, 20, 30}

type drillSetupState struct {
	kind      string
	count     int
	available bool
	replays   []store.Replay
	message   string
}

type drillCorrection struct {
	raw       string
	result    san.Result
	ms        int
	hintLevel int
}

type drillAttemptInternal struct {
	Ply          int
	FEN          string
	Typed        string
	Normalized   string
	ResolvedUCI  string
	CanonicalSAN string
	Outcome      san.Outcome
	Class        san.ErrorClass
	MS           int
	HintLevel    int
}

type drillStatsInternal struct {
	exact     int
	inexact   int
	corrected int
	rejected  int
	done      int
}

func (s *drillStatsInternal) add(outcome san.Outcome) {
	switch outcome {
	case san.Exact:
		s.exact++
	case san.Inexact:
		s.inexact++
	case san.Corrected:
		s.corrected++
	default:
		s.rejected++
	}
	s.done++
}

type drillSession struct {
	token     int
	drills    []drill.Drill
	index     int
	current   drill.Drill
	game      *game.Game
	sessionID int64
	attempts  []drillAttemptInternal

	buffer       string
	message      string
	messageStyle string
	hintText     string
	hintLevel    int
	review       bool
	pending      *drillCorrection
	stats        drillStatsInternal

	cursor      chess.Square
	selected    chess.Square
	hasSelected bool

	drillStart  time.Time
	settleTimer *time.Timer
	settleGen   int
	closed      bool
	finishDone  bool
}

func (a *App) openDrillSetupLocked(preselectErrorReplay bool) {
	replays, err := a.st.RecentErrors(50)
	if err != nil {
		a.notice = &NoticeView{Title: "DRILLS UNAVAILABLE", Message: err.Error()}
		a.screen = ScreenHome
		return
	}
	kind := string(drill.Transcribe)
	if preselectErrorReplay && len(replays) > 0 {
		kind = string(drill.ErrorReplay)
	}
	a.drillSetup = &drillSetupState{
		kind:      kind,
		count:     10,
		available: len(replays) > 0,
		replays:   replays,
	}
	a.drillSummary = nil
	a.notice = nil
	a.screen = ScreenDrillSetup
}

func (a *App) drillSetupViewLocked(ds *drillSetupState) *DrillSetupView {
	kinds := make([]DrillKindView, 0, len(drillKinds))
	for _, item := range drillKinds {
		kinds = append(kinds, DrillKindView{
			Kind:      string(item.kind),
			Name:      item.name,
			Desc:      item.desc,
			Available: item.kind != drill.ErrorReplay || ds.available,
		})
	}
	return &DrillSetupView{
		Kinds:                kinds,
		Counts:               append([]int(nil), drillCounts...),
		SelectedKind:         ds.kind,
		SelectedCount:        ds.count,
		ErrorReplayAvailable: ds.available,
		Message:              ds.message,
	}
}

// DrillSetupSelectKind chooses a drill type.
func (a *App) DrillSetupSelectKind(kind string) State {
	a.mu.Lock()
	if ds := a.drillSetup; ds != nil && a.screen == ScreenDrillSetup {
		selected, ok := drill.ParseKind(kind)
		if ok {
			ds.kind = string(selected)
			ds.message = ""
		}
	}
	a.mu.Unlock()
	return a.publish()
}

// DrillSetupSelectCount chooses the number of drills.
func (a *App) DrillSetupSelectCount(count int) State {
	a.mu.Lock()
	if ds := a.drillSetup; ds != nil && a.screen == ScreenDrillSetup {
		for _, allowed := range drillCounts {
			if count == allowed {
				ds.count = count
				ds.message = ""
				break
			}
		}
	}
	a.mu.Unlock()
	return a.publish()
}

// DrillSetupStart generates the set and opens the first drill.
func (a *App) DrillSetupStart() State {
	a.mu.Lock()
	ds := a.drillSetup
	if ds == nil || a.screen != ScreenDrillSetup {
		a.mu.Unlock()
		return a.publish()
	}
	if ds.kind == string(drill.ErrorReplay) && !ds.available {
		ds.message = "No replayable errors yet. Play a game first."
		a.mu.Unlock()
		return a.publish()
	}
	var errorCases []drill.ErrorCase
	if ds.kind == string(drill.ErrorReplay) {
		for _, replay := range ds.replays {
			errorCases = append(errorCases, drill.ErrorCase{FEN: replay.FEN, UCI: replay.UCI, SAN: replay.SAN})
		}
	}
	kind, ok := drill.ParseKind(ds.kind)
	if !ok {
		kind = drill.Transcribe
	}
	list, err := drill.Generate(kind, rand.New(rand.NewSource(time.Now().UnixNano())), ds.count, errorCases)
	if err != nil {
		a.notice = &NoticeView{Title: "DRILLS UNAVAILABLE", Message: err.Error()}
		a.drillSetup = nil
		a.screen = ScreenHome
		a.mu.Unlock()
		return a.publish()
	}
	if len(list) == 0 {
		a.notice = &NoticeView{Title: "NO DRILLS", Message: "No drills were generated."}
		a.drillSetup = nil
		a.screen = ScreenHome
		a.mu.Unlock()
		return a.publish()
	}
	sessionID, err := a.st.StartSession(store.Session{
		Mode:      "drill",
		DrillType: string(kind),
		StartFEN:  list[0].FEN,
	})
	if err != nil {
		a.notice = &NoticeView{Title: "DRILLS UNAVAILABLE", Message: err.Error()}
		a.drillSetup = nil
		a.screen = ScreenHome
		a.mu.Unlock()
		return a.publish()
	}
	session := &drillSession{
		token:        a.nextTokenLocked(),
		drills:       list,
		sessionID:    sessionID,
		messageStyle: "none",
		cursor:       chess.NoSquare,
		selected:     chess.NoSquare,
	}
	if err := a.loadDrillLocked(session); err != nil {
		_ = a.st.EndSession(sessionID, "")
		a.notice = &NoticeView{Title: "DRILLS UNAVAILABLE", Message: err.Error()}
		a.drillSetup = nil
		a.screen = ScreenHome
		a.mu.Unlock()
		return a.publish()
	}
	a.drill = session
	a.drillSetup = nil
	a.notice = nil
	a.screen = ScreenDrill
	a.mu.Unlock()
	return a.publish()
}

func (a *App) loadDrillLocked(ds *drillSession) error {
	ds.current = ds.drills[ds.index]
	nextGame, err := game.New(ds.current.FEN)
	if err != nil {
		return err
	}
	ds.game = nextGame
	ds.buffer = ""
	ds.message = ""
	ds.messageStyle = "none"
	ds.hintText = ""
	ds.hintLevel = 0
	ds.pending = nil
	ds.review = false
	ds.cursor = chess.NoSquare
	ds.selected = chess.NoSquare
	ds.hasSelected = false
	if ds.current.Kind == drill.Reading {
		ds.cursor = drillCursor(nextGame)
	}
	ds.drillStart = time.Now()
	a.stopSettleLocked(&ds.settleGen, &ds.settleTimer)
	return nil
}

func drillCursor(g *game.Game) chess.Square {
	if g != nil {
		pos := g.Position()
		for rank := chess.Rank1; rank <= chess.Rank8; rank++ {
			for file := chess.FileA; file <= chess.FileH; file++ {
				square := chess.NewSquare(file, rank)
				piece := pos.Board().Piece(square)
				if piece.Type() != chess.NoPieceType && piece.Color() == pos.Turn() {
					return square
				}
			}
		}
	}
	return chess.A1
}

func drillReady(d drill.Drill, g *game.Game, buffer string) bool {
	text := strings.TrimSpace(buffer)
	if text == "" {
		return false
	}
	if d.Kind == drill.Coordinate {
		return len(text) >= 2
	}
	if g == nil {
		return false
	}
	return complete.Analyze(g.Position(), buffer).Status == complete.Complete
}

func drillPlaceholder(d drill.Drill) string {
	switch d.Kind {
	case drill.Coordinate:
		return "Type a square."
	case drill.Reading:
		return "Pick the piece, then its destination."
	default:
		return "Type the move."
	}
}

func drillKindLabel(kind drill.Kind) string {
	for _, item := range drillKinds {
		if item.kind == kind {
			return item.name
		}
	}
	return string(kind)
}

func drillVerdict(d drill.Drill, result san.Result, outcome san.Outcome) (string, string) {
	switch outcome {
	case san.Exact:
		return "✓ " + d.Target(), "green"
	case san.Inexact:
		return "✓ " + d.Target() + " — " + result.Explanation, "amber"
	case san.Corrected:
		return "✓ " + d.Target() + " (corrected)", "amber"
	default:
		return "✗ " + result.Explanation, "red"
	}
}

func (a *App) scheduleDrillSettleLocked(ds *drillSession, delay time.Duration) {
	a.stopSettleLocked(&ds.settleGen, &ds.settleTimer)
	ds.settleGen++
	gen := ds.settleGen
	token := ds.token
	ds.settleTimer = time.AfterFunc(delay, func() {
		a.drillSettleExpired(token, gen)
	})
}

func (a *App) drillSettleExpired(token, gen int) {
	a.mu.Lock()
	if a.closed {
		a.mu.Unlock()
		return
	}
	ds := a.drill
	if ds == nil || ds.token != token || ds.settleGen != gen || ds.closed || a.screen != ScreenDrill {
		a.mu.Unlock()
		return
	}
	a.submitDrillLocked(ds, true)
	a.mu.Unlock()
	a.publish()
}

func (a *App) updateDrillSettleLocked(ds *drillSession) {
	a.stopSettleLocked(&ds.settleGen, &ds.settleTimer)
	ds.message = ""
	ds.messageStyle = "none"
	if drillReady(ds.current, ds.game, ds.buffer) {
		a.scheduleDrillSettleLocked(ds, complete.SettleDelay)
	}
}

// DrillInput updates the typed answer for non-reading drills.
func (a *App) DrillInput(text string) State {
	a.mu.Lock()
	ds := a.drill
	if ds != nil && a.screen == ScreenDrill && !ds.closed && ds.pending == nil && !ds.review && ds.current.Kind != drill.Reading {
		if ds.buffer == "" && text == "?" {
			a.askDrillHintLocked(ds)
		} else {
			ds.buffer = filterPrintable(text)
			a.updateDrillSettleLocked(ds)
		}
	}
	a.mu.Unlock()
	return a.publish()
}

// DrillSubmit submits the typed answer immediately.
func (a *App) DrillSubmit() State {
	a.mu.Lock()
	if ds := a.drill; ds != nil && a.screen == ScreenDrill && !ds.closed && ds.pending == nil && !ds.review && ds.current.Kind != drill.Reading {
		a.submitDrillLocked(ds, false)
	}
	a.mu.Unlock()
	return a.publish()
}

func (a *App) submitDrillLocked(ds *drillSession, auto bool) {
	a.stopSettleLocked(&ds.settleGen, &ds.settleTimer)
	if ds.pending != nil || ds.review {
		return
	}
	if ds.current.Kind == drill.Reading {
		return
	}
	if ds.buffer == "" {
		if !auto {
			ds.message = "Type an answer."
			ds.messageStyle = "amber"
		}
		return
	}
	ms := int(time.Since(ds.drillStart).Milliseconds())
	if auto {
		ms -= int(complete.SettleDelay / time.Millisecond)
		if ms < 0 {
			ms = 0
		}
	}
	raw := ds.buffer
	result := ds.current.Grade(raw)
	if result.Outcome == san.Corrected {
		ds.pending = &drillCorrection{raw: raw, result: result, ms: ms, hintLevel: ds.hintLevel}
		ds.buffer = ""
		ds.hintText = ""
		ds.message = "Did you mean " + ds.current.SAN + "? [y/n]"
		ds.messageStyle = "amber"
		return
	}
	a.finalizeDrillLocked(ds, raw, result, ms, ds.hintLevel)
}

func (a *App) finalizeDrillLocked(ds *drillSession, raw string, result san.Result, ms, hints int) {
	outcome := result.Outcome
	class := result.Class
	if outcome == san.Rejected && class == "" {
		class = san.Unknown
	}
	resolved, canonical := "", ""
	if outcome != san.Rejected || ds.current.Kind == drill.Reading {
		resolved = ds.current.UCI
		canonical = ds.current.SAN
	}
	attempt := drillAttemptInternal{
		Ply:          ds.index + 1,
		FEN:          ds.current.FEN,
		Typed:        raw,
		Normalized:   ds.current.NormalizeAnswer(raw),
		ResolvedUCI:  resolved,
		CanonicalSAN: canonical,
		Outcome:      outcome,
		Class:        class,
		MS:           ms,
		HintLevel:    hints,
	}
	logErr := ""
	if err := a.st.Record(ds.sessionID, store.Submission{
		Ply:          attempt.Ply,
		FENBefore:    attempt.FEN,
		Typed:        attempt.Typed,
		Normalized:   attempt.Normalized,
		ResolvedUCI:  attempt.ResolvedUCI,
		CanonicalSAN: attempt.CanonicalSAN,
		Outcome:      attempt.Outcome,
		ErrorClass:   attempt.Class,
		MSTotal:      attempt.MS,
		HintLevel:    attempt.HintLevel,
	}); err != nil {
		logErr = err.Error()
	}
	ds.attempts = append(ds.attempts, attempt)
	ds.stats.add(outcome)
	ds.pending = nil
	ds.review = true
	ds.hintText = ""
	ds.buffer = ds.current.Target()
	ds.message, ds.messageStyle = drillVerdict(ds.current, result, outcome)
	if logErr != "" {
		ds.message += " · log: " + logErr
	}
}

// DrillPendingAnswer answers a fuzzy-typo correction prompt.
func (a *App) DrillPendingAnswer(yes bool) State {
	a.mu.Lock()
	if ds := a.drill; ds != nil && a.screen == ScreenDrill && !ds.closed && ds.pending != nil {
		p := ds.pending
		ds.pending = nil
		if yes {
			a.finalizeDrillLocked(ds, p.raw, p.result, p.ms, p.hintLevel)
		} else {
			a.finalizeDrillLocked(ds, p.raw, san.Result{
				Outcome:     san.Rejected,
				Class:       san.FuzzyTypo,
				Suggestion:  ds.current.SAN,
				Explanation: "You declined the correction; the move is " + ds.current.SAN + ".",
			}, p.ms, p.hintLevel)
		}
	}
	a.mu.Unlock()
	return a.publish()
}

// DrillHint advances the hint ladder.
func (a *App) DrillHint() State {
	a.mu.Lock()
	if ds := a.drill; ds != nil && a.screen == ScreenDrill && !ds.closed && ds.pending == nil && !ds.review {
		a.askDrillHintLocked(ds)
	}
	a.mu.Unlock()
	return a.publish()
}

func (a *App) askDrillHintLocked(ds *drillSession) {
	if ds.hintLevel >= hint.Levels {
		ds.hintText = "No more hints."
		return
	}
	ds.hintLevel++
	if text, ok := ds.current.Hint(ds.hintLevel); ok {
		ds.hintText = text
	}
}

// DrillReviewNext moves past the review card to the next drill or summary.
func (a *App) DrillReviewNext() State {
	a.mu.Lock()
	ds := a.drill
	if ds == nil || a.screen != ScreenDrill || ds.closed || !ds.review {
		a.mu.Unlock()
		return a.publish()
	}
	if ds.index+1 >= len(ds.drills) {
		a.finishDrillLocked(ds)
		a.mu.Unlock()
		return a.publish()
	}
	ds.index++
	if err := a.loadDrillLocked(ds); err != nil {
		a.drillFatalLocked(ds, err)
	}
	a.mu.Unlock()
	return a.publish()
}

// DrillEnd ends the set early and shows the summary for what was answered.
func (a *App) DrillEnd() State {
	a.mu.Lock()
	if ds := a.drill; ds != nil && a.screen == ScreenDrill && !ds.closed {
		a.endDrillLocked(ds)
	}
	a.mu.Unlock()
	return a.publish()
}

func (a *App) finishDrillLocked(ds *drillSession) {
	if ds.finishDone {
		return
	}
	ds.finishDone = true
	a.stopSettleLocked(&ds.settleGen, &ds.settleTimer)
	if err := a.st.EndSession(ds.sessionID, ""); err != nil {
		ds.closed = true
		a.drill = nil
		a.notice = &NoticeView{Title: "DRILL STOPPED", Message: err.Error()}
		a.screen = ScreenHome
		return
	}
	summary := buildDrillSummary(ds.attempts)
	ds.closed = true
	a.drill = nil
	a.drillSummary = summary
	a.screen = ScreenDrillSummary
}

func (a *App) endDrillLocked(ds *drillSession) {
	if ds.finishDone {
		return
	}
	ds.finishDone = true
	a.stopSettleLocked(&ds.settleGen, &ds.settleTimer)
	ds.pending = nil
	if err := a.st.EndSession(ds.sessionID, ""); err != nil {
		ds.closed = true
		a.drill = nil
		a.notice = &NoticeView{Title: "DRILL STOPPED", Message: err.Error()}
		a.screen = ScreenHome
		return
	}
	summary := buildDrillSummary(ds.attempts)
	ds.closed = true
	a.drill = nil
	a.drillSummary = summary
	a.screen = ScreenDrillSummary
}

func (a *App) drillFatalLocked(ds *drillSession, err error) {
	if ds.finishDone {
		return
	}
	ds.finishDone = true
	a.stopSettleLocked(&ds.settleGen, &ds.settleTimer)
	_ = a.st.EndSession(ds.sessionID, "")
	ds.closed = true
	a.drill = nil
	a.notice = &NoticeView{Title: "DRILL STOPPED", Message: err.Error()}
	a.screen = ScreenHome
}

func (a *App) drillViewLocked(ds *drillSession) *DrillView {
	marks := boardMarks{
		lastFrom: chess.NoSquare,
		lastTo:   chess.NoSquare,
		hintFrom: chess.NoSquare,
		hintTo:   chess.NoSquare,
		mark:     chess.NoSquare,
		selected: chess.NoSquare,
	}
	switch {
	case ds.current.Kind == drill.Coordinate:
		marks.mark = ds.current.Square
	case ds.current.Kind == drill.Reading && !ds.review:
		marks.mark = ds.cursor
		if ds.hasSelected {
			marks.selected = ds.selected
		}
	case ds.current.Move != nil:
		marks.lastFrom = ds.current.Move.S1()
		marks.lastTo = ds.current.Move.S2()
	}
	flipped := ds.game.Turn() == chess.Black
	view := &DrillView{
		Kind:         string(ds.current.Kind),
		KindLabel:    drillKindLabel(ds.current.Kind),
		Prompt:       ds.current.Prompt(),
		Placeholder:  drillPlaceholder(ds.current),
		Index:        ds.index,
		Total:        len(ds.drills),
		Board:        buildBoard(ds.game, flipped, marks),
		IsReading:    ds.current.Kind == drill.Reading,
		Input:        ds.buffer,
		Message:      ds.message,
		MessageStyle: ds.messageStyle,
		HintText:     ds.hintText,
		HintLevel:    ds.hintLevel,
		MaxHints:     hint.Levels,
		Review:       ds.review,
		Target:       ds.current.Target(),
		Pending:      ds.pending != nil,
		HasSelected:  ds.hasSelected,
		Stats: DrillStatsView{
			Exact:     ds.stats.exact,
			Inexact:   ds.stats.inexact,
			Corrected: ds.stats.corrected,
			Rejected:  ds.stats.rejected,
			Done:      ds.stats.done,
		},
	}
	if ds.cursor != chess.NoSquare {
		view.Cursor = ds.cursor.String()
	}
	if ds.hasSelected {
		view.Selected = ds.selected.String()
	}
	return view
}

// DrillPickSquare selects a square by click during a reading drill.
func (a *App) DrillPickSquare(square string) State {
	a.mu.Lock()
	if ds := a.drill; ds != nil && a.screen == ScreenDrill && !ds.closed && ds.pending == nil && !ds.review && ds.current.Kind == drill.Reading {
		sq := chess.SquareFromString(strings.ToLower(strings.TrimSpace(square)))
		if sq != chess.NoSquare {
			ds.cursor = sq
			ds.message = ""
			ds.messageStyle = "none"
			a.drillSelectSquareLocked(ds, sq)
		}
	}
	a.mu.Unlock()
	return a.publish()
}

// DrillSelectCursor acts like Enter on the reading-drill cursor.
func (a *App) DrillSelectCursor() State {
	a.mu.Lock()
	if ds := a.drill; ds != nil && a.screen == ScreenDrill && !ds.closed && ds.pending == nil && !ds.review && ds.current.Kind == drill.Reading {
		if ds.cursor == chess.NoSquare {
			ds.cursor = drillCursor(ds.game)
		}
		a.drillSelectSquareLocked(ds, ds.cursor)
	}
	a.mu.Unlock()
	return a.publish()
}

func (a *App) drillSelectSquareLocked(ds *drillSession, sq chess.Square) {
	pos := ds.game.Position()
	if !ds.hasSelected {
		piece := pos.Board().Piece(sq)
		if piece.Type() == chess.NoPieceType || piece.Color() != pos.Turn() {
			ds.message = "Pick a piece of the side to move."
			ds.messageStyle = "amber"
			return
		}
		ds.selected = sq
		ds.hasSelected = true
		ds.message = "Now choose the destination."
		ds.messageStyle = "dim"
		return
	}
	if sq == ds.selected {
		ds.hasSelected = false
		ds.selected = chess.NoSquare
		ds.message = ""
		ds.messageStyle = "none"
		return
	}
	from := ds.selected
	raw := from.String() + sq.String()
	ds.hasSelected = false
	ds.selected = chess.NoSquare
	ms := int(time.Since(ds.drillStart).Milliseconds())
	a.finalizeDrillLocked(ds, raw, ds.current.GradeUCI(raw), ms, ds.hintLevel)
}

// DrillMoveCursor moves the reading-drill cursor.
func (a *App) DrillMoveCursor(dx, dy int) State {
	a.mu.Lock()
	if ds := a.drill; ds != nil && a.screen == ScreenDrill && !ds.closed && ds.pending == nil && !ds.review && ds.current.Kind == drill.Reading {
		if ds.cursor == chess.NoSquare {
			ds.cursor = drillCursor(ds.game)
		}
		file := int(ds.cursor.File()) + dx
		rank := int(ds.cursor.Rank()) + dy
		if file < 0 {
			file = 0
		}
		if file > 7 {
			file = 7
		}
		if rank < 0 {
			rank = 0
		}
		if rank > 7 {
			rank = 7
		}
		ds.cursor = chess.NewSquare(chess.File(file), chess.Rank(rank))
		ds.message = ""
		ds.messageStyle = "none"
	}
	a.mu.Unlock()
	return a.publish()
}

// DrillCancelSelection cancels a selected reading-drill piece.
func (a *App) DrillCancelSelection() State {
	a.mu.Lock()
	if ds := a.drill; ds != nil && a.screen == ScreenDrill && !ds.closed && ds.pending == nil && !ds.review && ds.current.Kind == drill.Reading {
		if ds.hasSelected {
			ds.hasSelected = false
			ds.selected = chess.NoSquare
			ds.message = ""
			ds.messageStyle = "none"
		}
	}
	a.mu.Unlock()
	return a.publish()
}

func buildDrillSummary(attempts []drillAttemptInternal) *DrillSummaryView {
	view := &DrillSummaryView{Total: len(attempts), Classes: make([]ClassCount, 0)}
	if len(attempts) == 0 {
		return view
	}
	counts := make(map[san.Outcome]int)
	classes := make(map[san.ErrorClass]int)
	times := make([]int, 0, len(attempts))
	for _, attempt := range attempts {
		counts[attempt.Outcome]++
		times = append(times, attempt.MS)
		if attempt.Class != "" {
			classes[attempt.Class]++
		}
	}
	sort.Ints(times)
	median := times[len(times)/2]
	if len(times)%2 == 0 {
		median = (times[len(times)/2-1] + times[len(times)/2]) / 2
	}
	view.Exact = counts[san.Exact]
	view.Inexact = counts[san.Inexact]
	view.Corrected = counts[san.Corrected]
	view.Rejected = counts[san.Rejected]
	view.MedianMS = median
	if len(attempts) > 0 {
		view.ExactRate = int(math.Round(float64(counts[san.Exact]) / float64(len(attempts)) * 100))
	}
	type classCount struct {
		class san.ErrorClass
		count int
	}
	sorted := make([]classCount, 0, len(classes))
	for class, count := range classes {
		sorted = append(sorted, classCount{class, count})
	}
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].count != sorted[j].count {
			return sorted[i].count > sorted[j].count
		}
		return sorted[i].class < sorted[j].class
	})
	for _, item := range sorted {
		view.Classes = append(view.Classes, ClassCount{Label: progress.ClassLabel(item.class), Count: item.count})
	}
	return view
}
