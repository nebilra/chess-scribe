package store

import (
	"database/sql"
	"errors"
	"fmt"
	"time"
)

const dailyLayout = "2006-01-02"

// ErrDailyAlreadyScored is returned when a date's daily sheet already exists.
var ErrDailyAlreadyScored = errors.New("today's sheet is already scored")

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
	return dailyStreak(s.db, today)
}

func dailyStreak(q queryer, today string) (int, error) {
	date, err := time.Parse(dailyLayout, today)
	if err != nil {
		return 0, fmt.Errorf("store: daily streak date %q: %w", today, err)
	}
	rows, err := q.Query(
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
	return dailyBest(s.db)
}

func dailyBest(q queryer) (int, error) {
	var score int
	if err := q.QueryRow(
		`SELECT COALESCE(MAX(score), 0) FROM sprint_run WHERE daily_date IS NOT NULL`,
	).Scan(&score); err != nil {
		return 0, fmt.Errorf("store: daily best: %w", err)
	}
	return score, nil
}

// DailyFinish is the outcome of scoring a daily sheet.
type DailyFinish struct {
	Run     SprintRun
	Streak  int
	Best    int
	NewBest bool
}

// FinishDaily records a daily sheet in one transaction and returns the streak
// and daily best that follow from it. A date can be scored only once.
func (s *Store) FinishDaily(run SprintRun) (DailyFinish, error) {
	if _, err := time.Parse(dailyLayout, run.DailyDate); err != nil {
		return DailyFinish{}, fmt.Errorf("store: daily date %q: %w", run.DailyDate, err)
	}
	tx, err := s.db.Begin()
	if err != nil {
		return DailyFinish{}, fmt.Errorf("store: begin daily finish: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var existing int
	err = tx.QueryRow(`SELECT 1 FROM sprint_run WHERE daily_date = ?`, run.DailyDate).Scan(&existing)
	if err == nil {
		return DailyFinish{}, ErrDailyAlreadyScored
	}
	if err != sql.ErrNoRows {
		return DailyFinish{}, fmt.Errorf("store: check daily run: %w", err)
	}
	previousBest, err := dailyBest(tx)
	if err != nil {
		return DailyFinish{}, err
	}
	stored, err := recordSprint(tx, run)
	if err != nil {
		return DailyFinish{}, err
	}
	streak, err := dailyStreak(tx, run.DailyDate)
	if err != nil {
		return DailyFinish{}, err
	}
	best, err := dailyBest(tx)
	if err != nil {
		return DailyFinish{}, err
	}
	if err := tx.Commit(); err != nil {
		return DailyFinish{}, fmt.Errorf("store: commit daily finish: %w", err)
	}
	return DailyFinish{
		Run:     stored,
		Streak:  streak,
		Best:    best,
		NewBest: run.Score > previousBest,
	}, nil
}
