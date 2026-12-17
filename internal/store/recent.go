package store

import (
	"database/sql"
	"fmt"

	"github.com/patrix/chess-scribe/internal/san"
)

type Replay struct {
	FEN   string
	UCI   string
	SAN   string
	Class san.ErrorClass
}

// SessionReplayable reports whether a session recorded a mistake that can be
// replayed: a guessed move that the app could resolve, not a pure rejection.
func (s *Store) SessionReplayable(sessionID int64) (bool, error) {
	return sessionReplayable(s.db, sessionID)
}

func sessionReplayable(q queryer, sessionID int64) (bool, error) {
	var found int
	err := q.QueryRow(
		`SELECT 1 FROM submission r
		 WHERE r.session_id = ? AND (
		   (r.outcome <> 'exact' AND r.outcome <> 'rejected' AND r.resolved_uci IS NOT NULL)
		   OR (r.outcome = 'rejected' AND EXISTS (
		     SELECT 1 FROM submission a
		     WHERE a.session_id = r.session_id AND a.ply = r.ply
		       AND a.id > r.id AND a.resolved_uci IS NOT NULL
		   ))
		 )
		 LIMIT 1`,
		sessionID,
	).Scan(&found)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("store: session replayable: %w", err)
	}
	return true, nil
}

func (s *Store) RecentErrors(limit int) ([]Replay, error) {
	if limit <= 0 {
		limit = 10
	}
	rows, err := s.db.Query(
		`SELECT fen_before, resolved_uci, canonical_san, error_class
		 FROM (
		   SELECT id, fen_before, resolved_uci, COALESCE(canonical_san, '') AS canonical_san,
		          COALESCE(error_class, '') AS error_class
		   FROM submission
		   WHERE outcome <> 'exact' AND outcome <> 'rejected' AND resolved_uci IS NOT NULL
		   UNION ALL
		   SELECT r.id, r.fen_before, a.resolved_uci, COALESCE(a.canonical_san, ''),
		          COALESCE(r.error_class, '')
		   FROM submission r
		   JOIN submission a ON a.session_id = r.session_id AND a.ply = r.ply
		     AND a.id = (
		       SELECT MIN(a2.id) FROM submission a2
		       WHERE a2.session_id = r.session_id AND a2.ply = r.ply
		         AND a2.id > r.id AND a2.resolved_uci IS NOT NULL
		     )
		   WHERE r.outcome = 'rejected'
		 )
		 ORDER BY id DESC
		 LIMIT ?`,
		limit*20,
	)
	if err != nil {
		return nil, fmt.Errorf("store: recent errors: %w", err)
	}
	defer rows.Close()

	seen := make(map[string]bool, limit)
	var replays []Replay
	for rows.Next() {
		var replay Replay
		var class string
		if err := rows.Scan(&replay.FEN, &replay.UCI, &replay.SAN, &class); err != nil {
			return nil, fmt.Errorf("store: scan recent error: %w", err)
		}
		if seen[replay.FEN] {
			continue
		}
		seen[replay.FEN] = true
		replay.Class = san.ErrorClass(class)
		replays = append(replays, replay)
		if len(replays) == limit {
			break
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate recent errors: %w", err)
	}
	return replays, nil
}
