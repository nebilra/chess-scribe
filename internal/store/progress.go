package store

import (
	"fmt"
	"sort"
	"time"

	"github.com/patrix/chess-scribe/internal/san"
)

type Metrics struct {
	Accepted       int
	Exact          int
	Errors         int
	DrillCount     int
	DrillMedianMS  int
	DrillSessions  int
	GamesCompleted int
	CleanSheets    int
	Classes        map[san.ErrorClass]int
}

// ModeStats is one game mode's activity in a window.
type ModeStats struct {
	Accepted    int
	Exact       int
	Errors      int
	Games       int
	CleanSheets int
}

func (m ModeStats) ExactRate() float64 {
	if m.Accepted == 0 {
		return 0
	}
	return float64(m.Exact) / float64(m.Accepted)
}

func (m ModeStats) ErrorsPer100() float64 {
	if m.Accepted == 0 {
		return 0
	}
	return float64(m.Errors) / float64(m.Accepted) * 100
}

type ModeMetrics struct {
	FreePlay   ModeStats
	ScoreSheet ModeStats
}

func (m Metrics) ExactRate() float64 {
	if m.Accepted == 0 {
		return 0
	}
	return float64(m.Exact) / float64(m.Accepted)
}

func (m Metrics) ErrorsPer100() float64 {
	if m.Accepted == 0 {
		return 0
	}
	return float64(m.Errors) / float64(m.Accepted) * 100
}

type Progress struct {
	Current      Metrics
	Previous     Metrics
	CurrentModes ModeMetrics
}

func (s *Store) Progress(now time.Time) (Progress, error) {
	now = now.UTC()
	from := now.AddDate(0, 0, -30)
	previousFrom := now.AddDate(0, 0, -60)
	current, err := s.windowMetrics(from, now)
	if err != nil {
		return Progress{}, err
	}
	previous, err := s.windowMetrics(previousFrom, from)
	if err != nil {
		return Progress{}, err
	}
	currentModes, err := s.windowModes(from, now)
	if err != nil {
		return Progress{}, err
	}
	return Progress{
		Current:      current,
		Previous:     previous,
		CurrentModes: currentModes,
	}, nil
}

func (s *Store) windowMetrics(from, to time.Time) (Metrics, error) {
	fromText := from.UTC().Format(time.RFC3339Nano)
	toText := to.UTC().Format(time.RFC3339Nano)
	metrics := Metrics{Classes: make(map[san.ErrorClass]int)}

	if err := s.db.QueryRow(
		`SELECT
		   COALESCE(SUM(CASE WHEN sub.resolved_uci IS NOT NULL THEN 1 ELSE 0 END), 0),
		   COALESCE(SUM(CASE WHEN sub.outcome = 'exact' THEN 1 ELSE 0 END), 0),
		   COALESCE(SUM(CASE WHEN sub.outcome <> 'exact' THEN 1 ELSE 0 END), 0)
		 FROM submission sub
		 JOIN session s ON s.id = sub.session_id
		 WHERE s.mode = 'play' AND sub.created_at >= ? AND sub.created_at < ?`,
		fromText, toText,
	).Scan(&metrics.Accepted, &metrics.Exact, &metrics.Errors); err != nil {
		return Metrics{}, fmt.Errorf("store: play metrics: %w", err)
	}

	if err := s.db.QueryRow(
		`SELECT COUNT(*) FROM session
		 WHERE mode = 'play' AND result IN ('win', 'loss', 'draw')
		   AND ended_at >= ? AND ended_at < ?`,
		fromText, toText,
	).Scan(&metrics.GamesCompleted); err != nil {
		return Metrics{}, fmt.Errorf("store: games completed: %w", err)
	}

	if err := s.db.QueryRow(
		`SELECT COUNT(*) FROM session
		 WHERE mode = 'play' AND variant = 'score-sheet' AND result = 'win'
		   AND strikes = 0 AND ended_at >= ? AND ended_at < ?`,
		fromText, toText,
	).Scan(&metrics.CleanSheets); err != nil {
		return Metrics{}, fmt.Errorf("store: clean sheets: %w", err)
	}

	if err := s.db.QueryRow(
		`SELECT COUNT(*) FROM session
		 WHERE mode = 'drill' AND started_at >= ? AND started_at < ?`,
		fromText, toText,
	).Scan(&metrics.DrillSessions); err != nil {
		return Metrics{}, fmt.Errorf("store: drill sessions: %w", err)
	}

	rows, err := s.db.Query(
		`SELECT sub.ms_total
		 FROM submission sub
		 JOIN session s ON s.id = sub.session_id
		 WHERE s.mode = 'drill' AND s.drill_type = 'transcribe'
		   AND sub.ms_total IS NOT NULL
		   AND sub.created_at >= ? AND sub.created_at < ?
		 ORDER BY sub.ms_total`,
		fromText, toText,
	)
	if err != nil {
		return Metrics{}, fmt.Errorf("store: drill times: %w", err)
	}
	var drillTimes []int
	for rows.Next() {
		var ms int
		if err := rows.Scan(&ms); err != nil {
			rows.Close()
			return Metrics{}, fmt.Errorf("store: scan drill time: %w", err)
		}
		drillTimes = append(drillTimes, ms)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return Metrics{}, fmt.Errorf("store: iterate drill times: %w", err)
	}
	rows.Close()
	metrics.DrillCount = len(drillTimes)
	metrics.DrillMedianMS = median(drillTimes)

	rows, err = s.db.Query(
		`SELECT sub.error_class, COUNT(*)
		 FROM submission sub
		 JOIN session s ON s.id = sub.session_id
		 WHERE s.mode = 'play' AND sub.outcome <> 'exact'
		   AND sub.error_class IS NOT NULL
		   AND sub.created_at >= ? AND sub.created_at < ?
		 GROUP BY sub.error_class`,
		fromText, toText,
	)
	if err != nil {
		return Metrics{}, fmt.Errorf("store: class metrics: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var class string
		var count int
		if err := rows.Scan(&class, &count); err != nil {
			return Metrics{}, fmt.Errorf("store: scan class metric: %w", err)
		}
		metrics.Classes[san.ErrorClass(class)] = count
	}
	if err := rows.Err(); err != nil {
		return Metrics{}, fmt.Errorf("store: iterate class metrics: %w", err)
	}
	return metrics, nil
}

func (s *Store) windowModes(from, to time.Time) (ModeMetrics, error) {
	fromText := from.UTC().Format(time.RFC3339Nano)
	toText := to.UTC().Format(time.RFC3339Nano)
	var modes ModeMetrics

	rows, err := s.db.Query(
		`SELECT
		   COALESCE(NULLIF(s.variant, ''), 'free'),
		   COALESCE(SUM(CASE WHEN sub.resolved_uci IS NOT NULL THEN 1 ELSE 0 END), 0),
		   COALESCE(SUM(CASE WHEN sub.outcome = 'exact' THEN 1 ELSE 0 END), 0),
		   COALESCE(SUM(CASE WHEN sub.outcome <> 'exact' THEN 1 ELSE 0 END), 0)
		 FROM submission sub
		 JOIN session s ON s.id = sub.session_id
		 WHERE s.mode = 'play' AND sub.created_at >= ? AND sub.created_at < ?
		 GROUP BY 1`,
		fromText, toText,
	)
	if err != nil {
		return ModeMetrics{}, fmt.Errorf("store: mode metrics: %w", err)
	}
	for rows.Next() {
		var variant string
		var stats ModeStats
		if err := rows.Scan(&variant, &stats.Accepted, &stats.Exact, &stats.Errors); err != nil {
			rows.Close()
			return ModeMetrics{}, fmt.Errorf("store: scan mode metrics: %w", err)
		}
		if variant == "score-sheet" {
			modes.ScoreSheet = stats
		} else {
			modes.FreePlay = stats
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return ModeMetrics{}, fmt.Errorf("store: iterate mode metrics: %w", err)
	}
	rows.Close()

	rows, err = s.db.Query(
		`SELECT
		   COALESCE(NULLIF(variant, ''), 'free'),
		   COUNT(*),
		   COALESCE(SUM(CASE WHEN variant = 'score-sheet' AND result = 'win' AND strikes = 0 THEN 1 ELSE 0 END), 0)
		 FROM session
		 WHERE mode = 'play' AND result IN ('win', 'loss', 'draw')
		   AND ended_at >= ? AND ended_at < ?
		 GROUP BY 1`,
		fromText, toText,
	)
	if err != nil {
		return ModeMetrics{}, fmt.Errorf("store: mode games: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var variant string
		var games, clean int
		if err := rows.Scan(&variant, &games, &clean); err != nil {
			return ModeMetrics{}, fmt.Errorf("store: scan mode games: %w", err)
		}
		if variant == "score-sheet" {
			modes.ScoreSheet.Games = games
			modes.ScoreSheet.CleanSheets = clean
		} else {
			modes.FreePlay.Games = games
			modes.FreePlay.CleanSheets = clean
		}
	}
	if err := rows.Err(); err != nil {
		return ModeMetrics{}, fmt.Errorf("store: iterate mode games: %w", err)
	}
	return modes, nil
}

func median(values []int) int {
	if len(values) == 0 {
		return 0
	}
	sort.Ints(values)
	middle := len(values) / 2
	if len(values)%2 == 0 {
		return (values[middle-1] + values[middle]) / 2
	}
	return values[middle]
}
