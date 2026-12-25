-- Cards closed without an answer (Esc or timeout), kept like answer_history
-- without a link to their concept, so the daily statistics still show them
-- after a deck or a term is removed. They live in a table of their own so
-- that answer_history, the streak and the answered counts stay limited to
-- correct and wrong answers (idea.md §5.2).
CREATE TABLE unanswered_history (
  id          INTEGER PRIMARY KEY,
  target_lang TEXT NOT NULL,
  source_lang TEXT NOT NULL,
  result      TEXT NOT NULL CHECK (result IN ('dismissed', 'timeout')),
  shown_at    INTEGER NOT NULL
);
CREATE INDEX idx_unanswered_history_shown ON unanswered_history (shown_at, id);

INSERT INTO unanswered_history (target_lang, source_lang, result, shown_at)
  SELECT target_lang, source_lang, result, shown_at FROM answer_log
  WHERE result IN ('dismissed', 'timeout')
  ORDER BY shown_at, id;
