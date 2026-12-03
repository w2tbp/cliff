CREATE TABLE model_settings (
  user_id      TEXT PRIMARY KEY REFERENCES accounts(id) ON DELETE CASCADE,
  base_url     TEXT NOT NULL,
  model        TEXT NOT NULL,
  input_price  REAL NOT NULL,
  output_price REAL NOT NULL,
  key_cipher   BLOB,
  key_nonce    BLOB,
  updated_at   TEXT NOT NULL
);
