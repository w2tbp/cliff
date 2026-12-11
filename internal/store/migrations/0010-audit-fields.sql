-- 0010 审计字段：14 张业务表补齐 created_by / updated_by / created_at / updated_at。
-- 时间沿用 TEXT UTC RFC3339；sessions / analysis_cache 保持最小化，schema_migrations 不参与业务审计。
-- 历史行用现有 owner / 业务时间代理回填；代理值精度见 docs/database.md。

ALTER TABLE accounts
  ADD COLUMN created_by TEXT REFERENCES accounts(id) ON DELETE SET NULL,
  ADD COLUMN updated_by TEXT REFERENCES accounts(id) ON DELETE SET NULL,
  ADD COLUMN updated_at TEXT;
UPDATE accounts SET updated_at = created_at;
ALTER TABLE accounts ALTER COLUMN updated_at SET NOT NULL;
ALTER TABLE accounts ALTER COLUMN updated_at
  SET DEFAULT (to_char(now() AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'));

ALTER TABLE books
  ADD COLUMN created_by TEXT REFERENCES accounts(id) ON DELETE SET NULL,
  ADD COLUMN updated_by TEXT REFERENCES accounts(id) ON DELETE SET NULL,
  ADD COLUMN updated_at TEXT;
UPDATE books SET created_by = owner_id, updated_by = owner_id, updated_at = created_at;
ALTER TABLE books ALTER COLUMN updated_at SET NOT NULL;
ALTER TABLE books ALTER COLUMN updated_at
  SET DEFAULT (to_char(now() AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'));

ALTER TABLE sources
  ADD COLUMN created_by TEXT REFERENCES accounts(id) ON DELETE SET NULL,
  ADD COLUMN updated_by TEXT REFERENCES accounts(id) ON DELETE SET NULL,
  ADD COLUMN created_at TEXT,
  ADD COLUMN updated_at TEXT;
UPDATE sources s
SET created_by = b.owner_id,
    updated_by = b.owner_id,
    created_at = s.imported_at,
    updated_at = COALESCE(s.split_at, s.imported_at)
FROM books b
WHERE b.id = s.book_id;
ALTER TABLE sources ALTER COLUMN created_at SET NOT NULL;
ALTER TABLE sources ALTER COLUMN updated_at SET NOT NULL;
ALTER TABLE sources ALTER COLUMN created_at
  SET DEFAULT (to_char(now() AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'));
ALTER TABLE sources ALTER COLUMN updated_at
  SET DEFAULT (to_char(now() AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'));

ALTER TABLE chapters
  ADD COLUMN created_by TEXT REFERENCES accounts(id) ON DELETE SET NULL,
  ADD COLUMN updated_by TEXT REFERENCES accounts(id) ON DELETE SET NULL,
  ADD COLUMN created_at TEXT,
  ADD COLUMN updated_at TEXT;
UPDATE chapters c
SET created_by = b.owner_id,
    updated_by = b.owner_id,
    created_at = COALESCE(s.imported_at, b.created_at),
    updated_at = COALESCE(s.imported_at, b.created_at)
FROM books b
LEFT JOIN sources s ON s.book_id = b.id
WHERE b.id = c.book_id;
ALTER TABLE chapters ALTER COLUMN created_at SET NOT NULL;
ALTER TABLE chapters ALTER COLUMN updated_at SET NOT NULL;
ALTER TABLE chapters ALTER COLUMN created_at
  SET DEFAULT (to_char(now() AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'));
ALTER TABLE chapters ALTER COLUMN updated_at
  SET DEFAULT (to_char(now() AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'));

ALTER TABLE model_settings
  ADD COLUMN created_by TEXT REFERENCES accounts(id) ON DELETE SET NULL,
  ADD COLUMN updated_by TEXT REFERENCES accounts(id) ON DELETE SET NULL,
  ADD COLUMN created_at TEXT;
UPDATE model_settings SET created_by = user_id, updated_by = user_id, created_at = updated_at;
ALTER TABLE model_settings ALTER COLUMN created_at SET NOT NULL;
ALTER TABLE model_settings ALTER COLUMN created_at
  SET DEFAULT (to_char(now() AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'));

ALTER TABLE analysis_tasks
  ADD COLUMN created_by TEXT REFERENCES accounts(id) ON DELETE SET NULL,
  ADD COLUMN updated_by TEXT REFERENCES accounts(id) ON DELETE SET NULL;
UPDATE analysis_tasks SET created_by = owner_id, updated_by = owner_id;

ALTER TABLE chapter_analyses
  ADD COLUMN created_by TEXT REFERENCES accounts(id) ON DELETE SET NULL,
  ADD COLUMN updated_by TEXT REFERENCES accounts(id) ON DELETE SET NULL,
  ADD COLUMN created_at TEXT;
UPDATE chapter_analyses ca
SET created_by = t.owner_id,
    updated_by = t.owner_id,
    created_at = ca.updated_at
FROM analysis_tasks t
WHERE t.id = ca.task_id;
ALTER TABLE chapter_analyses ALTER COLUMN created_at SET NOT NULL;
ALTER TABLE chapter_analyses ALTER COLUMN created_at
  SET DEFAULT (to_char(now() AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'));

ALTER TABLE scenes
  ADD COLUMN created_by TEXT REFERENCES accounts(id) ON DELETE SET NULL,
  ADD COLUMN updated_by TEXT REFERENCES accounts(id) ON DELETE SET NULL,
  ADD COLUMN updated_at TEXT;
UPDATE scenes sc
SET created_by = b.owner_id,
    updated_by = b.owner_id,
    updated_at = sc.created_at
FROM books b
WHERE b.id = sc.book_id;
ALTER TABLE scenes ALTER COLUMN updated_at SET NOT NULL;
ALTER TABLE scenes ALTER COLUMN updated_at
  SET DEFAULT (to_char(now() AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'));

ALTER TABLE scene_edits
  ADD COLUMN created_by TEXT REFERENCES accounts(id) ON DELETE SET NULL,
  ADD COLUMN updated_by TEXT REFERENCES accounts(id) ON DELETE SET NULL,
  ADD COLUMN created_at TEXT,
  ADD COLUMN updated_at TEXT;
UPDATE scene_edits se
SET created_by = b.owner_id,
    updated_by = b.owner_id,
    created_at = se.edited_at,
    updated_at = se.edited_at
FROM scenes sc
JOIN books b ON b.id = sc.book_id
WHERE sc.id = se.scene_id;
ALTER TABLE scene_edits ALTER COLUMN created_at SET NOT NULL;
ALTER TABLE scene_edits ALTER COLUMN updated_at SET NOT NULL;
ALTER TABLE scene_edits ALTER COLUMN created_at
  SET DEFAULT (to_char(now() AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'));
ALTER TABLE scene_edits ALTER COLUMN updated_at
  SET DEFAULT (to_char(now() AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'));

ALTER TABLE storyboard_tasks
  ADD COLUMN created_by TEXT REFERENCES accounts(id) ON DELETE SET NULL,
  ADD COLUMN updated_by TEXT REFERENCES accounts(id) ON DELETE SET NULL;
UPDATE storyboard_tasks SET created_by = owner_id, updated_by = owner_id;

ALTER TABLE storyboard_edits
  ADD COLUMN created_by TEXT REFERENCES accounts(id) ON DELETE SET NULL,
  ADD COLUMN updated_by TEXT REFERENCES accounts(id) ON DELETE SET NULL,
  ADD COLUMN created_at TEXT,
  ADD COLUMN updated_at TEXT;
UPDATE storyboard_edits se
SET created_by = b.owner_id,
    updated_by = b.owner_id,
    created_at = se.edited_at,
    updated_at = se.edited_at
FROM books b
WHERE b.id = se.book_id;
ALTER TABLE storyboard_edits ALTER COLUMN created_at SET NOT NULL;
ALTER TABLE storyboard_edits ALTER COLUMN updated_at SET NOT NULL;
ALTER TABLE storyboard_edits ALTER COLUMN created_at
  SET DEFAULT (to_char(now() AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'));
ALTER TABLE storyboard_edits ALTER COLUMN updated_at
  SET DEFAULT (to_char(now() AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'));

ALTER TABLE model_options
  ADD COLUMN created_by TEXT REFERENCES accounts(id) ON DELETE SET NULL,
  ADD COLUMN updated_by TEXT REFERENCES accounts(id) ON DELETE SET NULL,
  ADD COLUMN created_at TEXT;
UPDATE model_options SET created_by = user_id, updated_by = user_id, created_at = updated_at;
ALTER TABLE model_options ALTER COLUMN created_at SET NOT NULL;
ALTER TABLE model_options ALTER COLUMN created_at
  SET DEFAULT (to_char(now() AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'));

ALTER TABLE inspirations
  ADD COLUMN created_by TEXT REFERENCES accounts(id) ON DELETE SET NULL,
  ADD COLUMN updated_by TEXT REFERENCES accounts(id) ON DELETE SET NULL;
UPDATE inspirations SET created_by = owner_id, updated_by = owner_id;

ALTER TABLE source_texts
  ADD COLUMN created_by TEXT REFERENCES accounts(id) ON DELETE SET NULL,
  ADD COLUMN updated_by TEXT REFERENCES accounts(id) ON DELETE SET NULL,
  ADD COLUMN created_at TEXT;
UPDATE source_texts st
SET created_by = b.owner_id,
    updated_by = b.owner_id,
    created_at = COALESCE(s.imported_at, b.created_at)
FROM books b
LEFT JOIN sources s ON s.book_id = b.id
WHERE b.id = st.book_id;
ALTER TABLE source_texts ALTER COLUMN created_at SET NOT NULL;
ALTER TABLE source_texts ALTER COLUMN created_at
  SET DEFAULT (to_char(now() AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'));
