// Package sprint builds timed notation problems and scores a run. It has no
// terminal or database dependencies.
package sprint

import (
	"fmt"
	"math/rand"
	"strings"
	"time"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/san"
)

const (
	Duration    = time.Minute
	DefaultSize = 30
)

// Stage is the difficulty of a sprint problem. Mixed draws from all stages.
type Stage int

const (
	Quiet Stage = iota + 1
	Captures
	Special
	Disambiguation
	Mixed
)

func (s Stage) Label() string {
	switch s {
	case Quiet:
		return "single pieces"
	case Captures:
		return "captures"
	case Special:
		return "checks & special moves"
	case Disambiguation:
		return "disambiguation"
	case Mixed:
		return "mixed"
	}
	return "practice"
}

// Problem is one position with a highlighted move to write in SAN.
type Problem struct {
	FEN   string
	UCI   string
	SAN   string
	Stage Stage
}

func (p Problem) Position() (*chess.Position, error) {
	var pos chess.Position
	if err := pos.UnmarshalText([]byte(p.FEN)); err != nil {
		return nil, fmt.Errorf("sprint: position %q: %w", p.FEN, err)
	}
	return &pos, nil
}

// Move returns the highlighted move.
func (p Problem) Move() (*chess.Move, error) {
	pos, err := p.Position()
	if err != nil {
		return nil, err
	}
	move, err := (chess.UCINotation{}).Decode(pos, p.UCI)
	if err != nil {
		return nil, fmt.Errorf("sprint: move %q: %w", p.UCI, err)
	}
	return move, nil
}

// Grade checks an answer. Only the canonical form of the highlighted move is
// exact; near-misses and ambiguous spellings are misses in a sprint.
func (p Problem) Grade(typed string) (san.Result, bool) {
	pos, err := p.Position()
	if err != nil {
		return san.Result{
			Outcome:     san.Rejected,
			Class:       san.Unknown,
			Explanation: "That position could not be loaded.",
		}, false
	}
	result := san.Resolve(pos, typed)
	if result.Outcome != san.Exact || result.Move == nil {
		return result, false
	}
	if (chess.UCINotation{}).Encode(pos, result.Move) != p.UCI {
		return san.Result{
			Outcome:     san.Rejected,
			Class:       san.ChessError,
			Suggestion:  p.SAN,
			Explanation: "That move is legal, but the highlighted move is " + p.SAN + ".",
		}, false
	}
	return result, true
}

// Score is one completed run.
type Score struct {
	Score      int
	Exact      int
	Misses     int
	BestStreak int
	Duration   time.Duration
	At         time.Time
}

// Points is the reward for an exact answer at the given streak (before the
// answer is counted).
func Points(streak int) int {
	if streak > 10 {
		streak = 10
	}
	return 100 + 10*streak
}

// MissPenalty is the score lost for a miss, floored at zero.
func MissPenalty(score int) int {
	score -= 50
	if score < 0 {
		return 0
	}
	return score
}

// Bank holds pre-generated problems grouped by stage so a run never stalls on
// generation. Next cycles through each stage's shuffled queue.
type Bank struct {
	byStage map[Stage][]Problem
	cursor  map[Stage]int
}

// NewBank generates perStage problems for each stage. It needs at least one
// problem per stage.
func NewBank(r *rand.Rand, perStage int) (*Bank, error) {
	if r == nil {
		return nil, fmt.Errorf("sprint: nil random source")
	}
	if perStage < 1 {
		perStage = DefaultSize
	}
	generators := map[Stage]func(*rand.Rand) (Problem, bool){
		Quiet:          quietProblem,
		Captures:       captureProblem,
		Special:        specialProblem,
		Disambiguation: disambiguationProblem,
	}
	byStage := make(map[Stage][]Problem, 5)
	for stage := Quiet; stage <= Disambiguation; stage++ {
		generate := generators[stage]
		seen := make(map[string]bool)
		list := make([]Problem, 0, perStage)
		for attempts := 0; len(list) < perStage && attempts < perStage*200; attempts++ {
			problem, ok := generate(r)
			if !ok {
				continue
			}
			key := problem.FEN + " " + problem.UCI
			if seen[key] {
				continue
			}
			seen[key] = true
			list = append(list, problem)
		}
		if len(list) == 0 {
			return nil, fmt.Errorf("sprint: could not generate stage %d", stage)
		}
		r.Shuffle(len(list), func(i, j int) { list[i], list[j] = list[j], list[i] })
		byStage[stage] = list
	}

	all := make([]Problem, 0)
	for stage := Quiet; stage <= Disambiguation; stage++ {
		all = append(all, byStage[stage]...)
	}
	r.Shuffle(len(all), func(i, j int) { all[i], all[j] = all[j], all[i] })
	byStage[Mixed] = all

	return &Bank{
		byStage: byStage,
		cursor:  make(map[Stage]int, len(byStage)),
	}, nil
}

// Next returns the next problem for a stage, cycling when the queue is used up.
func (b *Bank) Next(stage Stage) (Problem, error) {
	if b == nil {
		return Problem{}, fmt.Errorf("sprint: no bank")
	}
	if stage < Quiet || stage > Mixed {
		stage = Quiet
	}
	list := b.byStage[stage]
	if len(list) == 0 {
		stage = Mixed
		list = b.byStage[Mixed]
	}
	if len(list) == 0 {
		return Problem{}, fmt.Errorf("sprint: empty bank")
	}
	index := b.cursor[stage] % len(list)
	b.cursor[stage]++
	return list[index], nil
}

// HasDisambiguation reports whether a SAN token uses a file or rank
// disambiguator, e.g. Nbd2, R1e2, or Qd4d7.
func HasDisambiguation(token string) bool {
	base := strings.TrimSuffix(strings.TrimSuffix(token, "+"), "#")
	if base == "" || strings.HasPrefix(base, "O-O") {
		return false
	}
	if !strings.ContainsRune("KQRBN", rune(base[0])) {
		return false
	}
	if len(base) < 4 {
		return false
	}
	middle := strings.ReplaceAll(base[1:len(base)-2], "x", "")
	return middle != ""
}
