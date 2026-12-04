// Package store 是 cliff 访问 PostgreSQL 的唯一入口：连接池、嵌入式迁移。
//
// 迁移规则：migrations/NNNN-*.sql 按编号顺序执行，schema_migrations 记录已应用的
// 版本与文件校验和；已发布的迁移文件只增不改。
package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	_ "github.com/jackc/pgx/v5/stdlib"
)

//go:embed migrations/*.sql
var migrations embed.FS

const (
	connectTimeout   = 10 * time.Second
	migrationLockKey = int64(0x636C696666) // "cliff"，进程间迁移互斥
)

type DB struct {
	*sql.DB
}

// Open 连接 PostgreSQL 并应用未执行的迁移。dsn 由调用方从配置读取，错误信息不包含 dsn。
func Open(dsn string) (*DB, error) {
	if strings.TrimSpace(dsn) == "" {
		return nil, errors.New("数据库连接串为空：请设置 CLIFF_DATABASE_URL 或 --database-url")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, fmt.Errorf("初始化 PostgreSQL 连接失败: %s", redactDSN(err.Error(), dsn))
	}
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(time.Hour)
	db.SetConnMaxIdleTime(15 * time.Minute)

	ctx, cancel := context.WithTimeout(context.Background(), connectTimeout)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("连接 PostgreSQL 失败: %s", redactDSN(err.Error(), dsn))
	}
	if err := migrate(ctx, db); err != nil {
		db.Close()
		return nil, err
	}
	return &DB{db}, nil
}

// redactDSN 从错误文本中移除连接串与密码，避免启动日志泄露凭据。
func redactDSN(message, dsn string) string {
	if dsn != "" {
		message = strings.ReplaceAll(message, dsn, "[database-url]")
	}
	if parsed, err := url.Parse(dsn); err == nil && parsed.User != nil {
		if password, ok := parsed.User.Password(); ok && password != "" {
			message = strings.ReplaceAll(message, password, "******")
		}
	}
	return message
}

// IsUniqueViolation 判断 PostgreSQL 唯一约束冲突（SQLSTATE 23505）。
func IsUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

type migrationFile struct {
	version  int
	name     string
	body     string
	checksum string
}

func migrate(ctx context.Context, db *sql.DB) error {
	conn, err := db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("获取迁移连接失败: %w", err)
	}
	defer conn.Close()

	if _, err := conn.ExecContext(ctx, "SELECT pg_advisory_lock($1)", migrationLockKey); err != nil {
		return fmt.Errorf("获取迁移锁失败: %w", err)
	}
	defer func() {
		unlockCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		conn.ExecContext(unlockCtx, "SELECT pg_advisory_unlock($1)", migrationLockKey)
	}()

	if _, err := conn.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version    INTEGER PRIMARY KEY,
			checksum   TEXT NOT NULL,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
		)`); err != nil {
		return fmt.Errorf("创建 schema_migrations 失败: %w", err)
	}

	applied, err := loadApplied(ctx, conn)
	if err != nil {
		return err
	}
	files, err := loadMigrations()
	if err != nil {
		return err
	}
	known := make(map[int]migrationFile, len(files))
	for _, file := range files {
		if _, ok := known[file.version]; ok {
			return fmt.Errorf("迁移编号重复: %d", file.version)
		}
		known[file.version] = file
	}
	for version, checksum := range applied {
		file, ok := known[version]
		if !ok {
			return fmt.Errorf("数据库已应用未知迁移 %d，请检查程序版本", version)
		}
		if file.checksum != checksum {
			return fmt.Errorf("迁移 %s 校验和不一致，已发布的迁移不允许修改", file.name)
		}
	}

	for _, file := range files {
		if _, ok := applied[file.version]; ok {
			continue
		}
		tx, err := conn.BeginTx(ctx, nil)
		if err != nil {
			return fmt.Errorf("开始迁移 %s 失败: %w", file.name, err)
		}
		if _, err := tx.ExecContext(ctx, file.body); err != nil {
			tx.Rollback()
			return fmt.Errorf("迁移 %s 失败: %w", file.name, err)
		}
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO schema_migrations(version, checksum) VALUES($1, $2)",
			file.version, file.checksum); err != nil {
			tx.Rollback()
			return fmt.Errorf("记录迁移 %s 失败: %w", file.name, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("提交迁移 %s 失败: %w", file.name, err)
		}
	}
	return nil
}

func loadApplied(ctx context.Context, conn *sql.Conn) (map[int]string, error) {
	rows, err := conn.QueryContext(ctx, "SELECT version, checksum FROM schema_migrations")
	if err != nil {
		return nil, fmt.Errorf("读取迁移记录失败: %w", err)
	}
	defer rows.Close()
	applied := make(map[int]string)
	for rows.Next() {
		var version int
		var checksum string
		if err := rows.Scan(&version, &checksum); err != nil {
			return nil, fmt.Errorf("读取迁移记录失败: %w", err)
		}
		applied[version] = checksum
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("读取迁移记录失败: %w", err)
	}
	return applied, nil
}

func loadMigrations() ([]migrationFile, error) {
	entries, err := migrations.ReadDir("migrations")
	if err != nil {
		return nil, err
	}
	files := make([]migrationFile, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		version, err := migrationNumber(name)
		if err != nil {
			return nil, err
		}
		body, err := migrations.ReadFile("migrations/" + name)
		if err != nil {
			return nil, err
		}
		sum := sha256.Sum256(body)
		files = append(files, migrationFile{
			version:  version,
			name:     name,
			body:     string(body),
			checksum: hex.EncodeToString(sum[:]),
		})
	}
	sort.Slice(files, func(i, j int) bool { return files[i].version < files[j].version })
	return files, nil
}

func migrationNumber(name string) (int, error) {
	i := strings.IndexByte(name, '-')
	if i <= 0 {
		return 0, fmt.Errorf("迁移文件名缺少编号前缀: %s", name)
	}
	return strconv.Atoi(name[:i])
}
