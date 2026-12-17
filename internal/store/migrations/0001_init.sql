-- Initial schema. Timestamps are Unix seconds (UTC); language codes are ISO 639-1.

CREATE TABLE decks (
  id         INTEGER PRIMARY KEY,
  name       TEXT NOT NULL UNIQUE,
  created_at INTEGER NOT NULL
);

CREATE TABLE concepts (
  id         INTEGER PRIMARY KEY,
  deck_id    INTEGER NOT NULL REFERENCES decks(id) ON DELETE CASCADE,
  import_key TEXT NOT NULL,        -- "<lang>:<primary word>" of the first language column
  image_path TEXT,                 -- relative to the image folder
  pos        TEXT,                 -- part of speech (noun, verb, …)
  tags       TEXT,                 -- "|"-separated
  created_at INTEGER NOT NULL,
  UNIQUE (deck_id, import_key)
);

CREATE TABLE terms (
  id         INTEGER PRIMARY KEY,
  concept_id INTEGER NOT NULL REFERENCES concepts(id) ON DELETE CASCADE,
  lang       TEXT NOT NULL,
  text       TEXT NOT NULL,
  is_primary INTEGER NOT NULL DEFAULT 1,  -- 0 = synonym
  note       TEXT,
  UNIQUE (concept_id, lang, text)
);
CREATE INDEX idx_terms_lang ON terms (lang, concept_id);

CREATE TABLE progress (
  concept_id     INTEGER NOT NULL REFERENCES concepts(id) ON DELETE CASCADE,
  target_lang    TEXT NOT NULL,
  source_lang    TEXT NOT NULL,
  mode           TEXT NOT NULL,
  times_shown    INTEGER NOT NULL DEFAULT 0,
  times_correct  INTEGER NOT NULL DEFAULT 0,
  times_wrong    INTEGER NOT NULL DEFAULT 0,
  first_shown_at INTEGER,
  last_shown_at  INTEGER,
  PRIMARY KEY (concept_id, target_lang, source_lang, mode)
);

CREATE TABLE failed_queue (
  concept_id     INTEGER NOT NULL REFERENCES concepts(id) ON DELETE CASCADE,
  target_lang    TEXT NOT NULL,
  source_lang    TEXT NOT NULL,
  mode           TEXT NOT NULL,
  due_seq        INTEGER NOT NULL,   -- due once meta.answered_seq >= due_seq
  correct_streak INTEGER NOT NULL DEFAULT 0,
  added_at       INTEGER NOT NULL,
  PRIMARY KEY (concept_id, target_lang, source_lang, mode)
);

CREATE TABLE answer_log (
  id                INTEGER PRIMARY KEY,
  concept_id        INTEGER NOT NULL REFERENCES concepts(id) ON DELETE CASCADE,
  target_lang       TEXT NOT NULL,
  source_lang       TEXT NOT NULL,
  mode              TEXT NOT NULL,
  result            TEXT NOT NULL CHECK (result IN ('correct', 'wrong', 'dismissed', 'timeout')),
  chosen_concept_id INTEGER,
  response_ms       INTEGER,
  shown_at          INTEGER NOT NULL
);
CREATE INDEX idx_answer_log_pair ON answer_log (target_lang, source_lang, id);

CREATE TABLE settings (
  key   TEXT PRIMARY KEY,
  value TEXT NOT NULL               -- JSON
);

CREATE TABLE meta (
  key   TEXT PRIMARY KEY,           -- e.g. answered_seq
  value TEXT NOT NULL
);
