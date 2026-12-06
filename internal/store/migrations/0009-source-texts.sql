CREATE TABLE source_texts (
  book_id    TEXT PRIMARY KEY REFERENCES books(id) ON DELETE CASCADE,
  original   BYTEA NOT NULL,
  working    BYTEA NOT NULL,
  updated_at TEXT NOT NULL
);
