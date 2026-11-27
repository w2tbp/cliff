CREATE TABLE report_edits (
    book_id TEXT PRIMARY KEY REFERENCES books(id) ON DELETE CASCADE,
    result_json TEXT NOT NULL,
    edited_at TEXT NOT NULL
);