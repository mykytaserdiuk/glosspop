package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// CalendarEvent is one busy time window imported from an ICS calendar.
type CalendarEvent struct {
	Start time.Time
	End   time.Time
}

// ReplaceCalendarEvents replaces all imported calendar events atomically.
func (s *Store) ReplaceCalendarEvents(ctx context.Context, events []CalendarEvent) error {
	for i, e := range events {
		if !e.End.After(e.Start) {
			return fmt.Errorf("calendar event %d: end must be after start", i)
		}
	}
	return s.withTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM calendar_events`); err != nil {
			return fmt.Errorf("clear calendar events: %w", err)
		}
		for _, e := range events {
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO calendar_events (start_at, end_at) VALUES (?, ?)`,
				e.Start.Unix(), e.End.Unix()); err != nil {
				return fmt.Errorf("insert calendar event: %w", err)
			}
		}
		return nil
	})
}

// CalendarEvents returns all imported calendar events ordered by start time.
func (s *Store) CalendarEvents(ctx context.Context) ([]CalendarEvent, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT start_at, end_at FROM calendar_events ORDER BY start_at, end_at, id`)
	if err != nil {
		return nil, fmt.Errorf("query calendar events: %w", err)
	}
	var out []CalendarEvent
	for rows.Next() {
		var start, end int64
		if err := rows.Scan(&start, &end); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan calendar event: %w", err)
		}
		out = append(out, CalendarEvent{Start: time.Unix(start, 0), End: time.Unix(end, 0)})
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, fmt.Errorf("query calendar events: %w", err)
	}
	return out, nil
}
