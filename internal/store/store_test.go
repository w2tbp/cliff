package store

import (
	"context"
	"errors"
	"strings"
	"testing"

	"cliff/internal/testdb"
)

func openTest(t *testing.T) *DB {
	t.Helper()
	db, err := Open(testdb.DSN(t))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestMigrateRecordsVersions(t *testing.T) {
	db := openTest(t)
	var count, maxVersion int
	if err := db.QueryRow("SELECT COUNT(*), COALESCE(MAX(version), 0) FROM schema_migrations").
		Scan(&count, &maxVersion); err != nil {
		t.Fatal(err)
	}
	if count != 11 || maxVersion != 11 {
		t.Fatalf("migrations count=%d max=%d, want 11/11", count, maxVersion)
	}
	var empty int
	if err := db.QueryRow("SELECT COUNT(*) FROM schema_migrations WHERE checksum = '' OR applied_at IS NULL").
		Scan(&empty); err != nil {
		t.Fatal(err)
	}
	if empty != 0 {
		t.Fatalf("迁移记录缺少校验和或时间: %d", empty)
	}
}

func TestAccountsRoundTrip(t *testing.T) {
	db := openTest(t)
	_, err := db.Exec("INSERT INTO accounts (id, username, password_hash, created_at) VALUES ($1, $2, $3, $4)",
		"a1", "Alice", "hash", "2026-12-03T00:00:00Z")
	if err != nil {
		t.Fatal(err)
	}
	// username 大小写不敏感：大小写不同视为同一账号。
	var id string
	if err := db.QueryRow("SELECT id FROM accounts WHERE lower(username) = lower($1)", "alice").Scan(&id); err != nil {
		t.Fatalf("大小写不敏感查询失败: %v", err)
	}
	if id != "a1" {
		t.Fatalf("id = %s, want a1", id)
	}
	_, err = db.Exec("INSERT INTO accounts (id, username, password_hash, created_at) VALUES ($1, $2, $3, $4)",
		"a2", "ALICE", "hash", "2026-12-03T00:00:00Z")
	if err == nil {
		t.Fatal("重复用户名应违反唯一约束")
	}
	if !IsUniqueViolation(err) {
		t.Fatalf("错误不是唯一约束冲突: %v", err)
	}
}

func TestForeignKeyCascade(t *testing.T) {
	db := openTest(t)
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
	dsn := testdb.DSN(t)
	for i := 0; i < 2; i++ {
		db, err := Open(dsn)
		if err != nil {
			t.Fatalf("第 %d 次 Open: %v", i+1, err)
		}
		db.Close()
	}
}

func TestServiceLockReleases(t *testing.T) {
	db := openTest(t)
	release, err := AcquireServiceLock(context.Background(), db.DB)
	if err != nil {
		t.Fatalf("首次获取服务锁: %v", err)
	}
	if _, err := AcquireServiceLock(context.Background(), db.DB); !errors.Is(err, ErrServiceRunning) {
		t.Fatalf("第二个实例应被拒绝，err = %v", err)
	}
	release()
	release, err = AcquireServiceLock(context.Background(), db.DB)
	if err != nil {
		t.Fatalf("释放后应能重新获取服务锁: %v", err)
	}
	release()
}

func TestChecksumMismatchRejected(t *testing.T) {
	dsn := testdb.DSN(t)
	db, err := Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE schema_migrations SET checksum = 'tampered' WHERE version = 1"); err != nil {
		db.Close()
		t.Fatal(err)
	}
	db.Close()
	reopened, err := Open(dsn)
	if err == nil {
		reopened.Close()
		t.Fatal("迁移校验和不一致时应拒绝启动")
	}
	if !strings.Contains(err.Error(), "校验和") {
		t.Fatalf("错误信息不够明确: %v", err)
	}
}

func TestRedactDSN(t *testing.T) {
	dsn := "postgres://cliff:s3cret@127.0.0.1:5432/cliff?sslmode=disable"
	message := redactDSN("connect failed: "+dsn+" password=s3cret", dsn)
	if strings.Contains(message, dsn) || strings.Contains(message, "s3cret") {
		t.Fatalf("错误信息仍包含连接串或密码: %s", message)
	}
}
