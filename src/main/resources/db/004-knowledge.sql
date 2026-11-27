ALTER TABLE chapter_analyses ADD COLUMN content_sha TEXT NOT NULL DEFAULT '';

CREATE TABLE chapter_analysis_edits (
    chapter_id TEXT PRIMARY KEY,
    book_id TEXT NOT NULL REFERENCES books(id) ON DELETE CASCADE,
    result_json TEXT NOT NULL,
    base_content_sha TEXT NOT NULL,
    base_updated_at TEXT NOT NULL,
    edited_at TEXT NOT NULL
);
CREATE INDEX chapter_analysis_edits_book ON chapter_analysis_edits(book_id);

CREATE TABLE knowledge_characters (
    id TEXT PRIMARY KEY,
    book_id TEXT NOT NULL REFERENCES books(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    aliases TEXT NOT NULL DEFAULT '[]',
    identity TEXT NOT NULL DEFAULT '',
    user_confirmed INTEGER NOT NULL DEFAULT 0,
    status TEXT NOT NULL DEFAULT 'active',
    merged_into TEXT,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    UNIQUE(book_id, name)
);

CREATE TABLE knowledge_foreshadows (
    id TEXT PRIMARY KEY,
    book_id TEXT NOT NULL REFERENCES books(id) ON DELETE CASCADE,
    chapter_id TEXT,
    content TEXT NOT NULL,
    quote TEXT,
    strength INTEGER NOT NULL DEFAULT 3,
    status TEXT NOT NULL DEFAULT 'confirmed',
    origin TEXT NOT NULL DEFAULT 'user',
    base_content_sha TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
CREATE INDEX knowledge_foreshadows_book ON knowledge_foreshadows(book_id, status);