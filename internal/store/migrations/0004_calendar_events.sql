CREATE TABLE calendar_events (
  id       INTEGER PRIMARY KEY,
  start_at INTEGER NOT NULL,
  end_at   INTEGER NOT NULL
);
CREATE INDEX idx_calendar_events_start ON calendar_events (start_at);
