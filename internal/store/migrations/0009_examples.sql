-- Example sentences per concept (idea.md §7 "Card back"). A sentence is in
-- one language (lang, usually the target language German) and may have
-- translations into others. cefr_level is optional (A1…C2); source names
-- where the sentence came from (e.g. "verben.de") for the licence note.
CREATE TABLE examples (
  id         INTEGER PRIMARY KEY,
  concept_id INTEGER NOT NULL REFERENCES concepts(id) ON DELETE CASCADE,
  position   INTEGER NOT NULL,
  lang       TEXT NOT NULL,
  text       TEXT NOT NULL,
  cefr_level TEXT,
  source     TEXT
);
CREATE INDEX idx_examples_concept ON examples (concept_id, lang, position);

CREATE TABLE example_translations (
  example_id INTEGER NOT NULL REFERENCES examples(id) ON DELETE CASCADE,
  lang       TEXT NOT NULL,
  text       TEXT NOT NULL,
  PRIMARY KEY (example_id, lang)
);
