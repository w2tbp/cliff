CREATE TABLE model_settings (
  user_id      TEXT PRIMARY KEY REFERENCES accounts(id) ON DELETE CASCADE,
  base_url     TEXT NOT NULL,
  model        TEXT NOT NULL,
  input_price  DOUBLE PRECISION NOT NULL,
  output_price DOUBLE PRECISION NOT NULL,
  key_cipher   BYTEA,
  key_nonce    BYTEA,
  updated_at   TEXT NOT NULL
);
