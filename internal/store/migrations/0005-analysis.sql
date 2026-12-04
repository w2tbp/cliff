CREATE TABLE analysis_tasks (
  id              TEXT PRIMARY KEY,
  row_seq         BIGINT GENERATED ALWAYS AS IDENTITY,
  book_id         TEXT NOT NULL REFERENCES books(id) ON DELETE CASCADE,
  owner_id        TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
  status          TEXT NOT NULL,
  model           TEXT NOT NULL,
  prompt_version  TEXT NOT NULL,
  budget          DOUBLE PRECISION,
  estimate        DOUBLE PRECISION NOT NULL DEFAULT 0,
  total_chapters  INTEGER NOT NULL DEFAULT 0,
  done_chapters   INTEGER NOT NULL DEFAULT 0,
  failed_chapters INTEGER NOT NULL DEFAULT 0,
  input_tokens    INTEGER NOT NULL DEFAULT 0,
  output_tokens   INTEGER NOT NULL DEFAULT 0,
  cost            DOUBLE PRECISION NOT NULL DEFAULT 0,
  error           TEXT NOT NULL DEFAULT '',
  created_at      TEXT NOT NULL,
  updated_at      TEXT NOT NULL
);
CREATE INDEX idx_analysis_tasks_book ON analysis_tasks(book_id, created_at);

CREATE TABLE chapter_analyses (
  id            TEXT PRIMARY KEY,
  row_seq       BIGINT GENERATED ALWAYS AS IDENTITY,
  task_id       TEXT NOT NULL REFERENCES analysis_tasks(id) ON DELETE CASCADE,
  book_id       TEXT NOT NULL,
  chapter_id    TEXT NOT NULL,
  chapter_sha   TEXT NOT NULL,
  status        TEXT NOT NULL,
  attempts      INTEGER NOT NULL DEFAULT 0,
  cached        BOOLEAN NOT NULL DEFAULT FALSE,
  cache_key     TEXT NOT NULL DEFAULT '',
  result_json   TEXT NOT NULL DEFAULT '',
  raw_response  TEXT NOT NULL DEFAULT '',
  history_json  TEXT NOT NULL DEFAULT '[]',
  input_tokens  INTEGER NOT NULL DEFAULT 0,
  output_tokens INTEGER NOT NULL DEFAULT 0,
  elapsed_ms    INTEGER NOT NULL DEFAULT 0,
  error         TEXT NOT NULL DEFAULT '',
  updated_at    TEXT NOT NULL
);
CREATE UNIQUE INDEX idx_chapter_analyses_task_chapter ON chapter_analyses(task_id, chapter_id);
CREATE INDEX idx_chapter_analyses_book ON chapter_analyses(book_id, updated_at);

CREATE TABLE analysis_cache (
  cache_key   TEXT PRIMARY KEY,
  book_id     TEXT NOT NULL,
  result_json TEXT NOT NULL,
  created_at  TEXT NOT NULL
);
CREATE INDEX idx_analysis_cache_book ON analysis_cache(book_id);

CREATE TABLE scenes (
  id            TEXT PRIMARY KEY,
  book_id       TEXT NOT NULL REFERENCES books(id) ON DELETE CASCADE,
  ordinal       INTEGER NOT NULL,
  title         TEXT NOT NULL,
  type          TEXT NOT NULL,
  segments_json TEXT NOT NULL,
  analysis_json TEXT NOT NULL,
  source_sha    TEXT NOT NULL,
  created_at    TEXT NOT NULL
);
CREATE INDEX idx_scenes_book_ordinal ON scenes(book_id, ordinal);

CREATE TABLE scene_edits (
  scene_id         TEXT PRIMARY KEY REFERENCES scenes(id) ON DELETE CASCADE,
  overrides_json   TEXT NOT NULL,
  base_source_sha  TEXT NOT NULL,
  edited_at        TEXT NOT NULL
);
