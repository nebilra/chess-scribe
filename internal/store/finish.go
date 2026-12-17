package store

import (
	"fmt"

	"github.com/patrix/chess-scribe/internal/drill"
	"github.com/patrix/chess-scribe/internal/san"
)

// GameFinish is the outcome of closing a game session.
type GameFinish struct {
	Result     string
	Summary    Summary
	Replayable bool
}

// FinishGame closes a game session, computes its submission summary, and
// reports whether its mistakes can be replayed, all in one transaction.
func (s *Store) FinishGame(sessionID int64, result string, strikes int) (GameFinish, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return GameFinish{}, fmt.Errorf("store: begin game finish: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(
		`UPDATE session SET ended_at = ?, result = ?, strikes = ? WHERE id = ?`,
		now(), nullIfEmpty(result), strikes, sessionID,
	); err != nil {
		return GameFinish{}, fmt.Errorf("store: finish game: %w", err)
	}
	summary, err := summaryOf(tx, sessionID)
	if err != nil {
		return GameFinish{}, err
	}
	replayable, err := sessionReplayable(tx, sessionID)
	if err != nil {
		return GameFinish{}, err
	}
	if err := tx.Commit(); err != nil {
		return GameFinish{}, fmt.Errorf("store: commit game finish: %w", err)
	}
	return GameFinish{
		Result:     result,
		Summary:    summary,
		Replayable: replayable,
	}, nil
}

// FinishDrill closes a drill session and returns the set summary computed
// from its recorded submissions.
func (s *Store) FinishDrill(sessionID int64) (drill.Summary, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return drill.Summary{}, fmt.Errorf("store: begin drill finish: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(
		`UPDATE session SET ended_at = ?, result = ? WHERE id = ?`,
		now(), nil, sessionID,
	); err != nil {
		return drill.Summary{}, fmt.Errorf("store: finish drill: %w", err)
	}
	rows, err := tx.Query(
		`SELECT outcome, COALESCE(error_class, ''), COALESCE(ms_total, 0)
		 FROM submission WHERE session_id = ? ORDER BY ply, id`,
		sessionID,
	)
	if err != nil {
		return drill.Summary{}, fmt.Errorf("store: read drill submissions: %w", err)
	}
	var attempts []drill.Attempt
	for rows.Next() {
		var outcome, class string
		var ms int
		if err := rows.Scan(&outcome, &class, &ms); err != nil {
			_ = rows.Close()
			return drill.Summary{}, fmt.Errorf("store: scan drill submission: %w", err)
		}
		attempts = append(attempts, drill.Attempt{
			Outcome: san.Outcome(outcome),
			Class:   san.ErrorClass(class),
			MS:      ms,
		})
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return drill.Summary{}, fmt.Errorf("store: iterate drill submissions: %w", err)
	}
	if err := rows.Close(); err != nil {
		return drill.Summary{}, fmt.Errorf("store: close drill submissions: %w", err)
	}
	summary := drill.Summarize(attempts)
	if err := tx.Commit(); err != nil {
		return drill.Summary{}, fmt.Errorf("store: commit drill finish: %w", err)
	}
	return summary, nil
}
