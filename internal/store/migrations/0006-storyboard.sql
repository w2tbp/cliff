CREATE TABLE storyboard_tasks (
  id              TEXT PRIMARY KEY,
  row_seq         BIGINT GENERATED ALWAYS AS IDENTITY,
  book_id         TEXT NOT NULL REFERENCES books(id) ON DELETE CASCADE,
  owner_id        TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
  status          TEXT NOT NULL,
  model           TEXT NOT NULL,
  prompt_version  TEXT NOT NULL,
  budget          DOUBLE PRECISION,
  estimate        DOUBLE PRECISION NOT NULL DEFAULT 0,
  total_scenes    INTEGER NOT NULL DEFAULT 0,
  done_scenes     INTEGER NOT NULL DEFAULT 0,
  input_tokens    INTEGER NOT NULL DEFAULT 0,
  output_tokens   INTEGER NOT NULL DEFAULT 0,
  cost            DOUBLE PRECISION NOT NULL DEFAULT 0,
  source_sha      TEXT NOT NULL DEFAULT '',
  result_json     TEXT NOT NULL DEFAULT '',
  raw_response    TEXT NOT NULL DEFAULT '',
  error           TEXT NOT NULL DEFAULT '',
  created_at      TEXT NOT NULL,
  updated_at      TEXT NOT NULL
);
CREATE INDEX idx_storyboard_tasks_book ON storyboard_tasks(book_id, created_at);

CREATE TABLE storyboard_edits (
  book_id       TEXT PRIMARY KEY REFERENCES books(id) ON DELETE CASCADE,
  base_task_id  TEXT NOT NULL,
  result_json   TEXT NOT NULL,
  edited_at     TEXT NOT NULL
);
