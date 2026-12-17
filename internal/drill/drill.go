// Package drill builds notation exercises from baked-in games, ambiguity
// positions, coordinates, and the player's own rejected submissions.
package drill

import (
	"errors"
	"fmt"
	"math/rand"
	"strings"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/hint"
	"github.com/patrix/chess-scribe/internal/san"
)

type Kind string

const (
	Transcribe  Kind = "transcribe"
	Ambiguity   Kind = "ambiguity"
	Coordinate  Kind = "coordinate"
	Reading     Kind = "reading"
	ErrorReplay Kind = "error_replay"
)

var ErrNoErrors = errors.New("drill: no replayable errors")

type Drill struct {
	Kind   Kind
	FEN    string
	Move   *chess.Move
	UCI    string
	SAN    string
	Square chess.Square
}

type ErrorCase struct {
	FEN string
	UCI string
	SAN string
}

// KindInfo is the display metadata for one drill type.
type KindInfo struct {
	Kind Kind
	Name string
	Desc string
}

// Kinds lists the drill types in menu order.
var Kinds = []KindInfo{
	{Transcribe, "Transcribe", "write the highlighted move"},
	{Ambiguity, "Ambiguity", "choose the disambiguator"},
	{Coordinate, "Coordinate", "name the highlighted square"},
	{Reading, "Reading", "read SAN, play the move"},
	{ErrorReplay, "Error replay", "retry your own mistakes"},
}

// Counts lists the allowed drill-set sizes.
var Counts = []int{5, 10, 20, 30}

// KindLabel returns the display name for a drill type.
func KindLabel(kind Kind) string {
	for _, item := range Kinds {
		if item.Kind == kind {
			return item.Name
		}
	}
	return string(kind)
}

func ParseKind(s string) (Kind, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "transcribe":
		return Transcribe, true
	case "ambiguity":
		return Ambiguity, true
	case "coordinate":
		return Coordinate, true
	case "reading", "read":
		return Reading, true
	case "error-replay", "error_replay", "errors":
		return ErrorReplay, true
	}
	return "", false
}

func (d Drill) Prompt() string {
	switch d.Kind {
	case Coordinate:
		return "Name the highlighted square."
	case Reading:
		return "The move is " + d.SAN + ". Play it on the board."
	default:
		return "Write the highlighted move."
	}
}

func (d Drill) Position() (*chess.Position, error) {
	var pos chess.Position
	if err := pos.UnmarshalText([]byte(d.FEN)); err != nil {
		return nil, err
	}
	return &pos, nil
}

// Target is the answer shown to the player: a move in SAN or a square name.
func (d Drill) Target() string {
	if d.Kind == Coordinate {
		return d.Square.String()
	}
	return d.SAN
}

// NormalizeAnswer applies the same normalization the line drill stores.
func (d Drill) NormalizeAnswer(raw string) string {
	if d.Kind == Coordinate || d.Kind == Reading {
		return strings.ToLower(strings.TrimSpace(raw))
	}
	return san.Normalize(raw)
}

// Hint returns the progressive hint for this drill at the given level.
func (d Drill) Hint(level int) (string, bool) {
	if d.Kind == Coordinate {
		return hint.Square(d.Square, level)
	}
	pos, err := d.Position()
	if err != nil {
		return "", false
	}
	return hint.Move(pos, d.Move, d.SAN, level)
}

func (d Drill) Grade(typed string) san.Result {
	if d.Kind == Coordinate {
		answer := strings.ToLower(strings.TrimSpace(typed))
		target := d.Square.String()
		if answer == target {
			return san.Result{Outcome: san.Exact, Explanation: "Correct."}
		}
		return san.Result{
			Outcome:     san.Rejected,
			Class:       san.Unknown,
			Suggestion:  target,
			Explanation: "The highlighted square is " + target + ".",
		}
	}
	if d.Kind == Reading {
		return d.GradeUCI(typed)
	}

	pos, err := d.Position()
	if err != nil {
		return san.Result{
			Outcome:     san.Rejected,
			Class:       san.Unknown,
			Explanation: "That drill position could not be loaded.",
		}
	}
	result := san.Resolve(pos, typed)
	if result.Outcome == san.Ambiguous {
		result = drillReading(result, pos, d.UCI, d.SAN)
	}
	if result.Outcome == san.Rejected {
		return result
	}
	if result.Move == nil {
		return san.Result{
			Outcome:     san.Rejected,
			Class:       san.Unknown,
			Suggestion:  d.SAN,
			Explanation: "That is not the highlighted move.",
		}
	}
	if (chess.UCINotation{}).Encode(pos, result.Move) == d.UCI {
		return result
	}
	return san.Result{
		Outcome:     san.Rejected,
		Class:       san.ChessError,
		Suggestion:  d.SAN,
		Explanation: "That move is legal, but the highlighted move is " + d.SAN + ".",
	}
}

// GradeUCI grades a board selection by its from/to squares.
func (d Drill) GradeUCI(typed string) san.Result {
	answer := strings.ToLower(strings.TrimSpace(typed))
	if answer == d.UCI {
		return san.Result{Outcome: san.Exact, Explanation: "Correct."}
	}
	pos, err := d.Position()
	if err != nil {
		return san.Result{
			Outcome:     san.Rejected,
			Class:       san.Unknown,
			Explanation: "That drill position could not be loaded.",
		}
	}
	legal := false
	moves := pos.ValidMoves()
	for i := range moves {
		uci := (chess.UCINotation{}).Encode(pos, &moves[i])
		if uci == answer || (len(answer) == 4 && strings.HasPrefix(uci, answer)) {
			legal = true
			break
		}
	}
	if legal {
		return san.Result{
			Outcome:     san.Rejected,
			Class:       san.ChessError,
			Suggestion:  d.SAN,
			Explanation: "That is legal, but the move is " + d.SAN + ".",
		}
	}
	return san.Result{
		Outcome:     san.Rejected,
		Class:       san.ReadingError,
		Suggestion:  d.SAN,
		Explanation: "That is not a legal move here. The move is " + d.SAN + ".",
	}
}

// drillReading picks the ambiguous reading that matches the highlighted move,
// so a drill can grade a lowercase b without an interactive question.
func drillReading(result san.Result, pos *chess.Position, uci, sanText string) san.Result {
	for _, alt := range result.Alternatives {
		if alt.Move != nil && (chess.UCINotation{}).Encode(pos, alt.Move) == uci {
			return alt
		}
	}
	return san.Result{
		Outcome:     san.Rejected,
		Class:       san.ChessError,
		Suggestion:  sanText,
		Explanation: "That move is ambiguous — the highlighted move is " + sanText + ".",
	}
}

func Generate(kind Kind, r *rand.Rand, count int, errorCases []ErrorCase) ([]Drill, error) {
	if r == nil {
		return nil, errors.New("drill: nil random source")
	}
	if count <= 0 {
		return nil, errors.New("drill: count must be positive")
	}
	switch kind {
	case Transcribe:
		all, err := transcribeDrills()
		if err != nil {
			return nil, err
		}
		return cycle(all, count, r), nil
	case Ambiguity:
		all, err := ambiguityDrills()
		if err != nil {
			return nil, err
		}
		return cycle(all, count, r), nil
	case Coordinate:
		return coordinateDrills(count, r), nil
	case Reading:
		all, err := readingDrills()
		if err != nil {
			return nil, err
		}
		return cycle(all, count, r), nil
	case ErrorReplay:
		all, err := errorReplayDrills(errorCases, r)
		if err != nil {
			return nil, err
		}
		if len(all) > count {
			all = all[:count]
		}
		return all, nil
	default:
		return nil, fmt.Errorf("drill: unknown kind %q", kind)
	}
}

func transcribeDrills() ([]Drill, error) {
	var drills []Drill
	for lineIndex, line := range transcribeLines {
		pos := chess.StartingPosition()
		for moveIndex, token := range line {
			result := san.Resolve(pos, token)
			if result.Outcome == san.Rejected || result.Move == nil {
				return nil, fmt.Errorf("drill: transcribe line %d move %d %q: %s", lineIndex, moveIndex, token, result.Explanation)
			}
			drills = append(drills, Drill{
				Kind: Transcribe,
				FEN:  pos.String(),
				Move: result.Move,
				UCI:  (chess.UCINotation{}).Encode(pos, result.Move),
				SAN:  result.CanonicalSAN,
			})
			pos = pos.Update(result.Move)
		}
	}
	return drills, nil
}

func ambiguityDrills() ([]Drill, error) {
	var drills []Drill
	for _, c := range ambiguityCases {
		var pos chess.Position
		if err := pos.UnmarshalText([]byte(c.FEN)); err != nil {
			return nil, fmt.Errorf("drill: ambiguity FEN %q: %w", c.FEN, err)
		}
		result := san.Resolve(&pos, c.SAN)
		if result.Outcome == san.Rejected || result.Move == nil {
			return nil, fmt.Errorf("drill: ambiguity move %q: %s", c.SAN, result.Explanation)
		}
		drills = append(drills, Drill{
			Kind: Ambiguity,
			FEN:  pos.String(),
			Move: result.Move,
			UCI:  (chess.UCINotation{}).Encode(&pos, result.Move),
			SAN:  result.CanonicalSAN,
		})
	}
	return drills, nil
}

// readingDrills shows the SAN and asks for the move on the board. Promotions
// are left out because the board selection only picks from and to squares.
func readingDrills() ([]Drill, error) {
	all, err := transcribeDrills()
	if err != nil {
		return nil, err
	}
	reading := make([]Drill, 0, len(all))
	for _, d := range all {
		if d.Move == nil || d.Move.Promo() != chess.NoPieceType {
			continue
		}
		d.Kind = Reading
		reading = append(reading, d)
	}
	if len(reading) == 0 {
		return nil, errors.New("drill: no reading positions")
	}
	return reading, nil
}

func coordinateDrills(count int, r *rand.Rand) []Drill {
	const emptyBoard = "8/8/8/8/8/8/8/8 w - - 0 1"
	drills := make([]Drill, 0, count)
	for i := 0; i < count; i++ {
		square := chess.NewSquare(chess.File(r.Intn(8)), chess.Rank(r.Intn(8)))
		drills = append(drills, Drill{
			Kind:   Coordinate,
			FEN:    emptyBoard,
			Square: square,
		})
	}
	return drills
}

func errorReplayDrills(cases []ErrorCase, r *rand.Rand) ([]Drill, error) {
	drills := make([]Drill, 0, len(cases))
	for _, c := range cases {
		var pos chess.Position
		if err := pos.UnmarshalText([]byte(c.FEN)); err != nil {
			continue
		}
		move, err := (chess.UCINotation{}).Decode(&pos, c.UCI)
		if err != nil {
			continue
		}
		sanText := c.SAN
		if sanText == "" {
			sanText = (chess.AlgebraicNotation{}).Encode(&pos, move)
		}
		drills = append(drills, Drill{
			Kind: ErrorReplay,
			FEN:  pos.String(),
			Move: move,
			UCI:  c.UCI,
			SAN:  sanText,
		})
	}
	if len(drills) == 0 {
		return nil, ErrNoErrors
	}
	r.Shuffle(len(drills), func(i, j int) { drills[i], drills[j] = drills[j], drills[i] })
	return drills, nil
}

func cycle(all []Drill, count int, r *rand.Rand) []Drill {
	if len(all) == 0 {
		return nil
	}
	out := make([]Drill, 0, count)
	for len(out) < count {
		r.Shuffle(len(all), func(i, j int) { all[i], all[j] = all[j], all[i] })
		for _, d := range all {
			out = append(out, d)
			if len(out) == count {
				break
			}
		}
	}
	return out
}
