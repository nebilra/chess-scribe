package gui

import (
	"math/rand"
	"time"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/drill"
	"github.com/patrix/chess-scribe/internal/session"
	"github.com/patrix/chess-scribe/internal/store"
)

type drillSetupState struct {
	kind      string
	count     int
	available bool
	replays   []store.Replay
	message   string
}

type drillSession struct {
	token     int
	drill     *session.Drill
	sessionID int64
	settle    settleBinding
	closed    bool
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
	kinds := make([]DrillKindView, 0, len(drill.Kinds))
	for _, item := range drill.Kinds {
		kinds = append(kinds, DrillKindView{
			Kind:      string(item.Kind),
			Name:      item.Name,
			Desc:      item.Desc,
			Available: item.Kind != drill.ErrorReplay || ds.available,
		})
	}
	return &DrillSetupView{
		Kinds:                kinds,
		Counts:               append([]int(nil), drill.Counts...),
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
		for _, allowed := range drill.Counts {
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
	shared, err := session.NewDrill(session.DrillConfig{
		Drills: list,
		Record: func(sub store.Submission) error { return a.st.Record(sessionID, sub) },
		Now:    func() time.Time { return a.now() },
	})
	if err != nil {
		_ = a.st.EndSession(sessionID, "")
		a.notice = &NoticeView{Title: "DRILLS UNAVAILABLE", Message: err.Error()}
		a.drillSetup = nil
		a.screen = ScreenHome
		a.mu.Unlock()
		return a.publish()
	}
	a.drill = &drillSession{
		token:     a.nextTokenLocked(),
		drill:     shared,
		sessionID: sessionID,
	}
	a.drillSetup = nil
	a.notice = nil
	a.screen = ScreenDrill
	a.mu.Unlock()
	return a.publish()
}

func (a *App) syncDrillSettleLocked(ds *drillSession) {
	ds.settle.sync(ds.token, ds.drill.State().Settle, a.drillSettleExpired)
}

func (a *App) drillSettleExpired(token int, gen uint64) {
	a.mu.Lock()
	if a.closed {
		a.mu.Unlock()
		return
	}
	ds := a.drill
	if ds == nil || ds.token != token || ds.closed || a.screen != ScreenDrill {
		a.mu.Unlock()
		return
	}
	handled := ds.drill.Settle(gen)
	if handled {
		a.syncDrillSettleLocked(ds)
	}
	a.mu.Unlock()
	if handled {
		a.publish()
	}
}

// DrillInput updates the typed answer for non-reading drills.
func (a *App) DrillInput(text string) State {
	a.mu.Lock()
	if ds := a.drill; ds != nil && a.screen == ScreenDrill && !ds.closed {
		ds.drill.Input(text)
		a.syncDrillSettleLocked(ds)
	}
	a.mu.Unlock()
	return a.publish()
}

// DrillSubmit submits the typed answer immediately.
func (a *App) DrillSubmit() State {
	a.mu.Lock()
	if ds := a.drill; ds != nil && a.screen == ScreenDrill && !ds.closed {
		ds.drill.Submit()
		a.syncDrillSettleLocked(ds)
	}
	a.mu.Unlock()
	return a.publish()
}

// DrillPendingAnswer answers a fuzzy-typo correction prompt.
func (a *App) DrillPendingAnswer(yes bool) State {
	a.mu.Lock()
	if ds := a.drill; ds != nil && a.screen == ScreenDrill && !ds.closed {
		ds.drill.PendingAnswer(yes)
		a.syncDrillSettleLocked(ds)
	}
	a.mu.Unlock()
	return a.publish()
}

// DrillHint advances the hint ladder.
func (a *App) DrillHint() State {
	a.mu.Lock()
	if ds := a.drill; ds != nil && a.screen == ScreenDrill && !ds.closed {
		ds.drill.Hint()
	}
	a.mu.Unlock()
	return a.publish()
}

// DrillReviewNext moves past the review card to the next drill or summary.
func (a *App) DrillReviewNext() State {
	a.mu.Lock()
	ds := a.drill
	if ds == nil || a.screen != ScreenDrill || ds.closed {
		a.mu.Unlock()
		return a.publish()
	}
	finished, err := ds.drill.ReviewNext()
	if err != nil {
		a.drillFatalLocked(ds, err)
	} else if finished {
		a.finishDrillLocked(ds)
	} else {
		a.syncDrillSettleLocked(ds)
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
	if ds == nil || ds.closed {
		return
	}
	ds.settle.stop()
	if err := a.st.EndSession(ds.sessionID, ""); err != nil {
		ds.closed = true
		if a.drill == ds {
			a.drill = nil
		}
		a.notice = &NoticeView{Title: "DRILL STOPPED", Message: err.Error()}
		a.screen = ScreenHome
		return
	}
	summary := buildDrillSummary(ds.drill.Attempts())
	ds.closed = true
	if a.drill == ds {
		a.drill = nil
	}
	a.drillSummary = summary
	a.screen = ScreenDrillSummary
}

func (a *App) endDrillLocked(ds *drillSession) {
	if ds == nil || ds.closed {
		return
	}
	ds.settle.stop()
	if err := a.st.EndSession(ds.sessionID, ""); err != nil {
		ds.closed = true
		if a.drill == ds {
			a.drill = nil
		}
		a.notice = &NoticeView{Title: "DRILL STOPPED", Message: err.Error()}
		a.screen = ScreenHome
		return
	}
	summary := buildDrillSummary(ds.drill.Attempts())
	ds.closed = true
	if a.drill == ds {
		a.drill = nil
	}
	a.drillSummary = summary
	a.screen = ScreenDrillSummary
}

func (a *App) drillFatalLocked(ds *drillSession, err error) {
	if ds == nil || ds.closed {
		return
	}
	ds.settle.stop()
	_ = a.st.EndSession(ds.sessionID, "")
	ds.closed = true
	if a.drill == ds {
		a.drill = nil
	}
	a.notice = &NoticeView{Title: "DRILL STOPPED", Message: err.Error()}
	a.screen = ScreenHome
}

func (a *App) drillViewLocked(ds *drillSession) *DrillView {
	state := ds.drill.State()
	marks := boardMarks{
		lastFrom: chess.NoSquare,
		lastTo:   chess.NoSquare,
		hintFrom: chess.NoSquare,
		hintTo:   chess.NoSquare,
		mark:     chess.NoSquare,
		selected: chess.NoSquare,
	}
	switch {
	case state.Current.Kind == drill.Coordinate:
		marks.mark = state.Current.Square
	case state.Current.Kind == drill.Reading && !state.Review:
		marks.mark = state.Cursor
		if state.HasSelected {
			marks.selected = state.Selected
		}
	case state.Current.Move != nil:
		marks.lastFrom = state.Current.Move.S1()
		marks.lastTo = state.Current.Move.S2()
	}
	flipped := state.Game.Turn() == chess.Black
	view := &DrillView{
		Kind:         string(state.Current.Kind),
		KindLabel:    drill.KindLabel(state.Current.Kind),
		Prompt:       state.Current.Prompt(),
		Placeholder:  session.DrillPlaceholder(state.Current),
		Index:        state.Index,
		Total:        state.Total,
		Board:        buildBoard(state.Game, flipped, marks),
		IsReading:    state.Current.Kind == drill.Reading,
		Input:        state.Buffer,
		Message:      state.Message,
		MessageStyle: string(state.MessageStyle),
		HintText:     state.HintText,
		HintLevel:    state.HintLevel,
		MaxHints:     state.MaxHints,
		Review:       state.Review,
		Target:       state.Current.Target(),
		Pending:      state.Pending,
		HasSelected:  state.HasSelected,
		Stats: DrillStatsView{
			Exact:     state.Stats.Exact,
			Inexact:   state.Stats.Inexact,
			Corrected: state.Stats.Corrected,
			Rejected:  state.Stats.Rejected,
			Done:      state.Stats.Done,
		},
	}
	if state.Cursor != chess.NoSquare {
		view.Cursor = state.Cursor.String()
	}
	if state.HasSelected {
		view.Selected = state.Selected.String()
	}
	return view
}

// DrillPickSquare selects a square by click during a reading drill.
func (a *App) DrillPickSquare(square string) State {
	a.mu.Lock()
	if ds := a.drill; ds != nil && a.screen == ScreenDrill && !ds.closed {
		ds.drill.PickSquare(square)
		a.syncDrillSettleLocked(ds)
	}
	a.mu.Unlock()
	return a.publish()
}

// DrillSelectCursor acts like Enter on the reading-drill cursor.
func (a *App) DrillSelectCursor() State {
	a.mu.Lock()
	if ds := a.drill; ds != nil && a.screen == ScreenDrill && !ds.closed {
		ds.drill.SelectCursor()
		a.syncDrillSettleLocked(ds)
	}
	a.mu.Unlock()
	return a.publish()
}

// DrillMoveCursor moves the reading-drill cursor.
func (a *App) DrillMoveCursor(dx, dy int) State {
	a.mu.Lock()
	if ds := a.drill; ds != nil && a.screen == ScreenDrill && !ds.closed {
		ds.drill.MoveCursor(dx, dy)
	}
	a.mu.Unlock()
	return a.publish()
}

// DrillCancelSelection cancels a selected reading-drill piece.
func (a *App) DrillCancelSelection() State {
	a.mu.Lock()
	if ds := a.drill; ds != nil && a.screen == ScreenDrill && !ds.closed {
		ds.drill.CancelSelection()
	}
	a.mu.Unlock()
	return a.publish()
}

func buildDrillSummary(attempts []session.DrillAttempt) *DrillSummaryView {
	summary := session.SummarizeDrill(attempts)
	view := &DrillSummaryView{
		Total:     summary.Total,
		Exact:     summary.Exact,
		Inexact:   summary.Inexact,
		Corrected: summary.Corrected,
		Rejected:  summary.Rejected,
		ExactRate: int(summary.ExactRate),
		MedianMS:  summary.MedianMS,
		Classes:   make([]ClassCount, 0, len(summary.Classes)),
	}
	for _, item := range summary.Classes {
		view.Classes = append(view.Classes, ClassCount{Label: item.Label, Count: item.Count})
	}
	return view
}
