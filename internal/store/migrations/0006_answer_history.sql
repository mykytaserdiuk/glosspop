-- Answered cards without a link to their concept: the streak and the daily
-- statistics must not shrink when a deck or a term is removed (its answer_log
-- rows go with the concept). One row per correct or wrong answer; days are
-- computed in local time when reading, so a row keeps the Unix time only.
CREATE TABLE answer_history (
  id          INTEGER PRIMARY KEY,
  target_lang TEXT NOT NULL,
  source_lang TEXT NOT NULL,
  correct     INTEGER NOT NULL CHECK (correct IN (0, 1)),
  shown_at    INTEGER NOT NULL
);
CREATE INDEX idx_answer_history_shown ON answer_history (shown_at, id);

INSERT INTO answer_history (target_lang, source_lang, correct, shown_at)
  SELECT target_lang, source_lang, result = 'correct', shown_at FROM answer_log
  WHERE result IN ('correct', 'wrong')
  ORDER BY shown_at, id;
