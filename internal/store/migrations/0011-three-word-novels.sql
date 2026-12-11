CREATE TABLE three_word_novels (
  id               TEXT PRIMARY KEY,
  row_seq          BIGINT GENERATED ALWAYS AS IDENTITY,
  owner_id         TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
  protagonist      TEXT NOT NULL,
  words_json       TEXT NOT NULL,
  fragment_id      TEXT,
  fragment_content TEXT,
  content          TEXT NOT NULL,
  created_by       TEXT REFERENCES accounts(id) ON DELETE SET NULL,
  updated_by       TEXT REFERENCES accounts(id) ON DELETE SET NULL,
  created_at       TEXT NOT NULL DEFAULT (to_char(now() AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"')),
  updated_at       TEXT NOT NULL DEFAULT (to_char(now() AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'))
);

CREATE INDEX idx_three_word_novels_owner_created ON three_word_novels(owner_id, created_at);
