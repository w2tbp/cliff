CREATE TABLE model_options (
  user_id     TEXT PRIMARY KEY REFERENCES accounts(id) ON DELETE CASCADE,
  models_json TEXT NOT NULL,
  updated_at  TEXT NOT NULL
);
