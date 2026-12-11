package store

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"cliff/internal/testdb"
)

func openBare(t *testing.T, dsn string) *sql.DB {
	t.Helper()
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("打开测试数据库失败: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

// applyMigrationsUpTo 仅执行指定版本及更早的迁移，用于验证增量迁移的回填逻辑。
func applyMigrationsUpTo(t *testing.T, db *sql.DB, maxVersion int) {
	t.Helper()
	files, err := loadMigrations()
	if err != nil {
		t.Fatal(err)
	}
	applied := make(map[int]struct{})
	rows, err := db.Query("SELECT version FROM schema_migrations")
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var version int
		if err := rows.Scan(&version); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		applied[version] = struct{}{}
	}
	if err := rows.Close(); err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		if file.version > maxVersion {
			continue
		}
		if _, ok := applied[file.version]; ok {
			continue
		}
		if _, err := db.Exec(file.body); err != nil {
			t.Fatalf("执行迁移 %s 失败: %v", file.name, err)
		}
		if _, err := db.Exec(
			"INSERT INTO schema_migrations(version, checksum) VALUES($1, $2)",
			file.version, file.checksum); err != nil {
			t.Fatalf("记录迁移 %s 失败: %v", file.name, err)
		}
	}
}

func TestAuditMigrationBackfillsLegacyRows(t *testing.T) {
	db := openBare(t, testdb.DSN(t))
	ctx := context.Background()
	if _, err := db.ExecContext(ctx, `
		CREATE TABLE schema_migrations (
			version INTEGER PRIMARY KEY, checksum TEXT NOT NULL,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT now())`); err != nil {
		t.Fatal(err)
	}
	applyMigrationsUpTo(t, db, 9)
	if _, err := db.ExecContext(ctx, `
		INSERT INTO accounts(id, username, password_hash, created_at)
		VALUES('a1', 'owner', 'hash', '2026-01-01T00:00:00Z');
		INSERT INTO books(id, owner_id, title, author, created_at)
		VALUES('b1', 'a1', '书', '', '2026-01-02T00:00:00Z');
		INSERT INTO sources(id, book_id, filename, encoding, byte_size, char_count, content_sha,
			cleaned, split_at, imported_at)
		VALUES('s1', 'b1', 'a.txt', 'UTF-8', 10, 8, 'sha', TRUE,
			'2026-01-04T00:00:00Z', '2026-01-03T00:00:00Z');
		INSERT INTO chapters(id, book_id, position, title, start_offset, end_offset, char_count,
			content_sha, confidence, abnormal)
		VALUES('c1', 'b1', 0, '第一章', 0, 8, 8, 'sha', 'high', '');
		INSERT INTO model_settings(user_id, base_url, model, input_price, output_price, updated_at)
		VALUES('a1', 'https://api.deepseek.com', 'm', 1, 2, '2026-01-05T00:00:00Z');
		INSERT INTO analysis_tasks(id, book_id, owner_id, status, model, prompt_version,
			created_at, updated_at)
		VALUES('t1', 'b1', 'a1', 'SUCCEEDED', 'm', 'v1',
			'2026-01-06T00:00:00Z', '2026-01-06T01:00:00Z');
		INSERT INTO chapter_analyses(id, task_id, book_id, chapter_id, chapter_sha, status,
			result_json, updated_at)
		VALUES('ca1', 't1', 'b1', 'c1', 'sha', 'SUCCEEDED', '{}', '2026-01-07T00:00:00Z');
		INSERT INTO scenes(id, book_id, ordinal, title, type, segments_json, analysis_json,
			source_sha, created_at)
		VALUES('sc1', 'b1', 1, '场景', 'normal', '[]', '{}', 'sha', '2026-01-08T00:00:00Z');
		INSERT INTO scene_edits(scene_id, overrides_json, base_source_sha, edited_at)
		VALUES('sc1', '{}', 'sha', '2026-01-09T00:00:00Z');
		INSERT INTO storyboard_tasks(id, book_id, owner_id, status, model, prompt_version,
			created_at, updated_at)
		VALUES('st1', 'b1', 'a1', 'SUCCEEDED', 'm', 'v1',
			'2026-01-10T00:00:00Z', '2026-01-10T01:00:00Z');
		INSERT INTO storyboard_edits(book_id, base_task_id, result_json, edited_at)
		VALUES('b1', 'st1', '{}', '2026-01-11T00:00:00Z');
		INSERT INTO model_options(user_id, models_json, updated_at)
		VALUES('a1', '[]', '2026-01-12T00:00:00Z');
		INSERT INTO inspirations(id, owner_id, content, tags_json, created_at, updated_at)
		VALUES('i1', 'a1', '灵感', '[]', '2026-01-13T00:00:00Z', '2026-01-13T01:00:00Z');
		INSERT INTO source_texts(book_id, original, working, updated_at)
		VALUES('b1', 'x'::bytea, 'x'::bytea, '2026-01-14T00:00:00Z');`); err != nil {
		t.Fatal(err)
	}

	applyMigrationsUpTo(t, db, 10)

	type audit struct {
		createdBy sql.NullString
		updatedBy sql.NullString
		createdAt sql.NullString
		updatedAt sql.NullString
	}
	read := func(query string, args ...any) audit {
		t.Helper()
		var row audit
		if err := db.QueryRowContext(ctx, query, args...).Scan(
			&row.createdBy, &row.updatedBy, &row.createdAt, &row.updatedAt); err != nil {
			t.Fatal(err)
		}
		return row
	}
	check := func(name string, row audit, createdBy, updatedBy, createdAt, updatedAt string) {
		t.Helper()
		got := func(value sql.NullString) string {
			if !value.Valid {
				return "<null>"
			}
			return value.String
		}
		if got(row.createdBy) != createdBy || got(row.updatedBy) != updatedBy ||
			got(row.createdAt) != createdAt || got(row.updatedAt) != updatedAt {
			t.Fatalf("%s 审计回填 = %s/%s/%s/%s, want %s/%s/%s/%s", name,
				got(row.createdBy), got(row.updatedBy), got(row.createdAt), got(row.updatedAt),
				createdBy, updatedBy, createdAt, updatedAt)
		}
	}

	account := read(`SELECT created_by, updated_by, created_at, updated_at FROM accounts WHERE id = 'a1'`)
	check("accounts", account, "<null>", "<null>", "2026-01-01T00:00:00Z", "2026-01-01T00:00:00Z")
	book := read(`SELECT created_by, updated_by, created_at, updated_at FROM books WHERE id = 'b1'`)
	check("books", book, "a1", "a1", "2026-01-02T00:00:00Z", "2026-01-02T00:00:00Z")
	source := read(`SELECT created_by, updated_by, created_at, updated_at FROM sources WHERE id = 's1'`)
	check("sources", source, "a1", "a1", "2026-01-03T00:00:00Z", "2026-01-04T00:00:00Z")
	chapter := read(`SELECT created_by, updated_by, created_at, updated_at FROM chapters WHERE id = 'c1'`)
	check("chapters", chapter, "a1", "a1", "2026-01-03T00:00:00Z", "2026-01-03T00:00:00Z")
	settings := read(`SELECT created_by, updated_by, created_at, updated_at FROM model_settings WHERE user_id = 'a1'`)
	check("model_settings", settings, "a1", "a1", "2026-01-05T00:00:00Z", "2026-01-05T00:00:00Z")
	task := read(`SELECT created_by, updated_by, created_at, updated_at FROM analysis_tasks WHERE id = 't1'`)
	check("analysis_tasks", task, "a1", "a1", "2026-01-06T00:00:00Z", "2026-01-06T01:00:00Z")
	analysis := read(`SELECT created_by, updated_by, created_at, updated_at FROM chapter_analyses WHERE id = 'ca1'`)
	check("chapter_analyses", analysis, "a1", "a1", "2026-01-07T00:00:00Z", "2026-01-07T00:00:00Z")
	scene := read(`SELECT created_by, updated_by, created_at, updated_at FROM scenes WHERE id = 'sc1'`)
	check("scenes", scene, "a1", "a1", "2026-01-08T00:00:00Z", "2026-01-08T00:00:00Z")
	sceneEdit := read(`SELECT created_by, updated_by, created_at, updated_at FROM scene_edits WHERE scene_id = 'sc1'`)
	check("scene_edits", sceneEdit, "a1", "a1", "2026-01-09T00:00:00Z", "2026-01-09T00:00:00Z")
	boardTask := read(`SELECT created_by, updated_by, created_at, updated_at FROM storyboard_tasks WHERE id = 'st1'`)
	check("storyboard_tasks", boardTask, "a1", "a1", "2026-01-10T00:00:00Z", "2026-01-10T01:00:00Z")
	boardEdit := read(`SELECT created_by, updated_by, created_at, updated_at FROM storyboard_edits WHERE book_id = 'b1'`)
	check("storyboard_edits", boardEdit, "a1", "a1", "2026-01-11T00:00:00Z", "2026-01-11T00:00:00Z")
	options := read(`SELECT created_by, updated_by, created_at, updated_at FROM model_options WHERE user_id = 'a1'`)
	check("model_options", options, "a1", "a1", "2026-01-12T00:00:00Z", "2026-01-12T00:00:00Z")
	inspiration := read(`SELECT created_by, updated_by, created_at, updated_at FROM inspirations WHERE id = 'i1'`)
	check("inspirations", inspiration, "a1", "a1", "2026-01-13T00:00:00Z", "2026-01-13T01:00:00Z")
	text := read(`SELECT created_by, updated_by, created_at, updated_at FROM source_texts WHERE book_id = 'b1'`)
	check("source_texts", text, "a1", "a1", "2026-01-03T00:00:00Z", "2026-01-14T00:00:00Z")
}

func TestAuditActorDeleteSetsNullAndTimestampDefaults(t *testing.T) {
	db, err := Open(testdb.DSN(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	ctx := context.Background()
	if _, err := db.ExecContext(ctx, `
		INSERT INTO accounts(id, username, password_hash, created_at)
		VALUES('a1', 'owner', 'hash', '2026-01-01T00:00:00Z'),
			('a2', 'actor', 'hash', '2026-01-01T00:00:00Z');
		UPDATE accounts SET created_by = 'a2' WHERE id = 'a1';
		INSERT INTO books(id, owner_id, title, created_at, created_by, updated_by)
		VALUES('b1', 'a1', '书', '2026-01-02T00:00:00Z', 'a2', 'a2');
		INSERT INTO books(id, owner_id, title, created_at)
		VALUES('b2', 'a1', '默认时间', '2026-01-03T00:00:00Z');`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "DELETE FROM accounts WHERE id = 'a2'"); err != nil {
		t.Fatal(err)
	}
	var accountActor sql.NullString
	if err := db.QueryRowContext(ctx, "SELECT created_by FROM accounts WHERE id = 'a1'").Scan(&accountActor); err != nil {
		t.Fatal(err)
	}
	if accountActor.Valid {
		t.Fatalf("删除账号后 accounts.created_by = %q, want NULL", accountActor.String)
	}
	var createdBy, updatedBy sql.NullString
	if err := db.QueryRowContext(ctx,
		"SELECT created_by, updated_by FROM books WHERE id = 'b1'").Scan(&createdBy, &updatedBy); err != nil {
		t.Fatal(err)
	}
	if createdBy.Valid || updatedBy.Valid {
		t.Fatalf("删除账号后 books 审计 actor = %v/%v, want NULL/NULL", createdBy, updatedBy)
	}
	var updatedAt string
	if err := db.QueryRowContext(ctx, "SELECT updated_at FROM books WHERE id = 'b2'").Scan(&updatedAt); err != nil {
		t.Fatal(err)
	}
	if len(updatedAt) != len("2026-01-03T00:00:00Z") || !strings.HasSuffix(updatedAt, "Z") {
		t.Fatalf("更新列默认值 = %q, want UTC RFC3339", updatedAt)
	}
}
