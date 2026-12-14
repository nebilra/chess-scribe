// Package san grades typed moves against canonical SAN emitted by the chess
// library. It deliberately does not use the library's SAN decoder as the
// judge: decoder acceptance is lenient and would inflate the exact rate.
package san

import (
	"regexp"
	"sort"
	"strings"
	"unicode"

	"github.com/corentings/chess/v2"
)

type Outcome string

const (
	Exact     Outcome = "exact"
	Inexact   Outcome = "inexact"
	Corrected Outcome = "corrected"
	Rejected  Outcome = "rejected"
	// Ambiguous means the typed move has more than one legal reading and the
	// player must choose which was meant.
	Ambiguous Outcome = "ambiguous"
)

type ErrorClass string

const (
	DisambiguationMissing ErrorClass = "disambiguation_missing"
	DisambiguationWrong   ErrorClass = "disambiguation_wrong"
	PieceLetter           ErrorClass = "piece_letter"
	CaptureMarker         ErrorClass = "capture_marker"
	CheckSuffix           ErrorClass = "check_suffix"
	MateSuffix            ErrorClass = "mate_suffix"
	CastlingZeros         ErrorClass = "castling_zeros"
	CastlingOrder         ErrorClass = "castling_order"
	PromotionSyntax       ErrorClass = "promotion_syntax"
	PawnCaptureShorthand  ErrorClass = "pawn_capture_shorthand"
	RankFileConfusion     ErrorClass = "rank_file_confusion"
	LongAlgebraic         ErrorClass = "long_algebraic"
	FuzzyTypo             ErrorClass = "fuzzy_typo"
	ChessError            ErrorClass = "chess_error"
	ReadingError          ErrorClass = "reading_error"
	Unknown               ErrorClass = "unknown"
)

type Result struct {
	Outcome      Outcome
	Move         *chess.Move
	CanonicalSAN string
	Class        ErrorClass
	Suggestion   string
	Explanation  string
	// Alternatives holds the legal readings when Outcome is Ambiguous. The
	// b-pawn reading comes first, the bishop reading second.
	Alternatives []Result
}

type legalMove struct {
	move    chess.Move
	san     string
	key     string
	uci     string
	piece   chess.PieceType
	from    chess.Square
	to      chess.Square
	promo   chess.PieceType
	capture bool
}

type normalizedInput struct {
	text              string
	castlingShorthand bool
	castlingZeros     bool
}

type moveParts struct {
	piece          chess.PieceType
	pieceCh        byte
	hasPieceLetter bool
	disambFile     byte
	disambRank     byte
	capture        bool
	dest           chess.Square
	promo          chess.PieceType
	promoCh        byte
	hasPromo       bool
	promoHasEquals bool
	promoLower     bool
	suffix         string
}

var (
	sanPattern           = regexp.MustCompile(`^([KQRBNP])?([a-h])?([1-8])?(x)?([a-h][1-8])(=?[QRBNqrbn])?([+#])?$`)
	longPattern          = regexp.MustCompile(`^([a-h][1-8])([a-h][1-8])([qrbnQRBN])?([+#])?$`)
	bareRankFilePattern  = regexp.MustCompile(`^([1-8])([a-h])([+#])?$`)
	longRankFilePattern  = regexp.MustCompile(`^([1-8][a-h])([1-8][a-h])([qrbnQRBN])?([+#])?$`)
	pieceRankFilePattern = regexp.MustCompile(`^([KQRBNP])(x?)([1-8][a-h])(=?[QRBNqrbn])?([+#])?$`)
)

func Resolve(pos *chess.Position, typed string) Result {
	if pos == nil {
		return rejectedResult(Unknown, "", "No position to resolve against.")
	}

	moves := collectLegalMoves(pos)
	input := normalize(typed)
	norm := input.text

	if res, ok := diagnoseBAmbiguity(moves, norm); ok {
		return res
	}

	if lm, ok := findExact(moves, norm); ok {
		if input.castlingShorthand && isCastling(lm) {
			return inexactResult(lm, CastlingZeros, input.castlingExplanation(lm.san))
		}
		return exactResult(lm)
	}

	if input.castlingShorthand {
		if side, ok := castlingSide(norm); ok {
			if lm, ok := findCastling(moves, side); ok {
				return inexactResult(lm, CastlingZeros, input.castlingExplanation(lm.san))
			}
		}
	}

	// Diagnosis order follows SPEC.md §8. The extra spelling checks are
	// sub-cases of the round-trip and stay ahead of the fuzzy-typo step so
	// they are not swallowed by it.
	if lm, ok := findLongAlgebraic(moves, norm); ok {
		return inexactResult(lm, LongAlgebraic, "Long algebraic is accepted, but books write "+lm.san+".")
	}

	if res, ok := diagnoseDisambiguation(moves, norm); ok {
		return res
	}

	if res, ok := diagnoseDisambiguationWrong(moves, norm); ok {
		return res
	}

	if res, ok := diagnoseSuffix(moves, norm); ok {
		return res
	}

	if res, ok := diagnosePawnShorthand(moves, norm); ok {
		return res
	}

	if res, ok := diagnosePromotionSyntax(moves, norm); ok {
		return res
	}

	if res, ok := diagnoseCaptureMarker(moves, norm); ok {
		return res
	}

	if res, ok := diagnoseRankFileConfusion(moves, norm); ok {
		return res
	}

	if res, ok := diagnoseCastling(moves, norm); ok {
		return res
	}

	if res, ok := diagnoseTypo(moves, norm); ok {
		return res
	}

	if res, ok := diagnosePieceLetter(moves, norm); ok {
		return res
	}

	return diagnoseFallback(pos, moves, norm, typed)
}

func collectLegalMoves(pos *chess.Position) []legalMove {
	raw := pos.ValidMoves()
	moves := make([]legalMove, 0, len(raw))
	for i := range raw {
		m := raw[i]
		san := (chess.AlgebraicNotation{}).Encode(pos, &m)
		piece := pos.Board().Piece(m.S1()).Type()
		moves = append(moves, legalMove{
			move:    m,
			san:     san,
			key:     normalize(san).text,
			uci:     (chess.UCINotation{}).Encode(pos, &m),
			piece:   piece,
			from:    m.S1(),
			to:      m.S2(),
			promo:   m.Promo(),
			capture: m.HasTag(chess.Capture) || m.HasTag(chess.EnPassant),
		})
	}
	sort.Slice(moves, func(i, j int) bool {
		if moves[i].san == moves[j].san {
			return moves[i].uci < moves[j].uci
		}
		return moves[i].san < moves[j].san
	})
	return moves
}

func normalize(raw string) normalizedInput {
	s := strings.Join(strings.Fields(strings.TrimSpace(raw)), " ")

	for {
		before := s
		s = strings.TrimSpace(s)
		if strings.HasSuffix(strings.ToLower(s), "e.p.") {
			s = strings.TrimSpace(s[:len(s)-4])
		}
		s = strings.TrimRight(s, "!?")
		if s == before {
			break
		}
	}

	s = strings.ReplaceAll(s, "×", "x")

	// Castling shorthands are accepted as input but never as exact: the
	// canonical form is O-O / O-O-O with capital O and a hyphen.
	var shorthand, zeros bool
	if base, suffix := splitSuffix(s); base != "" {
		if normalized, ok, hasZero := normalizeCastlingGlyphs(base); ok && base != normalized {
			shorthand = true
			zeros = hasZero
			s = normalized + suffix
		}
	}

	// A leading b is a real file in b4 and bxc3, so only treat it as the
	// bishop letter when the next character cannot start a pawn move.
	if len(s) >= 2 {
		switch s[0] {
		case 'k', 'q', 'r', 'n', 'p':
			s = string(unicode.ToUpper(rune(s[0]))) + s[1:]
		case 'b':
			if s[1] >= 'a' && s[1] <= 'h' {
				s = "B" + s[1:]
			}
		}
	} else if len(s) == 1 {
		switch s[0] {
		case 'k', 'q', 'r', 'n', 'p':
			s = string(unicode.ToUpper(rune(s[0])))
		}
	}

	return normalizedInput{text: s, castlingShorthand: shorthand, castlingZeros: zeros}
}

func normalizeCastlingGlyphs(s string) (string, bool, bool) {
	var glyphs []byte
	zeros := false
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '-':
			if i == 0 || i == len(s)-1 || s[i-1] == '-' {
				return "", false, false
			}
		case '0':
			zeros = true
			glyphs = append(glyphs, s[i])
		case 'o', 'O':
			glyphs = append(glyphs, s[i])
		default:
			return "", false, false
		}
	}
	switch len(glyphs) {
	case 2:
		return "O-O", true, zeros
	case 3:
		return "O-O-O", true, zeros
	}
	return "", false, false
}

func (n normalizedInput) castlingExplanation(canonical string) string {
	if n.castlingZeros {
		return "Castling is written with the letter O and a hyphen — write " + canonical + "."
	}
	return "Castling is written with capital O and hyphens — write " + canonical + "."
}

// Normalize returns the spelling used for comparison.
func Normalize(typed string) string {
	return normalize(typed).text
}

// IsCompleteShape reports whether typed is a syntactically complete SAN,
// long-algebraic, or castling token. It does not decide legality.
func IsCompleteShape(typed string) bool {
	text := Normalize(typed)
	if text == "" {
		return false
	}
	if _, ok := castlingSide(text); ok {
		return true
	}
	return longPattern.MatchString(text) || sanPattern.MatchString(text)
}

func findExact(moves []legalMove, norm string) (legalMove, bool) {
	for _, lm := range moves {
		if lm.key == norm {
			return lm, true
		}
	}
	return legalMove{}, false
}

func findLongAlgebraic(moves []legalMove, norm string) (legalMove, bool) {
	parts := longPattern.FindStringSubmatch(norm)
	if parts == nil {
		return legalMove{}, false
	}
	from := chess.SquareFromString(parts[1])
	to := chess.SquareFromString(parts[2])
	if from == chess.NoSquare || to == chess.NoSquare {
		return legalMove{}, false
	}
	promo := chess.NoPieceType
	if parts[3] != "" {
		promo = pieceTypeFromLetter(parts[3][0])
		if promo == chess.NoPieceType {
			return legalMove{}, false
		}
	}
	for _, lm := range moves {
		if lm.from != from || lm.to != to {
			continue
		}
		if lm.promo != promo {
			continue
		}
		return lm, true
	}
	return legalMove{}, false
}

// diagnoseBAmbiguity handles the one genuinely ambiguous piece letter: a
// lowercase b at the start of a capture is the b-file pawn, but the player may
// have meant a bishop. When both captures are legal, ask which one was meant;
// when only the bishop can make it, accept that reading.
func diagnoseBAmbiguity(moves []legalMove, norm string) (Result, bool) {
	p, ok := parseSANComponents(norm)
	if !ok || p.piece != chess.Pawn || p.hasPieceLetter || !p.capture ||
		p.disambFile != 'b' || p.disambRank != 0 {
		return Result{}, false
	}
	// bxc8 without a promotion piece is incomplete, not a bishop capture.
	if !p.hasPromo {
		for _, lm := range moves {
			if lm.piece == chess.Pawn && lm.to == p.dest && lm.promo != chess.NoPieceType &&
				fileChar(lm.from.File()) == 'b' {
				return Result{}, false
			}
		}
	}

	pawnBase, _ := splitSuffix(norm)
	pawn, pawnOK := findReading(moves, pawnBase, p.dest, chess.Pawn, p.promo)
	bishop, bishopOK := findReading(moves, "B"+pawnBase[1:], p.dest, chess.Bishop, chess.NoPieceType)

	switch {
	case pawnOK && bishopOK:
		return Result{
			Outcome: Ambiguous,
			Explanation: "Both " + pawn.san + " and " + bishop.san +
				" are legal — play the b-pawn? [y/N]",
			Alternatives: []Result{
				readingResult(pawn, norm),
				bishopLetterResult(bishop),
			},
		}, true
	case !pawnOK && bishopOK:
		return bishopLetterResult(bishop), true
	}
	return Result{}, false
}

// findReading matches a legal move by its SAN without the check suffix.
func findReading(moves []legalMove, base string, dest chess.Square, piece, promo chess.PieceType) (legalMove, bool) {
	for _, lm := range moves {
		if lm.piece != piece || lm.to != dest || lm.promo != promo || !lm.capture {
			continue
		}
		if lmBase, _ := splitSuffix(lm.san); lmBase == base {
			return lm, true
		}
	}
	return legalMove{}, false
}

func readingResult(lm legalMove, typed string) Result {
	_, suffixIn := splitSuffix(typed)
	if res, ok := suffixResult(lm, suffixIn); ok {
		return res
	}
	return exactResult(lm)
}

func bishopLetterResult(bishop legalMove) Result {
	return inexactResult(bishop, PieceLetter,
		"Lowercase b is the b-pawn — write "+bishop.san+" for the bishop.")
}

func diagnoseDisambiguation(moves []legalMove, norm string) (Result, bool) {
	candidates := disambiguationCandidates(moves, norm)
	if len(candidates) == 0 {
		baseIn, _ := splitSuffix(norm)
		for _, lm := range moves {
			if !hasDisambiguation(lm.san) {
				continue
			}
			baseReduced, _ := splitSuffix(reduceDisambiguation(lm.san))
			if baseReduced == baseIn {
				candidates = append(candidates, lm)
			}
		}
	}
	if len(candidates) == 0 {
		return Result{}, false
	}

	suggestion := joinSANs(candidates)
	var explanation string
	if len(candidates) == 1 {
		explanation = "That move needs a disambiguator — write " + describeMove(candidates[0]) + "."
	} else {
		subject := "multiple " + plural(pieceName(candidates[0].piece))
		if len(candidates) == 2 {
			subject = "both " + plural(pieceName(candidates[0].piece))
		}
		verb := "reach"
		if candidates[0].capture {
			verb = "capture"
		}
		parts := make([]string, len(candidates))
		for i, lm := range candidates {
			parts[i] = describeMove(lm)
		}
		explanation = "Ambiguous — " + subject + " can " + verb + " " + candidates[0].to.String() +
			". Write " + strings.Join(parts, " or ") + "."
	}
	return rejectedResult(DisambiguationMissing, suggestion, explanation), true
}

func diagnoseDisambiguationWrong(moves []legalMove, norm string) (Result, bool) {
	p, ok := parseSANComponents(norm)
	if !ok || p.piece == chess.Pawn || !p.hasPieceLetter {
		return Result{}, false
	}
	if p.disambFile == 0 && p.disambRank == 0 {
		return Result{}, false
	}

	var sameDest []legalMove
	for _, lm := range moves {
		if lm.piece == p.piece && lm.to == p.dest {
			sameDest = append(sameDest, lm)
		}
	}
	if len(sameDest) == 0 {
		return Result{}, false
	}

	var matchingSource []legalMove
	for _, lm := range sameDest {
		if p.disambFile != 0 && fileChar(lm.from.File()) != p.disambFile {
			continue
		}
		if p.disambRank != 0 && rankChar(lm.from.Rank()) != p.disambRank {
			continue
		}
		matchingSource = append(matchingSource, lm)
	}

	if len(matchingSource) == 0 {
		suggestion := joinSANs(sameDest)
		explanation := "No " + pieceName(p.piece) + " on " + disambiguationWords(p.disambFile, p.disambRank) +
			" can reach " + p.dest.String() + ". Legal: " + suggestion + "."
		return rejectedResult(DisambiguationWrong, suggestion, explanation), true
	}

	if len(matchingSource) > 1 {
		suggestion := joinSANs(matchingSource)
		return rejectedResult(DisambiguationWrong, suggestion,
			"That disambiguator is not enough — write "+suggestion+"."), true
	}

	lm := matchingSource[0]
	if stripDisambiguationAndSuffix(norm) == stripDisambiguationAndSuffix(lm.san) {
		if hasDisambiguation(lm.san) {
			return inexactResult(lm, DisambiguationWrong,
				"Use "+lm.san+" — that is the "+lm.from.String()+" "+pieceName(lm.piece)+"."), true
		}
		return inexactResult(lm, DisambiguationWrong,
			"Only one "+pieceName(lm.piece)+" can reach "+p.dest.String()+" — write "+lm.san+"."), true
	}

	return Result{}, false
}

func diagnoseSuffix(moves []legalMove, norm string) (Result, bool) {
	baseIn, suffixIn := splitSuffix(norm)
	for _, lm := range moves {
		baseCanon, _ := splitSuffix(lm.san)
		if baseIn != baseCanon {
			continue
		}
		if res, ok := suffixResult(lm, suffixIn); ok {
			return res, true
		}
	}
	return Result{}, false
}

func suffixResult(lm legalMove, suffixIn string) (Result, bool) {
	_, suffixCanon := splitSuffix(lm.san)
	if suffixIn == suffixCanon {
		return Result{}, false
	}
	class := CheckSuffix
	var explanation string
	switch {
	case suffixCanon == "#" && suffixIn != "#":
		class = MateSuffix
		explanation = "That is checkmate — write " + lm.san + "."
	case suffixIn == "#":
		class = MateSuffix
		explanation = "That is not checkmate — write " + lm.san + "."
	case suffixCanon == "+" && suffixIn == "":
		explanation = "That is check — write " + lm.san + "."
	case suffixIn == "+" && suffixCanon == "":
		explanation = "That is not check — write " + lm.san + "."
	default:
		explanation = "Write " + lm.san + "."
	}
	return inexactResult(lm, class, explanation), true
}

func diagnosePawnShorthand(moves []legalMove, norm string) (Result, bool) {
	p, ok := parseSANComponents(norm)
	if !ok || p.piece != chess.Pawn || p.hasPieceLetter || p.capture || p.hasPromo {
		return Result{}, false
	}
	if p.disambFile == 0 || p.disambRank != 0 {
		return Result{}, false
	}
	if fileChar(p.dest.File()) == p.disambFile {
		return Result{}, false
	}

	var candidates []legalMove
	for _, lm := range moves {
		if lm.piece != chess.Pawn || !lm.capture || lm.promo != chess.NoPieceType {
			continue
		}
		if fileChar(lm.from.File()) != p.disambFile || lm.to != p.dest {
			continue
		}
		candidates = append(candidates, lm)
	}
	if len(candidates) != 1 {
		return Result{}, false
	}

	lm := candidates[0]
	return inexactResult(lm, PawnCaptureShorthand,
		"Pawn captures use an x — write "+lm.san+"."), true
}

func diagnosePromotionSyntax(moves []legalMove, norm string) (Result, bool) {
	p, ok := parseSANComponents(norm)
	if !ok || p.piece != chess.Pawn || p.hasPieceLetter {
		return Result{}, false
	}

	if p.hasPromo {
		if p.promoHasEquals && !p.promoLower {
			return Result{}, false
		}
		var candidates []legalMove
		for _, lm := range moves {
			if lm.piece != chess.Pawn || lm.promo != p.promo || lm.to != p.dest {
				continue
			}
			if !pawnSourceMatches(lm, p) {
				continue
			}
			candidates = append(candidates, lm)
		}
		if len(candidates) == 1 {
			lm := candidates[0]
			explanation := "Promotion takes an equals sign — write " + lm.san + "."
			if p.promoLower && p.promoHasEquals {
				explanation = "Promotion pieces are uppercase — write " + lm.san + "."
			} else if p.promoLower {
				explanation = "Promotion takes = and an uppercase piece — write " + lm.san + "."
			}
			return inexactResult(lm, PromotionSyntax, explanation), true
		}
		return Result{}, false
	}

	var candidates []legalMove
	for _, lm := range moves {
		if lm.piece != chess.Pawn || lm.promo == chess.NoPieceType || lm.to != p.dest {
			continue
		}
		if !pawnSourceMatches(lm, p) {
			continue
		}
		candidates = append(candidates, lm)
	}
	if len(candidates) == 0 {
		return Result{}, false
	}

	suggestion := promotionSuggestions(candidates)
	return rejectedResult(PromotionSyntax, suggestion,
		"Promotion needs a piece — write "+suggestion+"."), true
}

func diagnoseCaptureMarker(moves []legalMove, norm string) (Result, bool) {
	p, ok := parseSANComponents(norm)
	if !ok || p.piece == chess.Pawn {
		return Result{}, false
	}

	var candidates []legalMove
	for _, lm := range moves {
		if lm.piece != p.piece || lm.to != p.dest || lm.promo != p.promo {
			continue
		}
		if !sourceMatchesDisambiguation(lm, p) {
			continue
		}
		if lm.capture == p.capture {
			continue
		}
		candidates = append(candidates, lm)
	}
	if len(candidates) == 0 {
		return Result{}, false
	}
	if len(candidates) > 1 {
		parts := make([]string, len(candidates))
		for i, lm := range candidates {
			parts[i] = describeMove(lm)
		}
		suggestion := joinSANs(candidates)
		explanation := "Ambiguous — several " + plural(pieceName(p.piece)) + " can capture " +
			p.dest.String() + ". Write " + strings.Join(parts, " or ") + "."
		if p.capture && !candidates[0].capture {
			explanation = "Ambiguous — several " + plural(pieceName(p.piece)) + " can reach " +
				p.dest.String() + ", but none captures there. Write " + strings.Join(parts, " or ") + "."
		}
		return rejectedResult(DisambiguationMissing, suggestion, explanation), true
	}

	lm := candidates[0]
	explanation := "That move does not capture — write " + lm.san + "."
	if lm.capture {
		explanation = "That move captures — write " + lm.san + "."
	}
	return inexactResult(lm, CaptureMarker, explanation), true
}

func diagnoseRankFileConfusion(moves []legalMove, norm string) (Result, bool) {
	transposed, ok := transposeRankFileConfusion(norm)
	if !ok {
		return Result{}, false
	}

	baseTransposed, _ := splitSuffix(transposed)
	for _, lm := range moves {
		baseCanon, _ := splitSuffix(lm.san)
		if baseCanon == baseTransposed {
			return inexactResult(lm, RankFileConfusion,
				"Squares are written file then rank — write "+lm.san+"."), true
		}
	}
	if lm, ok := findLongAlgebraic(moves, transposed); ok {
		return inexactResult(lm, RankFileConfusion,
			"Squares are written file then rank — write "+lm.san+"."), true
	}
	return Result{}, false
}

func diagnoseCastling(moves []legalMove, norm string) (Result, bool) {
	side, ok := castlingSide(norm)
	if !ok {
		return Result{}, false
	}
	if lm, ok := findCastling(moves, side); ok {
		return inexactResult(lm, CheckSuffix, "Write "+lm.san+"."), true
	}

	other := byte('Q')
	if side == 'Q' {
		other = 'K'
	}
	if lm, ok := findCastling(moves, other); ok {
		otherName := "kingside"
		if other == 'Q' {
			otherName = "queenside"
		}
		return rejectedResult(CastlingOrder, lm.san,
			"Only "+otherName+" castling is legal here — write "+lm.san+"."), true
	}

	return rejectedResult(ChessError, "", "Castling is not legal in this position."), true
}

func diagnoseTypo(moves []legalMove, norm string) (Result, bool) {
	p, hasPieceLetter := parseSANComponents(norm)
	var candidates []legalMove
	for _, lm := range moves {
		if hasPieceLetter && p.hasPieceLetter && isPieceLetterVariantParsed(p, lm) {
			continue
		}
		if damerauDistanceOne(norm, lm.san) {
			candidates = append(candidates, lm)
		}
	}
	if len(candidates) != 1 {
		return Result{}, false
	}

	lm := candidates[0]
	return correctedResult(lm, "Did you mean "+lm.san+"? Corrected."), true
}

func diagnosePieceLetter(moves []legalMove, norm string) (Result, bool) {
	p, ok := parseSANComponents(norm)
	if !ok || !p.hasPieceLetter {
		return Result{}, false
	}

	var candidates []legalMove
	for _, lm := range moves {
		if isPieceLetterVariantParsed(p, lm) {
			candidates = append(candidates, lm)
		}
	}

	if len(candidates) == 0 {
		if p.piece == chess.Pawn {
			return rejectedResult(PieceLetter, "", "Pawns do not take a P in algebraic notation."), true
		}
		return Result{}, false
	}

	suggestion := joinSANs(candidates)
	var explanation string
	if len(candidates) == 1 {
		lm := candidates[0]
		if p.piece == chess.Pawn {
			explanation = "Pawns do not take a P — write " + lm.san + "."
		} else {
			explanation = lm.to.String() + " is a " + pieceName(lm.piece) + " move, not a " +
				pieceName(p.piece) + " move — write " + lm.san + "."
		}
	} else {
		explanation = "That is not a " + pieceName(p.piece) + " move — write " + suggestion + "."
	}
	return rejectedResult(PieceLetter, suggestion, explanation), true
}

func diagnoseFallback(pos *chess.Position, moves []legalMove, norm, typed string) Result {
	if norm == "" || strings.TrimSpace(typed) == "" {
		return rejectedResult(Unknown, "", "Type a move in standard algebraic notation.")
	}
	if len(moves) == 0 {
		return rejectedResult(ChessError, "", "No legal moves in this position.")
	}
	if side, ok := castlingSide(norm); ok {
		return rejectedResult(ChessError, "", "You cannot castle "+sideName(side)+" in this position.")
	}
	if parts := longPattern.FindStringSubmatch(norm); parts != nil {
		from := chess.SquareFromString(parts[1])
		suggestion := ""
		if from != chess.NoSquare {
			suggestion = joinSANs(legalMovesFrom(moves, from))
		}
		explanation := "No legal move from " + parts[1] + " to " + parts[2] + "."
		if suggestion != "" {
			explanation += " Legal moves from " + parts[1] + ": " + suggestion + "."
		}
		return rejectedResult(ChessError, suggestion, explanation)
	}

	p, ok := parseSANComponents(norm)
	if !ok {
		return rejectedResult(Unknown, "", "That is not standard algebraic notation.")
	}

	var explanation string
	onDest := pos.Board().Piece(p.dest)
	if onDest != chess.NoPiece && onDest.Color() == pos.Turn() {
		explanation = p.dest.String() + " is occupied by your " + pieceName(onDest.Type()) + "."
	} else if p.piece == chess.Pawn && p.capture {
		explanation = "No pawn can capture on " + p.dest.String() + "."
	} else {
		explanation = "No legal " + pieceName(p.piece) + " move to " + p.dest.String() + "."
	}

	suggestionMoves := legalMovesForPiece(moves, p.piece)
	suggestion := joinSANs(suggestionMoves)
	if suggestion != "" {
		explanation += " Legal " + pieceName(p.piece) + " moves: " + suggestion + "."
	}
	return rejectedResult(ChessError, suggestion, explanation)
}

func parseSANComponents(s string) (moveParts, bool) {
	parts := sanPattern.FindStringSubmatch(s)
	if parts == nil {
		return moveParts{}, false
	}

	p := moveParts{}
	if parts[1] != "" {
		p.pieceCh = parts[1][0]
		p.hasPieceLetter = true
		p.piece = pieceTypeFromLetter(p.pieceCh)
	} else {
		p.piece = chess.Pawn
	}
	if parts[2] != "" {
		p.disambFile = parts[2][0]
	}
	if parts[3] != "" {
		p.disambRank = parts[3][0]
	}
	p.capture = parts[4] == "x"

	dest := chess.SquareFromString(parts[5])
	if dest == chess.NoSquare {
		return moveParts{}, false
	}
	p.dest = dest

	if parts[6] != "" {
		p.hasPromo = true
		raw := parts[6]
		if raw[0] == '=' {
			p.promoHasEquals = true
			raw = raw[1:]
		}
		p.promoCh = raw[0]
		p.promoLower = p.promoCh >= 'a' && p.promoCh <= 'z'
		p.promo = pieceTypeFromLetter(p.promoCh)
		if p.promo != chess.Knight && p.promo != chess.Bishop &&
			p.promo != chess.Rook && p.promo != chess.Queen {
			return moveParts{}, false
		}
	}

	p.suffix = parts[7]
	return p, true
}

func pieceTypeFromLetter(b byte) chess.PieceType {
	switch unicode.ToUpper(rune(b)) {
	case 'K':
		return chess.King
	case 'Q':
		return chess.Queen
	case 'R':
		return chess.Rook
	case 'B':
		return chess.Bishop
	case 'N':
		return chess.Knight
	case 'P':
		return chess.Pawn
	}
	return chess.NoPieceType
}

func disambiguationCandidates(moves []legalMove, norm string) []legalMove {
	var candidates []legalMove
	for _, lm := range moves {
		if reduceDisambiguation(lm.san) == norm {
			candidates = append(candidates, lm)
		}
	}
	return candidates
}

func reduceDisambiguation(san string) string {
	p, ok := parseSANComponents(san)
	if !ok || p.piece == chess.Pawn {
		return san
	}
	if p.disambFile == 0 && p.disambRank == 0 {
		return san
	}

	var b strings.Builder
	b.WriteByte(p.pieceCh)
	if p.capture {
		b.WriteByte('x')
	}
	b.WriteString(p.dest.String())
	if p.hasPromo {
		b.WriteByte('=')
		b.WriteByte(byte(unicode.ToUpper(rune(p.promoCh))))
	}
	b.WriteString(p.suffix)
	return b.String()
}

func stripDisambiguationAndSuffix(s string) string {
	base, _ := splitSuffix(s)
	p, ok := parseSANComponents(base)
	if !ok || p.piece == chess.Pawn {
		return base
	}

	var b strings.Builder
	if p.hasPieceLetter {
		b.WriteByte(p.pieceCh)
	}
	if p.capture {
		b.WriteByte('x')
	}
	b.WriteString(p.dest.String())
	if p.hasPromo {
		b.WriteByte('=')
		b.WriteByte(byte(unicode.ToUpper(rune(p.promoCh))))
	}
	return b.String()
}

func hasDisambiguation(san string) bool {
	p, ok := parseSANComponents(san)
	return ok && (p.disambFile != 0 || p.disambRank != 0)
}

func isCastling(lm legalMove) bool {
	return lm.move.HasTag(chess.KingSideCastle) || lm.move.HasTag(chess.QueenSideCastle)
}

func castlingSide(s string) (byte, bool) {
	base, _ := splitSuffix(s)
	switch base {
	case "O-O":
		return 'K', true
	case "O-O-O":
		return 'Q', true
	}
	return 0, false
}

func findCastling(moves []legalMove, side byte) (legalMove, bool) {
	for _, lm := range moves {
		if side == 'K' && lm.move.HasTag(chess.KingSideCastle) {
			return lm, true
		}
		if side == 'Q' && lm.move.HasTag(chess.QueenSideCastle) {
			return lm, true
		}
	}
	return legalMove{}, false
}

func sideName(side byte) string {
	if side == 'Q' {
		return "queenside"
	}
	return "kingside"
}

func splitSuffix(s string) (string, string) {
	if s == "" {
		return "", ""
	}
	switch s[len(s)-1] {
	case '+', '#':
		return s[:len(s)-1], s[len(s)-1:]
	}
	return s, ""
}

func transposeRankFileConfusion(s string) (string, bool) {
	if parts := bareRankFilePattern.FindStringSubmatch(s); parts != nil {
		return parts[2] + parts[1] + parts[3], true
	}
	if parts := longRankFilePattern.FindStringSubmatch(s); parts != nil {
		return transposeSquare(parts[1]) + transposeSquare(parts[2]) + parts[3] + parts[4], true
	}
	if parts := pieceRankFilePattern.FindStringSubmatch(s); parts != nil {
		return parts[1] + parts[2] + transposeSquare(parts[3]) + parts[4] + parts[5], true
	}
	return "", false
}

func transposeSquare(s string) string {
	return s[1:2] + s[0:1]
}

func isPieceLetterVariantParsed(p moveParts, lm legalMove) bool {
	q, ok := parseSANComponents(lm.san)
	if !ok {
		return false
	}
	if p.dest != q.dest {
		return false
	}
	if p.hasPromo != q.hasPromo || p.promo != q.promo {
		return false
	}
	if writtenPieceLetter(p) == writtenPieceLetter(q) {
		return false
	}
	return sourceMatchesDisambiguation(lm, p)
}

func writtenPieceLetter(p moveParts) byte {
	if p.hasPieceLetter {
		return p.pieceCh
	}
	return 0
}

func sourceMatchesDisambiguation(lm legalMove, p moveParts) bool {
	if p.disambFile != 0 && fileChar(lm.from.File()) != p.disambFile {
		return false
	}
	if p.disambRank != 0 && rankChar(lm.from.Rank()) != p.disambRank {
		return false
	}
	return true
}

func pawnSourceMatches(lm legalMove, p moveParts) bool {
	if lm.piece != chess.Pawn {
		return false
	}
	if p.disambRank != 0 && rankChar(lm.from.Rank()) != p.disambRank {
		return false
	}
	if p.disambFile != 0 {
		return fileChar(lm.from.File()) == p.disambFile
	}
	if p.capture {
		return false
	}
	return lm.from.File() == lm.to.File()
}

func damerauDistanceOne(a, b string) bool {
	if a == b {
		return false
	}
	la, lb := len(a), len(b)
	if la-lb > 1 || lb-la > 1 {
		return false
	}

	if la == lb {
		var diff []int
		for i := 0; i < la; i++ {
			if a[i] != b[i] {
				diff = append(diff, i)
			}
		}
		if len(diff) == 1 {
			return true
		}
		return len(diff) == 2 &&
			diff[1] == diff[0]+1 &&
			a[diff[0]] == b[diff[1]] &&
			a[diff[1]] == b[diff[0]]
	}

	shorter, longer := a, b
	if la > lb {
		shorter, longer = b, a
	}
	i, j := 0, 0
	skipped := false
	for i < len(shorter) && j < len(longer) {
		if shorter[i] == longer[j] {
			i++
			j++
			continue
		}
		if skipped {
			return false
		}
		skipped = true
		j++
	}
	return true
}

func legalMovesForPiece(moves []legalMove, piece chess.PieceType) []legalMove {
	var out []legalMove
	for _, lm := range moves {
		if lm.piece == piece {
			out = append(out, lm)
		}
	}
	return out
}

func legalMovesFrom(moves []legalMove, from chess.Square) []legalMove {
	var out []legalMove
	for _, lm := range moves {
		if lm.from == from {
			out = append(out, lm)
		}
	}
	return out
}

func joinSANs(moves []legalMove) string {
	parts := make([]string, len(moves))
	for i, lm := range moves {
		parts[i] = lm.san
	}
	return strings.Join(parts, " or ")
}

func promotionSuggestions(moves []legalMove) string {
	order := map[byte]int{'Q': 0, 'R': 1, 'B': 2, 'N': 3}
	sorted := append([]legalMove(nil), moves...)
	sort.SliceStable(sorted, func(i, j int) bool {
		return order[promoLetter(sorted[i])] < order[promoLetter(sorted[j])]
	})
	return joinSANs(sorted)
}

func promoLetter(lm legalMove) byte {
	switch lm.promo {
	case chess.Queen:
		return 'Q'
	case chess.Rook:
		return 'R'
	case chess.Bishop:
		return 'B'
	case chess.Knight:
		return 'N'
	}
	return 0
}

func describeMove(lm legalMove) string {
	return lm.san + " (the " + lm.from.String() + " " + pieceName(lm.piece) + ")"
}

func disambiguationWords(file, rank byte) string {
	switch {
	case file != 0 && rank != 0:
		return string([]byte{file, rank})
	case file != 0:
		return "the " + string([]byte{file}) + "-file"
	case rank != 0:
		return "rank " + string([]byte{rank})
	}
	return "that square"
}

func pieceName(piece chess.PieceType) string {
	switch piece {
	case chess.King:
		return "king"
	case chess.Queen:
		return "queen"
	case chess.Rook:
		return "rook"
	case chess.Bishop:
		return "bishop"
	case chess.Knight:
		return "knight"
	case chess.Pawn:
		return "pawn"
	}
	return "piece"
}

func plural(name string) string {
	switch name {
	case "bishop":
		return "bishops"
	case "pawn":
		return "pawns"
	}
	return name + "s"
}

func fileChar(f chess.File) byte {
	return byte('a') + byte(f)
}

func rankChar(r chess.Rank) byte {
	return byte('1') + byte(r)
}

func exactResult(lm legalMove) Result {
	m := lm.move
	return Result{
		Outcome:      Exact,
		Move:         &m,
		CanonicalSAN: lm.san,
		Explanation:  "Canonical.",
	}
}

func inexactResult(lm legalMove, class ErrorClass, explanation string) Result {
	m := lm.move
	return Result{
		Outcome:      Inexact,
		Move:         &m,
		CanonicalSAN: lm.san,
		Class:        class,
		Suggestion:   lm.san,
		Explanation:  explanation,
	}
}

func correctedResult(lm legalMove, explanation string) Result {
	m := lm.move
	return Result{
		Outcome:      Corrected,
		Move:         &m,
		CanonicalSAN: lm.san,
		Class:        FuzzyTypo,
		Suggestion:   lm.san,
		Explanation:  explanation,
	}
}

func rejectedResult(class ErrorClass, suggestion, explanation string) Result {
	return Result{
		Outcome:     Rejected,
		Class:       class,
		Suggestion:  suggestion,
		Explanation: explanation,
	}
}
