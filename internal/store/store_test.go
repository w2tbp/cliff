package store

import (
	"path/filepath"
	"testing"
)

func openTemp(t *testing.T) *DB {
	t.Helper()
	db, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestMigrateSetsUserVersion(t *testing.T) {
	db := openTemp(t)
	var v int
	if err := db.QueryRow("PRAGMA user_version").Scan(&v); err != nil {
		t.Fatal(err)
	}
	if v != 5 {
		t.Fatalf("user_version = %d, want 5", v)
	}
}

func TestAccountsRoundTrip(t *testing.T) {
	db := openTemp(t)
	_, err := db.Exec("INSERT INTO accounts (id, username, password_hash, created_at) VALUES (?, ?, ?, ?)",
		"a1", "Alice", "hash", "2026-12-03T00:00:00Z")
	if err != nil {
		t.Fatal(err)
	}
	// username 为 NOCASE：大小写不同视为同一账号。
	var id string
	if err := db.QueryRow("SELECT id FROM accounts WHERE username = ?", "alice").Scan(&id); err != nil {
		t.Fatalf("NOCASE 查询失败: %v", err)
	}
	if id != "a1" {
		t.Fatalf("id = %s, want a1", id)
	}
	if _, err := db.Exec("INSERT INTO accounts (id, username, password_hash, created_at) VALUES (?, ?, ?, ?)",
		"a2", "ALICE", "hash", "2026-12-03T00:00:00Z"); err == nil {
		t.Fatal("重复用户名应违反唯一约束")
	}
}

func TestForeignKeyCascade(t *testing.T) {
	db := openTemp(t)
	if _, err := db.Exec("INSERT INTO accounts (id, username, password_hash, created_at) VALUES ('a1','u','h','t')"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO sessions (id, account_id, csrf_token, created_at, expires_at) VALUES ('s1','a1','c','t','t')"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("DELETE FROM accounts WHERE id = 'a1'"); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := db.QueryRow("SELECT COUNT(*) FROM sessions").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("级联删除后 sessions = %d, want 0", n)
	}
}

func TestReopenIsIdempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	for i := 0; i < 2; i++ {
		db, err := Open(path)
		if err != nil {
			t.Fatalf("第 %d 次 Open: %v", i+1, err)
		}
		db.Close()
	}
}
