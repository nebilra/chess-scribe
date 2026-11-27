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
	GamesCompleted int
	Classes        map[san.ErrorClass]int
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
	Current  Metrics
	Previous Metrics
}

func (s *Store) Progress(now time.Time) (Progress, error) {
	now = now.UTC()
	current, err := s.windowMetrics(now.AddDate(0, 0, -30), now)
	if err != nil {
		return Progress{}, err
	}
	previous, err := s.windowMetrics(now.AddDate(0, 0, -60), now.AddDate(0, 0, -30))
	if err != nil {
		return Progress{}, err
	}
	return Progress{Current: current, Previous: previous}, nil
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
