package store

import (
	"database/sql"
	"fmt"
	"time"
)

const dailyLayout = "2006-01-02"

// DailyRun returns the scored daily sheet for a date, or nil when the day has
// not been played.
func (s *Store) DailyRun(date string) (*SprintRun, error) {
	if _, err := time.Parse(dailyLayout, date); err != nil {
		return nil, fmt.Errorf("store: daily date %q: %w", date, err)
	}
	var run SprintRun
	var startedAt string
	err := s.db.QueryRow(
		`SELECT id, started_at, duration_seconds, score, exact, misses, best_streak
		 FROM sprint_run WHERE daily_date = ?`,
		date,
	).Scan(&run.ID, &startedAt, &run.Duration, &run.Score, &run.Exact, &run.Misses, &run.BestStreak)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("store: daily run: %w", err)
	}
	if parsed, err := time.Parse(time.RFC3339Nano, startedAt); err == nil {
		run.StartedAt = parsed
	}
	run.DailyDate = date
	return &run, nil
}

// DailyStreak counts consecutive daily sheets ending today, or ending
// yesterday when today has not been played yet.
func (s *Store) DailyStreak(today string) (int, error) {
	date, err := time.Parse(dailyLayout, today)
	if err != nil {
		return 0, fmt.Errorf("store: daily streak date %q: %w", today, err)
	}
	rows, err := s.db.Query(
		`SELECT daily_date FROM sprint_run
		 WHERE daily_date IS NOT NULL AND daily_date <= ?
		 ORDER BY daily_date DESC LIMIT 4000`,
		today,
	)
	if err != nil {
		return 0, fmt.Errorf("store: daily streak: %w", err)
	}
	defer rows.Close()
	played := make(map[string]bool)
	for rows.Next() {
		var day string
		if err := rows.Scan(&day); err != nil {
			return 0, fmt.Errorf("store: scan daily streak: %w", err)
		}
		played[day] = true
	}
	if err := rows.Err(); err != nil {
		return 0, fmt.Errorf("store: iterate daily streak: %w", err)
	}

	start := date
	if !played[start.Format(dailyLayout)] {
		start = start.AddDate(0, 0, -1)
	}
	streak := 0
	for played[start.Format(dailyLayout)] {
		streak++
		start = start.AddDate(0, 0, -1)
	}
	return streak, nil
}

// DailyBest returns the highest recorded daily score.
func (s *Store) DailyBest() (int, error) {
	var score int
	if err := s.db.QueryRow(
		`SELECT COALESCE(MAX(score), 0) FROM sprint_run WHERE daily_date IS NOT NULL`,
	).Scan(&score); err != nil {
		return 0, fmt.Errorf("store: daily best: %w", err)
	}
	return score, nil
}
