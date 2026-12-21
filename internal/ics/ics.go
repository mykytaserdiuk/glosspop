// Package ics parses iCalendar (.ics) files into busy time intervals for
// quiet hours. It supports single and recurring (DAILY, WEEKLY, MONTHLY)
// VEVENTs with UTC, TZID or floating times and all-day dates.
package ics

import (
	"errors"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // TZID in calendars must resolve even without system zoneinfo
)

// Event is one VEVENT with its first occurrence and optional RRULE.
type Event struct {
	Start time.Time
	End   time.Time
	RRule string
}

// Interval is one busy time window [Start, End).
type Interval struct {
	Start time.Time
	End   time.Time
}

type property struct {
	value  string
	params map[string]string
}

// Parse reads VEVENTs from an iCalendar file. Floating times and dates use
// the local time zone.
func Parse(r io.Reader) ([]Event, error) { return parse(r, time.Local) }

func parse(r io.Reader, loc *time.Location) ([]Event, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("read calendar: %w", err)
	}
	var (
		stack  []string
		events []Event
		props  map[string]property
	)
	for i, line := range unfold(string(data)) {
		colon := strings.IndexByte(line, ':')
		if colon < 0 {
			return nil, fmt.Errorf("line %d: malformed property %q", i+1, line)
		}
		head, value := line[:colon], strings.TrimSpace(line[colon+1:])
		parts := strings.Split(head, ";")
		name := strings.ToUpper(strings.TrimSpace(parts[0]))
		params := map[string]string{}
		for _, p := range parts[1:] {
			k, v, ok := strings.Cut(p, "=")
			if !ok {
				continue
			}
			params[strings.ToUpper(strings.TrimSpace(k))] = strings.Trim(strings.TrimSpace(v), `"`)
		}

		switch name {
		case "BEGIN":
			comp := strings.ToUpper(value)
			stack = append(stack, comp)
			if comp == "VEVENT" {
				props = map[string]property{}
			}
		case "END":
			comp := strings.ToUpper(value)
			if len(stack) == 0 || stack[len(stack)-1] != comp {
				return nil, fmt.Errorf("line %d: unexpected END:%s", i+1, comp)
			}
			stack = stack[:len(stack)-1]
			if comp == "VEVENT" {
				ev, err := buildEvent(props, loc)
				if err != nil {
					return nil, fmt.Errorf("line %d: %w", i+1, err)
				}
				events = append(events, ev)
				props = nil
			}
		default:
			if len(stack) > 0 && stack[len(stack)-1] == "VEVENT" && props != nil {
				if _, exists := props[name]; !exists {
					props[name] = property{value: value, params: params}
				}
			}
		}
	}
	if len(stack) != 0 {
		return nil, fmt.Errorf("unterminated component %s", stack[len(stack)-1])
	}
	return events, nil
}

// unfold joins continuation lines (RFC 5545 §3.1) and normalises newlines.
func unfold(s string) []string {
	s = strings.TrimPrefix(s, "\uFEFF") // UTF-8 BOM
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	var lines []string
	for _, line := range strings.Split(s, "\n") {
		if len(line) > 0 && (line[0] == ' ' || line[0] == '\t') && len(lines) > 0 {
			lines[len(lines)-1] += line[1:]
			continue
		}
		if strings.TrimSpace(line) == "" {
			continue
		}
		lines = append(lines, line)
	}
	return lines
}

func buildEvent(p map[string]property, loc *time.Location) (Event, error) {
	startProp, ok := p["DTSTART"]
	if !ok {
		return Event{}, errors.New("VEVENT has no DTSTART")
	}
	start, isDate, err := parseDate(startProp, loc)
	if err != nil {
		return Event{}, fmt.Errorf("DTSTART: %w", err)
	}
	var end time.Time
	switch {
	case p["DTEND"].value != "":
		end, _, err = parseDate(p["DTEND"], loc)
		if err != nil {
			return Event{}, fmt.Errorf("DTEND: %w", err)
		}
	case p["DURATION"].value != "":
		d, err := parseDuration(p["DURATION"].value)
		if err != nil {
			return Event{}, fmt.Errorf("DURATION: %w", err)
		}
		end = start.Add(d)
	case isDate:
		end = start.AddDate(0, 0, 1)
	default:
		end = start
	}
	if end.Before(start) {
		return Event{}, errors.New("event ends before it starts")
	}
	return Event{Start: start, End: end, RRule: p["RRULE"].value}, nil
}

func parseDate(p property, loc *time.Location) (time.Time, bool, error) {
	v := strings.TrimSpace(p.value)
	isDate := p.params["VALUE"] == "DATE" || len(v) == 8
	tz := loc
	if tzid := p.params["TZID"]; tzid != "" {
		l, err := time.LoadLocation(tzid)
		if err != nil {
			return time.Time{}, false, fmt.Errorf("unknown time zone %q", tzid)
		}
		tz = l
	}
	if isDate {
		t, err := time.ParseInLocation("20060102", v, tz)
		if err != nil {
			return time.Time{}, false, fmt.Errorf("invalid date %q", v)
		}
		return t, true, nil
	}
	if strings.HasSuffix(v, "Z") {
		t, err := time.Parse("20060102T150405Z", v)
		if err != nil {
			return time.Time{}, false, fmt.Errorf("invalid UTC date-time %q", v)
		}
		return t, false, nil
	}
	t, err := time.ParseInLocation("20060102T150405", v, tz)
	if err != nil {
		return time.Time{}, false, fmt.Errorf("invalid date-time %q", v)
	}
	return t, false, nil
}

var durationPattern = regexp.MustCompile(`^P(?:(\d+)W)?(?:(\d+)D)?(?:T(?:(\d+)H)?(?:(\d+)M)?(?:(\d+)S)?)?$`)

func parseDuration(v string) (time.Duration, error) {
	m := durationPattern.FindStringSubmatch(strings.ToUpper(strings.TrimSpace(v)))
	if m == nil {
		return 0, fmt.Errorf("invalid duration %q", v)
	}
	units := []time.Duration{7 * 24 * time.Hour, 24 * time.Hour, time.Hour, time.Minute, time.Second}
	var d time.Duration
	for i, raw := range m[1:] {
		if raw == "" {
			continue
		}
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n < 0 || n > 1_000_000 {
			return 0, fmt.Errorf("invalid duration %q", v)
		}
		d += time.Duration(n) * units[i]
	}
	return d, nil
}

type recurrence struct {
	freq     string
	interval int
	count    int
	until    time.Time
	byday    []time.Weekday
}

func parseRule(v string, start time.Time) (recurrence, bool, error) {
	r := recurrence{interval: 1}
	for _, part := range strings.Split(v, ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		k, val, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		val = strings.TrimSpace(val)
		switch strings.ToUpper(strings.TrimSpace(k)) {
		case "FREQ":
			r.freq = strings.ToUpper(val)
		case "INTERVAL":
			n, err := strconv.Atoi(val)
			if err != nil || n < 1 || n > 100_000 {
				return recurrence{}, false, fmt.Errorf("invalid INTERVAL %q", val)
			}
			r.interval = n
		case "COUNT":
			n, err := strconv.Atoi(val)
			if err != nil || n < 1 || n > 1_000_000 {
				return recurrence{}, false, fmt.Errorf("invalid COUNT %q", val)
			}
			r.count = n
		case "UNTIL":
			t, isDate, err := parseDate(property{value: val}, start.Location())
			if err != nil {
				return recurrence{}, false, fmt.Errorf("invalid UNTIL %q", val)
			}
			if isDate {
				t = t.Add(24*time.Hour - time.Nanosecond)
			}
			r.until = t
		case "BYDAY":
			for _, tok := range strings.Split(val, ",") {
				wd, ok := parseWeekday(tok)
				if !ok {
					return recurrence{}, false, fmt.Errorf("invalid BYDAY %q", val)
				}
				if !slicesContainsWeekday(r.byday, wd) {
					r.byday = append(r.byday, wd)
				}
			}
		}
	}
	switch r.freq {
	case "DAILY", "WEEKLY", "MONTHLY":
		return r, true, nil
	case "":
		return recurrence{}, false, errors.New("missing FREQ")
	default:
		// Unsupported frequencies (e.g. YEARLY) still block the first occurrence.
		return recurrence{}, false, nil
	}
}

func parseWeekday(tok string) (time.Weekday, bool) {
	tok = strings.ToUpper(strings.TrimSpace(tok))
	if len(tok) < 2 {
		return 0, false
	}
	switch tok[len(tok)-2:] {
	case "SU":
		return time.Sunday, true
	case "MO":
		return time.Monday, true
	case "TU":
		return time.Tuesday, true
	case "WE":
		return time.Wednesday, true
	case "TH":
		return time.Thursday, true
	case "FR":
		return time.Friday, true
	case "SA":
		return time.Saturday, true
	}
	return 0, false
}

func slicesContainsWeekday(days []time.Weekday, d time.Weekday) bool {
	for _, x := range days {
		if x == d {
			return true
		}
	}
	return false
}

// Occurrences expands events into busy intervals overlapping [from, to).
func Occurrences(events []Event, from, to time.Time) ([]Interval, error) {
	if !to.After(from) {
		return nil, errors.New("recurrence window is empty")
	}
	var out []Interval
	for _, ev := range events {
		if ev.End.Before(ev.Start) {
			return nil, errors.New("event ends before it starts")
		}
		if ev.RRule == "" {
			if overlap(ev.Start, ev.End, from, to) {
				out = append(out, Interval{Start: ev.Start, End: ev.End})
			}
			continue
		}
		rule, ok, err := parseRule(ev.RRule, ev.Start)
		if err != nil {
			return nil, fmt.Errorf("RRULE %q: %w", ev.RRule, err)
		}
		if !ok {
			if overlap(ev.Start, ev.End, from, to) {
				out = append(out, Interval{Start: ev.Start, End: ev.End})
			}
			continue
		}
		out = append(out, expand(ev, rule, from, to)...)
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].Start.Equal(out[j].Start) {
			return out[i].Start.Before(out[j].Start)
		}
		return out[i].End.Before(out[j].End)
	})
	return out, nil
}

func overlap(start, end, from, to time.Time) bool {
	if !end.After(start) {
		return false
	}
	return end.After(from) && start.Before(to)
}

func expand(ev Event, r recurrence, from, to time.Time) []Interval {
	duration := ev.End.Sub(ev.Start)
	var out []Interval
	count := 0
	emit := func(start time.Time) bool {
		if !start.Before(to) {
			return false
		}
		if !r.until.IsZero() && start.After(r.until) {
			return false
		}
		count++
		if r.count > 0 && count > r.count {
			return false
		}
		if overlap(start, start.Add(duration), from, to) {
			out = append(out, Interval{Start: start, End: start.Add(duration)})
		}
		return true
	}

	switch r.freq {
	case "DAILY":
		for d := ev.Start; d.Before(to); d = d.AddDate(0, 0, r.interval) {
			if len(r.byday) > 0 && !slicesContainsWeekday(r.byday, d.Weekday()) {
				continue
			}
			if !emit(d) {
				return out
			}
		}
	case "WEEKLY":
		byday := r.byday
		if len(byday) == 0 {
			byday = []time.Weekday{ev.Start.Weekday()}
		}
		offset := (int(ev.Start.Weekday()) + 6) % 7 // Monday = 0
		week := ev.Start.AddDate(0, 0, -offset)
		for ; week.Before(to); week = week.AddDate(0, 0, 7*r.interval) {
			for i := range 7 {
				d := week.AddDate(0, 0, i)
				if d.Before(ev.Start) || !slicesContainsWeekday(byday, d.Weekday()) {
					continue
				}
				if !emit(d) {
					return out
				}
			}
		}
	case "MONTHLY":
		// shortcut: BYDAY in monthly rules is ignored, occurrences keep the start day of month.
		for i := 0; ; i++ {
			d := addMonths(ev.Start, i*r.interval)
			if !d.Before(to) || !emit(d) {
				return out
			}
		}
	}
	return out
}

func addMonths(t time.Time, months int) time.Time {
	y, m, d := t.Date()
	first := time.Date(y, m+time.Month(months), 1, t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), t.Location())
	last := first.AddDate(0, 1, -1).Day()
	if d > last {
		d = last
	}
	return time.Date(first.Year(), first.Month(), d, t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), t.Location())
}
