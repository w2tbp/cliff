CREATE TABLE books (
  id         TEXT PRIMARY KEY,
  owner_id   TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
  title      TEXT NOT NULL,
  author     TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL
);

CREATE INDEX idx_books_owner_created ON books(owner_id, created_at);

CREATE TABLE sources (
  id          TEXT PRIMARY KEY,
  book_id     TEXT NOT NULL UNIQUE REFERENCES books(id) ON DELETE CASCADE,
  filename    TEXT NOT NULL,
  encoding    TEXT NOT NULL,
  byte_size   INTEGER NOT NULL,
  char_count  INTEGER NOT NULL,
  content_sha TEXT NOT NULL,
  cleaned     BOOLEAN NOT NULL DEFAULT FALSE,
  split_at    TEXT,
  imported_at TEXT NOT NULL
);

CREATE TABLE chapters (
  id           TEXT PRIMARY KEY,
  book_id      TEXT NOT NULL REFERENCES books(id) ON DELETE CASCADE,
  position     INTEGER NOT NULL,
  title        TEXT NOT NULL,
  start_offset INTEGER NOT NULL,
  end_offset   INTEGER NOT NULL,
  char_count   INTEGER NOT NULL,
  content_sha  TEXT NOT NULL,
  confidence   TEXT NOT NULL DEFAULT 'high',
  abnormal     TEXT NOT NULL DEFAULT '',
  UNIQUE(book_id, position)
);

CREATE INDEX idx_chapters_book_position ON chapters(book_id, position);
