// Package testdb 为集成测试提供隔离的 PostgreSQL schema。
package testdb

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"
)

// DSN 在 CLIFF_TEST_DATABASE_URL 指向的数据库中创建独立 schema，返回带 search_path
// 的连接串；测试结束时删除该 schema。数据库与账号需预先创建，凭据只从环境变量读取。
func DSN(t *testing.T) string {
	t.Helper()
	base := os.Getenv("CLIFF_TEST_DATABASE_URL")
	if strings.TrimSpace(base) == "" {
		t.Fatal("缺少 CLIFF_TEST_DATABASE_URL：请先准备测试数据库并导出连接串（见 docs/development.md）")
	}
	admin, err := sql.Open("pgx", base)
	if err != nil {
		t.Fatalf("打开测试数据库失败: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := admin.PingContext(ctx); err != nil {
		admin.Close()
		t.Fatalf("连接测试数据库失败: %v", err)
	}
	schema := "test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err := admin.ExecContext(ctx, "CREATE SCHEMA "+schema); err != nil {
		admin.Close()
		t.Fatalf("创建测试 schema 失败: %v", err)
	}
	t.Cleanup(func() {
		dropCtx, dropCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer dropCancel()
		if _, err := admin.ExecContext(dropCtx, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Logf("清理测试 schema %s 失败: %v", schema, err)
		}
		admin.Close()
	})
	return withSearchPath(t, base, schema)
}

func withSearchPath(t *testing.T, base, schema string) string {
	t.Helper()
	parsed, err := url.Parse(base)
	if err != nil || (parsed.Scheme != "postgres" && parsed.Scheme != "postgresql") {
		t.Fatalf("CLIFF_TEST_DATABASE_URL 需为 postgres:// 或 postgresql:// 连接串")
	}
	query := parsed.Query()
	query.Set("search_path", schema)
	parsed.RawQuery = query.Encode()
	return parsed.String()
}
