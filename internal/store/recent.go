package store

import (
	"fmt"

	"github.com/patrix/chess-scribe/internal/san"
)

type Replay struct {
	FEN   string
	UCI   string
	SAN   string
	Class san.ErrorClass
}

func (s *Store) RecentErrors(limit int) ([]Replay, error) {
	if limit <= 0 {
		limit = 10
	}
	rows, err := s.db.Query(
		`SELECT r.fen_before, a.resolved_uci, COALESCE(a.canonical_san, ''), COALESCE(r.error_class, '')
		 FROM submission r
		 JOIN submission a ON a.session_id = r.session_id AND a.ply = r.ply
		   AND a.id = (
		     SELECT MIN(a2.id) FROM submission a2
		     WHERE a2.session_id = r.session_id AND a2.ply = r.ply
		       AND a2.id > r.id AND a2.resolved_uci IS NOT NULL
		   )
		 WHERE r.outcome = 'rejected'
		 ORDER BY r.id DESC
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
