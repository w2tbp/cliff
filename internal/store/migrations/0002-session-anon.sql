CREATE TABLE sessions_new (
  id         TEXT PRIMARY KEY,
  account_id TEXT REFERENCES accounts(id) ON DELETE CASCADE,
  csrf_token TEXT NOT NULL,
  created_at TEXT NOT NULL,
  expires_at TEXT NOT NULL
);

INSERT INTO sessions_new (id, account_id, csrf_token, created_at, expires_at)
  SELECT id, account_id, csrf_token, created_at, expires_at FROM sessions;

DROP TABLE sessions;

ALTER TABLE sessions_new RENAME TO sessions;

CREATE INDEX idx_sessions_expires ON sessions(expires_at);
