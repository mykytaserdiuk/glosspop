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
	// UID identifies the event's series; all occurrences of a recurring
	// event share it. Empty for events imported before migration 0007.
	UID string
	// Title is the event summary. It is private: shown in the settings
	// window, never logged.
	Title string
	Start time.Time
	End   time.Time
	// Ignored is set on read: the occurrence or its whole series does not
	// block cards. SeriesIgnored says the whole series is ignored.
	Ignored       bool
	SeriesIgnored bool
}

// ReplaceCalendarEvents replaces all imported calendar events atomically.
// Ignored events and series stay ignored (they are kept per UID).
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
				`INSERT INTO calendar_events (start_at, end_at, uid, title) VALUES (?, ?, ?, ?)`,
				e.Start.Unix(), e.End.Unix(), e.UID, e.Title); err != nil {
				return fmt.Errorf("insert calendar event: %w", err)
			}
		}
		return nil
	})
}

// ClearCalendar removes all imported calendar events and their ignores.
func (s *Store) ClearCalendar(ctx context.Context) error {
	return s.withTx(ctx, func(tx *sql.Tx) error {
		for _, q := range []string{`DELETE FROM calendar_events`, `DELETE FROM calendar_ignores`} {
			if _, err := tx.ExecContext(ctx, q); err != nil {
				return fmt.Errorf("clear calendar: %w", err)
			}
		}
		return nil
	})
}

// SetCalendarIgnored ignores (or restores) calendar events of the series uid.
// A zero start means the whole series: ignoring or restoring it also drops
// the ignores of its single occurrences. Otherwise only the occurrence that
// starts at start is affected.
func (s *Store) SetCalendarIgnored(ctx context.Context, uid string, start time.Time, ignored bool) error {
	var startAt int64
	if !start.IsZero() {
		startAt = start.Unix()
	}
	return s.withTx(ctx, func(tx *sql.Tx) error {
		del, args := `DELETE FROM calendar_ignores WHERE uid = ? AND start_at = ?`, []any{uid, startAt}
		if startAt == 0 {
			del, args = `DELETE FROM calendar_ignores WHERE uid = ?`, []any{uid}
		}
		if _, err := tx.ExecContext(ctx, del, args...); err != nil {
			return fmt.Errorf("restore calendar event: %w", err)
		}
		if !ignored {
			return nil
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO calendar_ignores (uid, start_at) VALUES (?, ?)`, uid, startAt); err != nil {
			return fmt.Errorf("ignore calendar event: %w", err)
		}
		return nil
	})
}

// CalendarEvents returns all imported calendar events ordered by start time,
// with their ignore state.
func (s *Store) CalendarEvents(ctx context.Context) ([]CalendarEvent, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT e.start_at, e.end_at, e.uid, e.title,
		       EXISTS (SELECT 1 FROM calendar_ignores i WHERE i.uid = e.uid AND i.start_at = 0),
		       EXISTS (SELECT 1 FROM calendar_ignores i WHERE i.uid = e.uid AND i.start_at = e.start_at)
		FROM calendar_events e
		ORDER BY e.start_at, e.end_at, e.id`)
	if err != nil {
		return nil, fmt.Errorf("query calendar events: %w", err)
	}
	var out []CalendarEvent
	for rows.Next() {
		var (
			start, end    int64
			e             CalendarEvent
			series, event bool
		)
		if err := rows.Scan(&start, &end, &e.UID, &e.Title, &series, &event); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan calendar event: %w", err)
		}
		e.Start, e.End = time.Unix(start, 0), time.Unix(end, 0)
		e.SeriesIgnored, e.Ignored = series, series || event
		out = append(out, e)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, fmt.Errorf("query calendar events: %w", err)
	}
	return out, nil
}
