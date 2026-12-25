-- Calendar events keep their UID and title so the settings window can list
-- them and ignore single events or whole series. Titles are shown there only,
-- never logged. Ignores are kept per UID, so they survive a re-import.
ALTER TABLE calendar_events ADD COLUMN uid TEXT NOT NULL DEFAULT '';
ALTER TABLE calendar_events ADD COLUMN title TEXT NOT NULL DEFAULT '';
-- Events imported before this migration have no UID: give each its own, so
-- they do not form one series that could only be ignored as a whole.
UPDATE calendar_events SET uid = 'legacy-' || id WHERE uid = '';
CREATE INDEX idx_calendar_events_uid ON calendar_events (uid);

CREATE TABLE calendar_ignores (
  uid      TEXT NOT NULL,
  start_at INTEGER NOT NULL,             -- start of the ignored occurrence; 0 = the whole series
  PRIMARY KEY (uid, start_at)
);

-- The user's own times without cards: weekly (weekdays <> 0) or one-off.
CREATE TABLE schedule_blocks (
  id         INTEGER PRIMARY KEY,
  weekdays   INTEGER NOT NULL DEFAULT 0, -- weekly: bit 1 << time.Weekday (Sunday = bit 0); 0 = one-off
  from_min   INTEGER NOT NULL DEFAULT 0, -- weekly: minutes since local midnight
  to_min     INTEGER NOT NULL DEFAULT 0, -- weekly: to_min <= from_min ends on the next day
  start_at   INTEGER NOT NULL DEFAULT 0, -- one-off: Unix seconds
  end_at     INTEGER NOT NULL DEFAULT 0,
  label      TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL
);
