CREATE TABLE sources (
    id TEXT PRIMARY KEY,
    book_id TEXT NOT NULL UNIQUE REFERENCES books(id) ON DELETE CASCADE,
    filename TEXT NOT NULL,
    encoding TEXT NOT NULL,
    byte_size INTEGER NOT NULL,
    char_count INTEGER NOT NULL,
    cleaned INTEGER NOT NULL DEFAULT 0,
    split_at TEXT,
    created_at TEXT NOT NULL
);

CREATE TABLE chapters (
    id TEXT PRIMARY KEY,
    book_id TEXT NOT NULL REFERENCES books(id) ON DELETE CASCADE,
    position INTEGER NOT NULL,
    title TEXT NOT NULL,
    start_offset INTEGER NOT NULL,
    end_offset INTEGER NOT NULL,
    char_count INTEGER NOT NULL,
    confidence TEXT NOT NULL,
    abnormal TEXT NOT NULL DEFAULT '',
    updated_at TEXT NOT NULL
);
CREATE INDEX chapters_book_position ON chapters(book_id, position);