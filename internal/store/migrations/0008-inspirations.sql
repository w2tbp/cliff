CREATE TABLE inspirations (
  id         TEXT PRIMARY KEY,
  row_seq    BIGINT GENERATED ALWAYS AS IDENTITY,
  owner_id   TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
  content    TEXT NOT NULL,
  tags_json  TEXT NOT NULL DEFAULT '[]',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE INDEX idx_inspirations_owner_updated ON inspirations(owner_id, updated_at);
