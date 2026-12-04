package book

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cliff/internal/httpx"
	"cliff/internal/store"
	"cliff/internal/testdb"
)

type testEnv struct {
	svc    *Service
	db     *store.DB
	texts  string
	ownerA string
	ownerB string
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	dir := t.TempDir()
	db, err := store.Open(testdb.DSN(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	for _, account := range []struct{ id, username string }{
		{"owner-a", "owner_a"},
		{"owner-b", "owner_b"},
	} {
		if _, err := db.Exec(
			"INSERT INTO accounts(id, username, password_hash, created_at) VALUES($1, $2, 'hash', '2026-12-03T00:00:00Z')",
			account.id, account.username); err != nil {
			t.Fatal(err)
		}
	}
	texts := filepath.Join(dir, "texts")
	if err := os.MkdirAll(texts, 0o700); err != nil {
		t.Fatal(err)
	}
	return &testEnv{svc: New(db, texts), db: db, texts: texts, ownerA: "owner-a", ownerB: "owner-b"}
}

func errorCode(t *testing.T, err error) string {
	t.Helper()
	var businessError *httpx.Error
	if !errors.As(err, &businessError) {
		t.Fatalf("期望业务错误，得到 %v", err)
	}
	return businessError.Code
}

func TestBookCRUDAndOwnership(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	book, err := env.svc.Create(ctx, env.ownerA, "  测试书  ", "  作者  ")
	if err != nil {
		t.Fatal(err)
	}
	if book.Title != "测试书" || book.Author != "作者" || book.Status != "empty" || book.CreatedAt == "" {
		t.Fatalf("book = %+v", book)
	}

	list, err := env.svc.List(ctx, env.ownerA)
	if err != nil || len(list) != 1 || list[0].ID != book.ID {
		t.Fatalf("list = %+v, err = %v", list, err)
	}
	if other, err := env.svc.List(ctx, env.ownerB); err != nil || len(other) != 0 {
		t.Fatalf("他人列表 = %+v, err = %v", other, err)
	}

	if _, err := env.svc.Get(ctx, env.ownerA, book.ID); err != nil {
		t.Fatalf("本人获取失败: %v", err)
	}
	if _, err := env.svc.Get(ctx, env.ownerB, book.ID); errorCode(t, err) != "FORBIDDEN" {
		t.Fatalf("越权应 403，得到 %v", err)
	}
	if _, err := env.svc.Get(ctx, env.ownerA, "missing"); errorCode(t, err) != "NOT_FOUND" {
		t.Fatalf("不存在应 404，得到 %v", err)
	}

	if _, err := env.svc.Create(ctx, env.ownerA, strings.Repeat("长", 121), ""); errorCode(t, err) != "INVALID_INPUT" {
		t.Fatalf("超长书名应 400，得到 %v", err)
	}
	if _, err := env.svc.Create(ctx, env.ownerA, "  ", ""); errorCode(t, err) != "INVALID_INPUT" {
		t.Fatalf("空书名应 400，得到 %v", err)
	}
	if _, err := env.svc.Create(ctx, env.ownerA, "书", strings.Repeat("长", 81)); errorCode(t, err) != "INVALID_INPUT" {
		t.Fatalf("超长作者应 400，得到 %v", err)
	}
}

func TestBookStatusDerivation(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	book, err := env.svc.Create(ctx, env.ownerA, "状态书", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := env.db.Exec(`
		INSERT INTO sources(id, book_id, filename, encoding, byte_size, char_count, content_sha, cleaned, split_at, imported_at)
		VALUES('source-1', $1, 'a.txt', 'UTF-8', 10, 8, 'sha', FALSE, NULL, '2026-12-03T00:00:00Z')`,
		book.ID); err != nil {
		t.Fatal(err)
	}
	imported, err := env.svc.Get(ctx, env.ownerA, book.ID)
	if err != nil || imported.Status != "imported" {
		t.Fatalf("status = %+v, err = %v", imported, err)
	}
	if _, err := env.db.Exec(`
		INSERT INTO chapters(id, book_id, position, title, start_offset, end_offset, char_count, content_sha, confidence, abnormal)
		VALUES('chapter-1', $1, 0, '第一章', 0, 10, 8, 'sha', 'high', '')`,
		book.ID); err != nil {
		t.Fatal(err)
	}
	ready, err := env.svc.Get(ctx, env.ownerA, book.ID)
	if err != nil || ready.Status != "ready" {
		t.Fatalf("status = %+v, err = %v", ready, err)
	}
}

func TestDeleteBookRemovesFilesAndRows(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	book, err := env.svc.Create(ctx, env.ownerA, "待删书", "")
	if err != nil {
		t.Fatal(err)
	}
	directory := filepath.Join(env.texts, book.ID)
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "working.txt"), []byte("正文"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := env.svc.Delete(ctx, env.ownerB, book.ID); errorCode(t, err) != "FORBIDDEN" {
		t.Fatalf("越权删除应 403，得到 %v", err)
	}
	if _, err := os.Stat(directory); err != nil {
		t.Fatalf("越权删除不应清理文件: %v", err)
	}
	if err := env.svc.Delete(ctx, env.ownerA, book.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(directory); !os.IsNotExist(err) {
		t.Fatalf("文件目录应被删除, err = %v", err)
	}
	if _, err := env.svc.Get(ctx, env.ownerA, book.ID); errorCode(t, err) != "NOT_FOUND" {
		t.Fatalf("删除后应 404，得到 %v", err)
	}
}
