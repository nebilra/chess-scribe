package session

import (
	"errors"
	"math"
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

// DrillConfig describes one drill set.
type DrillConfig struct {
	Drills []drill.Drill
	Record Recorder
	Now    func() time.Time
}

type drillCorrection struct {
	raw       string
	result    san.Result
	ms        int
	hintLevel int
}

// DrillAttempt is one graded answer, in the shape stored in the submission log.
type DrillAttempt struct {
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

// DrillStats counts outcomes in the current set.
type DrillStats struct {
	Exact     int
	Inexact   int
	Corrected int
	Rejected  int
	Done      int
}

func (s *DrillStats) Add(outcome san.Outcome) {
	switch outcome {
	case san.Exact:
		s.Exact++
	case san.Inexact:
		s.Inexact++
	case san.Corrected:
		s.Corrected++
	default:
		s.Rejected++
	}
	s.Done++
}

// Drill owns one drill set: current problem, grading, correction prompts,
// hints, reading-drill selection, attempts, and settlement.
type Drill struct {
	now    func() time.Time
	drills []drill.Drill
	record Recorder

	index    int
	current  drill.Drill
	game     *game.Game
	attempts []DrillAttempt

	buffer       string
	message      string
	messageStyle Style
	hintText     string
	hintLevel    int
	review       bool
	pending      *drillCorrection
	stats        DrillStats

	cursor      chess.Square
	selected    chess.Square
	hasSelected bool

	drillStart time.Time
	settle     settleTracker
	recordErr  error
	fatalErr   error
	finished   bool
}

// NewDrill loads the first problem of a drill set.
func NewDrill(cfg DrillConfig) (*Drill, error) {
	if len(cfg.Drills) == 0 {
		return nil, errors.New("session: no drills")
	}
	d := &Drill{
		now:          clockOr(cfg.Now),
		drills:       cfg.Drills,
		record:       cfg.Record,
		messageStyle: StyleNone,
		cursor:       chess.NoSquare,
		selected:     chess.NoSquare,
	}
	if err := d.loadCurrent(); err != nil {
		return nil, err
	}
	return d, nil
}

func (d *Drill) loadCurrent() error {
	d.current = d.drills[d.index]
	nextGame, err := game.New(d.current.FEN)
	if err != nil {
		d.fatalErr = err
		return err
	}
	d.game = nextGame
	d.buffer = ""
	d.message = ""
	d.messageStyle = StyleNone
	d.hintText = ""
	d.hintLevel = 0
	d.pending = nil
	d.review = false
	d.cursor = chess.NoSquare
	d.selected = chess.NoSquare
	d.hasSelected = false
	if d.current.Kind == drill.Reading {
		d.cursor = DrillCursor(nextGame)
	}
	d.drillStart = d.now()
	d.stopSettle()
	return nil
}

// DrillState is the renderable snapshot of a drill set.
type DrillState struct {
	Index        int
	Total        int
	Current      drill.Drill
	Game         *game.Game
	Buffer       string
	Message      string
	MessageStyle Style
	HintText     string
	HintLevel    int
	MaxHints     int
	Review       bool
	Pending      bool
	Stats        DrillStats
	Cursor       chess.Square
	Selected     chess.Square
	HasSelected  bool
	Settle       SettleState
	Finished     bool
	Fatal        error
}

// State returns the renderable snapshot.
func (d *Drill) State() DrillState {
	return DrillState{
		Index:        d.index,
		Total:        len(d.drills),
		Current:      d.current,
		Game:         d.game,
		Buffer:       d.buffer,
		Message:      d.message,
		MessageStyle: d.messageStyle,
		HintText:     d.hintText,
		HintLevel:    d.hintLevel,
		MaxHints:     hint.Levels,
		Review:       d.review,
		Pending:      d.pending != nil,
		Stats:        d.stats,
		Cursor:       d.cursor,
		Selected:     d.selected,
		HasSelected:  d.hasSelected,
		Settle:       d.settle.state(),
		Finished:     d.finished,
		Fatal:        d.fatalErr,
	}
}

// Current returns the active drill problem.
func (d *Drill) Current() drill.Drill { return d.current }

// Game returns the active problem's board.
func (d *Drill) Game() *game.Game { return d.game }

// Attempts returns copies of the graded attempts.
func (d *Drill) Attempts() []DrillAttempt {
	return append([]DrillAttempt(nil), d.attempts...)
}

// RecordError returns the last persistence error encountered while recording.
func (d *Drill) RecordError() error { return d.recordErr }

// Fatal reports a failure loading the current problem.
func (d *Drill) Fatal() error { return d.fatalErr }

func (d *Drill) stopSettle() { d.settle.stop() }

func (d *Drill) scheduleSettle(at time.Time) { d.settle.schedule(at) }

func (d *Drill) active() bool {
	return !d.finished && d.fatalErr == nil
}

// Input updates the typed answer for non-reading drills.
func (d *Drill) Input(text string) {
	if !d.active() || d.pending != nil || d.review || d.current.Kind == drill.Reading {
		return
	}
	if d.buffer == "" && text == "?" {
		d.Hint()
		return
	}
	d.buffer = filterPrintable(text)
	d.stopSettle()
	d.message = ""
	d.messageStyle = StyleNone
	if DrillReady(d.current, d.game, d.buffer) {
		d.scheduleSettle(d.now().Add(complete.SettleDelay))
	}
}

// Settle runs the automatic submission if the generation is current.
func (d *Drill) Settle(gen uint64) bool {
	if !d.active() || !d.settle.matches(gen) {
		return false
	}
	d.submit(true)
	return true
}

// Submit submits the current answer immediately.
func (d *Drill) Submit() {
	if !d.active() || d.pending != nil || d.review || d.current.Kind == drill.Reading {
		return
	}
	d.submit(false)
}

func (d *Drill) submit(auto bool) {
	d.stopSettle()
	if d.pending != nil || d.review || d.current.Kind == drill.Reading {
		return
	}
	if d.buffer == "" {
		if !auto {
			d.message = "Type an answer."
			d.messageStyle = StyleAmber
		}
		return
	}
	ms := int(d.now().Sub(d.drillStart).Milliseconds())
	if auto {
		ms -= int(complete.SettleDelay / time.Millisecond)
		if ms < 0 {
			ms = 0
		}
	}
	raw := d.buffer
	result := d.current.Grade(raw)
	if result.Outcome == san.Corrected {
		d.pending = &drillCorrection{raw: raw, result: result, ms: ms, hintLevel: d.hintLevel}
		d.buffer = ""
		d.hintText = ""
		d.message = "Did you mean " + d.current.SAN + "? [y/n]"
		d.messageStyle = StyleAmber
		return
	}
	d.finalize(raw, result, ms, d.hintLevel)
}

// PendingAnswer answers a fuzzy-typo correction prompt.
func (d *Drill) PendingAnswer(yes bool) {
	if !d.active() || d.pending == nil {
		return
	}
	p := d.pending
	d.pending = nil
	if yes {
		d.finalize(p.raw, p.result, p.ms, p.hintLevel)
		return
	}
	d.finalize(p.raw, san.Result{
		Outcome:     san.Rejected,
		Class:       san.FuzzyTypo,
		Suggestion:  d.current.SAN,
		Explanation: "You declined the correction; the move is " + d.current.SAN + ".",
	}, p.ms, p.hintLevel)
}

func (d *Drill) finalize(raw string, result san.Result, ms, hints int) {
	outcome := result.Outcome
	class := result.Class
	if outcome == san.Rejected && class == "" {
		class = san.Unknown
	}
	resolved, canonical := "", ""
	if outcome != san.Rejected || d.current.Kind == drill.Reading {
		resolved = d.current.UCI
		canonical = d.current.SAN
	}
	attempt := DrillAttempt{
		Ply:          d.index + 1,
		FEN:          d.current.FEN,
		Typed:        raw,
		Normalized:   d.current.NormalizeAnswer(raw),
		ResolvedUCI:  resolved,
		CanonicalSAN: canonical,
		Outcome:      outcome,
		Class:        class,
		MS:           ms,
		HintLevel:    hints,
	}
	logErr := ""
	if d.record != nil {
		if err := d.record(store.Submission{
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
			d.recordErr = err
		}
	}
	d.attempts = append(d.attempts, attempt)
	d.stats.Add(outcome)
	d.pending = nil
	d.review = true
	d.hintText = ""
	d.buffer = d.current.Target()
	d.message, d.messageStyle = DrillVerdict(d.current, result, outcome)
	if logErr != "" {
		d.message += " · log: " + logErr
	}
}

// Hint advances the hint ladder.
func (d *Drill) Hint() {
	if !d.active() || d.pending != nil || d.review {
		return
	}
	if d.hintLevel >= hint.Levels {
		d.hintText = "No more hints."
		return
	}
	d.hintLevel++
	if text, ok := d.current.Hint(d.hintLevel); ok {
		d.hintText = text
	}
}

// ReviewNext moves past the review card. finished is true after the last
// drill; a load error is returned if the next position is invalid.
func (d *Drill) ReviewNext() (finished bool, err error) {
	if !d.active() || !d.review {
		return false, nil
	}
	if d.index+1 >= len(d.drills) {
		d.finished = true
		d.stopSettle()
		return true, nil
	}
	d.index++
	if err := d.loadCurrent(); err != nil {
		return false, err
	}
	return false, nil
}

// PickSquare selects a square by click during a reading drill.
func (d *Drill) PickSquare(square string) {
	if !d.readingActive() {
		return
	}
	sq := chess.SquareFromString(strings.ToLower(strings.TrimSpace(square)))
	if sq == chess.NoSquare {
		return
	}
	d.cursor = sq
	d.message = ""
	d.messageStyle = StyleNone
	d.selectSquare(sq)
}

// SelectCursor acts like Enter on the reading-drill cursor.
func (d *Drill) SelectCursor() {
	if !d.readingActive() {
		return
	}
	if d.cursor == chess.NoSquare {
		d.cursor = DrillCursor(d.game)
	}
	d.selectSquare(d.cursor)
}

func (d *Drill) readingActive() bool {
	return d.active() && d.pending == nil && !d.review && d.current.Kind == drill.Reading
}

func (d *Drill) selectSquare(sq chess.Square) {
	pos := d.game.Position()
	if !d.hasSelected {
		piece := pos.Board().Piece(sq)
		if piece.Type() == chess.NoPieceType || piece.Color() != pos.Turn() {
			d.message = "Pick a piece of the side to move."
			d.messageStyle = StyleAmber
			return
		}
		d.selected = sq
		d.hasSelected = true
		d.message = "Now choose the destination."
		d.messageStyle = StyleDim
		return
	}
	if sq == d.selected {
		d.hasSelected = false
		d.selected = chess.NoSquare
		d.message = ""
		d.messageStyle = StyleNone
		return
	}
	from := d.selected
	raw := from.String() + sq.String()
	d.hasSelected = false
	d.selected = chess.NoSquare
	ms := int(d.now().Sub(d.drillStart).Milliseconds())
	d.finalize(raw, d.current.GradeUCI(raw), ms, d.hintLevel)
}

// MoveCursor moves the reading-drill cursor.
func (d *Drill) MoveCursor(dx, dy int) {
	if !d.readingActive() {
		return
	}
	if d.cursor == chess.NoSquare {
		d.cursor = DrillCursor(d.game)
	}
	file := int(d.cursor.File()) + dx
	rank := int(d.cursor.Rank()) + dy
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
	d.cursor = chess.NewSquare(chess.File(file), chess.Rank(rank))
	d.message = ""
	d.messageStyle = StyleNone
}

// CancelSelection cancels a selected reading-drill piece.
func (d *Drill) CancelSelection() {
	if !d.readingActive() {
		return
	}
	if d.hasSelected {
		d.hasSelected = false
		d.selected = chess.NoSquare
		d.message = ""
		d.messageStyle = StyleNone
	}
}

// DrillCursor returns the first piece square for the side to move.
func DrillCursor(g *game.Game) chess.Square {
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

// DrillReady reports whether the answer is complete enough to auto-submit.
func DrillReady(d drill.Drill, g *game.Game, buffer string) bool {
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

// DrillPlaceholder returns the empty-input hint for a drill type.
func DrillPlaceholder(d drill.Drill) string {
	switch d.Kind {
	case drill.Coordinate:
		return "Type a square."
	case drill.Reading:
		return "Pick the piece, then its destination."
	default:
		return "Type the move."
	}
}

// DrillVerdict returns the success/failure line and style for an outcome.
func DrillVerdict(d drill.Drill, result san.Result, outcome san.Outcome) (string, Style) {
	switch outcome {
	case san.Exact:
		return "✓ " + d.Target(), StyleGreen
	case san.Inexact:
		return "✓ " + d.Target() + " — " + result.Explanation, StyleAmber
	case san.Corrected:
		return "✓ " + d.Target() + " (corrected)", StyleAmber
	default:
		return "✗ " + result.Explanation, StyleRed
	}
}

// DrillClassCount is one ranked error class on the drill summary.
type DrillClassCount struct {
	Class san.ErrorClass
	Count int
	Label string
}

// DrillSummary is the computed end-of-set report.
type DrillSummary struct {
	Total     int
	Exact     int
	Inexact   int
	Corrected int
	Rejected  int
	ExactRate float64
	MedianMS  int
	Classes   []DrillClassCount
}

// SummarizeDrill computes the drill-set summary from graded attempts.
func SummarizeDrill(attempts []DrillAttempt) DrillSummary {
	summary := DrillSummary{Total: len(attempts), Classes: make([]DrillClassCount, 0)}
	if len(attempts) == 0 {
		return summary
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
	summary.Exact = counts[san.Exact]
	summary.Inexact = counts[san.Inexact]
	summary.Corrected = counts[san.Corrected]
	summary.Rejected = counts[san.Rejected]
	summary.MedianMS = median
	summary.ExactRate = math.Round(float64(summary.Exact) / float64(len(attempts)) * 100)
	sorted := make([]DrillClassCount, 0, len(classes))
	for class, count := range classes {
		sorted = append(sorted, DrillClassCount{Class: class, Count: count, Label: progress.ClassLabel(class)})
	}
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].Count != sorted[j].Count {
			return sorted[i].Count > sorted[j].Count
		}
		return sorted[i].Class < sorted[j].Class
	})
	summary.Classes = sorted
	return summary
}
