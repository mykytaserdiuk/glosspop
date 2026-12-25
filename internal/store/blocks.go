package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// ErrBlockNotFound means no schedule block has the given ID.
var ErrBlockNotFound = errors.New("store: schedule block not found")

// ScheduleBlock is a time without cards that the user set: weekly on some
// weekdays (Weekdays not empty), or once from Start to End.
type ScheduleBlock struct {
	ID       int64
	Weekdays []time.Weekday
	// FromMin and ToMin are minutes since local midnight of a weekly block.
	// ToMin <= FromMin ends on the next day (22:00–06:00).
	FromMin int
	ToMin   int
	Start   time.Time // one-off block
	End     time.Time
	Label   string
}

// Weekly reports whether the block repeats every week.
func (b ScheduleBlock) Weekly() bool { return len(b.Weekdays) > 0 }

// Validate checks the shape of the block.
func (b ScheduleBlock) Validate() error {
	if len([]rune(b.Label)) > 60 {
		return errors.New("label is longer than 60 characters")
	}
	if !b.Weekly() {
		if b.Start.IsZero() || !b.End.After(b.Start) {
			return errors.New("one-off block: end must be after start")
		}
		return nil
	}
	for _, d := range b.Weekdays {
		if d < time.Sunday || d > time.Saturday {
			return fmt.Errorf("weekday %d out of range", d)
		}
	}
	if b.FromMin < 0 || b.FromMin >= 24*60 || b.ToMin < 0 || b.ToMin >= 24*60 {
		return errors.New("weekly block: times must be within the day")
	}
	if b.FromMin == b.ToMin {
		return errors.New("weekly block: start and end must differ")
	}
	return nil
}

func weekdayMask(days []time.Weekday) int64 {
	var m int64
	for _, d := range days {
		m |= 1 << d
	}
	return m
}

func weekdaysOf(mask int64) []time.Weekday {
	var out []time.Weekday
	for d := time.Sunday; d <= time.Saturday; d++ {
		if mask&(1<<d) != 0 {
			out = append(out, d)
		}
	}
	return out
}

// ScheduleBlocks returns all blocks: weekly ones first (by start time), then
// one-off ones by date.
func (s *Store) ScheduleBlocks(ctx context.Context) ([]ScheduleBlock, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, weekdays, from_min, to_min, start_at, end_at, label
		FROM schedule_blocks
		ORDER BY weekdays = 0, from_min, start_at, id`)
	if err != nil {
		return nil, fmt.Errorf("query schedule blocks: %w", err)
	}
	var out []ScheduleBlock
	for rows.Next() {
		var (
			b          ScheduleBlock
			mask       int64
			start, end int64
		)
		if err := rows.Scan(&b.ID, &mask, &b.FromMin, &b.ToMin, &start, &end, &b.Label); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan schedule block: %w", err)
		}
		b.Weekdays = weekdaysOf(mask)
		if mask == 0 {
			b.Start, b.End = time.Unix(start, 0), time.Unix(end, 0)
		}
		out = append(out, b)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, fmt.Errorf("query schedule blocks: %w", err)
	}
	return out, nil
}

// AddScheduleBlock saves a new block and returns its ID.
func (s *Store) AddScheduleBlock(ctx context.Context, b ScheduleBlock, now time.Time) (int64, error) {
	b.Label = strings.TrimSpace(b.Label)
	if err := b.Validate(); err != nil {
		return 0, err
	}
	var start, end int64
	if !b.Weekly() {
		start, end = b.Start.Unix(), b.End.Unix()
		b.FromMin, b.ToMin = 0, 0
	}
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO schedule_blocks (weekdays, from_min, to_min, start_at, end_at, label, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		weekdayMask(b.Weekdays), b.FromMin, b.ToMin, start, end, b.Label, now.Unix())
	if err != nil {
		return 0, fmt.Errorf("insert schedule block: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("insert schedule block: %w", err)
	}
	return id, nil
}

// DeleteScheduleBlock removes a block.
func (s *Store) DeleteScheduleBlock(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM schedule_blocks WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete schedule block %d: %w", id, err)
	}
	if n, err := res.RowsAffected(); err != nil {
		return fmt.Errorf("delete schedule block %d: %w", id, err)
	} else if n == 0 {
		return ErrBlockNotFound
	}
	return nil
}
