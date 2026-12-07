// Package backup 生成和恢复 cliff 的一体化备份：PostgreSQL 转储、模型主密钥与 manifest。
package backup

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	_ "github.com/jackc/pgx/v5/stdlib"

	"cliff/internal/appdir"
	"cliff/internal/store"
)

type CreateOptions struct {
	Dirs        appdir.Dirs
	DatabaseURL string
	OutputPath  string
	AppVersion  string
}

type CreateResult struct {
	OutputPath       string
	Size             int64
	MigrationVersion int
	IncludesModelKey bool
}

type RestoreOptions struct {
	Dirs        appdir.Dirs
	DatabaseURL string
	ArchivePath string
	Force       bool
}

type RestoreResult struct {
	AppVersion       string
	MigrationVersion int
	RestoredModelKey bool
	ReplacedExisting bool
}

// Create 使用外部 pg_dump 生成一致性转储，并与 model.key、manifest 一起打包。
func Create(ctx context.Context, options CreateOptions) (CreateResult, error) {
	var result CreateResult
	if strings.TrimSpace(options.OutputPath) == "" {
		return result, errors.New("请用 -o 指定备份文件路径")
	}
	if _, err := os.Stat(options.OutputPath); err == nil {
		return result, fmt.Errorf("备份文件已存在，拒绝覆盖: %s", options.OutputPath)
	} else if !errors.Is(err, os.ErrNotExist) {
		return result, err
	}
	version := options.AppVersion
	if version == "" {
		version = "dev"
	}
	if err := os.MkdirAll(options.Dirs.Private, 0o700); err != nil {
		return result, fmt.Errorf("准备数据目录失败: %w", err)
	}

	db, err := openDatabase(ctx, options.DatabaseURL)
	if err != nil {
		return result, err
	}
	defer db.Close()
	migrationVersion, err := queryMigrationVersion(ctx, db)
	if err != nil {
		return result, err
	}

	tempDir, err := os.MkdirTemp("", "cliff-backup-*")
	if err != nil {
		return result, fmt.Errorf("创建临时目录失败: %w", err)
	}
	defer os.RemoveAll(tempDir)

	dumpPath := filepath.Join(tempDir, databaseName)
	if err := pgDump(ctx, options.DatabaseURL, dumpPath); err != nil {
		return result, err
	}
	dumpInfo, err := os.Stat(dumpPath)
	if err != nil {
		return result, fmt.Errorf("读取数据库转储失败: %w", err)
	}
	if dumpInfo.Size() == 0 {
		return result, errors.New("pg_dump 生成的转储为空")
	}

	manifest := Manifest{
		FormatVersion:    formatVersion,
		AppVersion:       version,
		MigrationVersion: migrationVersion,
		CreatedAt:        time.Now().UTC().Format(time.RFC3339),
		Files:            make(map[string]FileRecord),
	}
	entries := make([]archiveEntry, 0, 3)
	if err := addArchiveFile(manifest, &entries, databaseName, dumpPath); err != nil {
		return result, err
	}

	keyPath := filepath.Join(options.Dirs.Private, "model.key")
	switch info, err := os.Stat(keyPath); {
	case err == nil:
		if info.IsDir() {
			return result, fmt.Errorf("模型密钥路径不是文件: %s", keyPath)
		}
		target := filepath.Join(tempDir, filepath.FromSlash(modelKeyName))
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return result, err
		}
		data, err := os.ReadFile(keyPath)
		if err != nil {
			return result, fmt.Errorf("读取模型密钥失败: %w", err)
		}
		if err := os.WriteFile(target, data, archiveFileMode); err != nil {
			return result, fmt.Errorf("复制模型密钥失败: %w", err)
		}
		if err := addArchiveFile(manifest, &entries, modelKeyName, target); err != nil {
			return result, err
		}
		result.IncludesModelKey = true
	case errors.Is(err, os.ErrNotExist):
	default:
		return result, fmt.Errorf("检查模型密钥失败: %w", err)
	}

	manifestData, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return result, err
	}
	manifestPath := filepath.Join(tempDir, manifestName)
	if err := os.WriteFile(manifestPath, append(manifestData, '\n'), archiveFileMode); err != nil {
		return result, fmt.Errorf("写入 manifest 失败: %w", err)
	}
	entries = append([]archiveEntry{{Name: manifestName, Path: manifestPath}}, entries...)

	if err := writeArchive(options.OutputPath, entries); err != nil {
		os.Remove(options.OutputPath)
		return result, fmt.Errorf("写入备份归档失败: %w", err)
	}
	archiveInfo, err := os.Stat(options.OutputPath)
	if err != nil {
		return result, fmt.Errorf("读取备份归档失败: %w", err)
	}
	result.OutputPath = options.OutputPath
	result.Size = archiveInfo.Size()
	result.MigrationVersion = migrationVersion
	return result, nil
}

func addArchiveFile(manifest Manifest, entries *[]archiveEntry, name, source string) error {
	info, err := os.Stat(source)
	if err != nil {
		return err
	}
	hash, err := hashFile(source)
	if err != nil {
		return fmt.Errorf("计算 %s 校验和失败: %w", name, err)
	}
	manifest.Files[name] = FileRecord{Size: info.Size(), SHA256: hash}
	*entries = append(*entries, archiveEntry{Name: name, Path: source})
	return nil
}

// Restore 校验归档、要求服务停写，并把数据库与模型密钥恢复到目标 data-dir。
func Restore(ctx context.Context, options RestoreOptions) (RestoreResult, error) {
	var result RestoreResult
	if strings.TrimSpace(options.ArchivePath) == "" {
		return result, errors.New("请指定备份归档路径")
	}
	if err := os.MkdirAll(options.Dirs.Private, 0o700); err != nil {
		return result, fmt.Errorf("准备数据目录失败: %w", err)
	}
	tempDir, err := os.MkdirTemp("", "cliff-restore-*")
	if err != nil {
		return result, fmt.Errorf("创建临时目录失败: %w", err)
	}
	defer os.RemoveAll(tempDir)
	manifest, err := readArchive(options.ArchivePath, tempDir)
	if err != nil {
		return result, fmt.Errorf("校验备份归档失败: %w", err)
	}

	lockDB, err := openDatabase(ctx, options.DatabaseURL)
	if err != nil {
		return result, err
	}
	defer lockDB.Close()
	release, err := store.AcquireServiceLock(ctx, lockDB)
	if errors.Is(err, store.ErrServiceRunning) {
		return result, errors.New("检测到 cliff 服务正在使用该数据库，请先停止服务再恢复")
	}
	if err != nil {
		return result, err
	}
	defer release()

	db, err := openDatabase(ctx, options.DatabaseURL)
	if err != nil {
		return result, err
	}
	defer db.Close()
	empty, err := databaseEmpty(ctx, db)
	if err != nil {
		return result, err
	}
	if !empty && !options.Force {
		return result, errors.New("目标数据库非空；确认覆盖请加 --force")
	}
	if err := pgRestore(ctx, options.DatabaseURL, filepath.Join(tempDir, databaseName), !empty); err != nil {
		return result, err
	}
	db.Close()
	verifyDB, err := openDatabase(ctx, options.DatabaseURL)
	if err != nil {
		return result, err
	}
	defer verifyDB.Close()
	actualVersion, err := queryMigrationVersion(ctx, verifyDB)
	if err != nil {
		return result, err
	}
	if actualVersion != manifest.MigrationVersion {
		return result, fmt.Errorf("恢复后迁移版本 %d 与备份记录 %d 不一致", actualVersion, manifest.MigrationVersion)
	}
	if _, ok := manifest.Files[modelKeyName]; ok {
		source := filepath.Join(tempDir, filepath.FromSlash(modelKeyName))
		if err := restoreFile(source, filepath.Join(options.Dirs.Private, "model.key")); err != nil {
			return result, fmt.Errorf("恢复模型密钥失败: %w", err)
		}
		result.RestoredModelKey = true
	}
	result.AppVersion = manifest.AppVersion
	result.MigrationVersion = manifest.MigrationVersion
	result.ReplacedExisting = !empty
	return result, nil
}

func openDatabase(ctx context.Context, dsn string) (*sql.DB, error) {
	if strings.TrimSpace(dsn) == "" {
		return nil, errors.New("数据库连接串为空：请设置 CLIFF_DATABASE_URL 或 --database-url")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, fmt.Errorf("初始化 PostgreSQL 连接失败: %s", dsnError(dsn, err))
	}
	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := db.PingContext(pingCtx); err != nil {
		db.Close()
		return nil, fmt.Errorf("连接 PostgreSQL 失败: %s", dsnError(dsn, err))
	}
	return db, nil
}

func dsnError(dsn string, err error) string {
	password := ""
	if config, parseErr := pgconn.ParseConfig(dsn); parseErr == nil {
		password = config.Password
	}
	return redactText(err.Error(), dsn, password)
}

func queryMigrationVersion(ctx context.Context, db *sql.DB) (int, error) {
	var version int
	err := db.QueryRowContext(ctx, "SELECT COALESCE(MAX(version), 0) FROM schema_migrations").Scan(&version)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "42P01" {
			return 0, errors.New("数据库尚未初始化（缺少 schema_migrations），请先运行 cliff serve 完成迁移")
		}
		return 0, fmt.Errorf("读取迁移版本失败: %s", dsnError("", err))
	}
	return version, nil
}

func databaseEmpty(ctx context.Context, db *sql.DB) (bool, error) {
	var count int
	err := db.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM pg_catalog.pg_class c
		JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname NOT IN ('pg_catalog', 'information_schema')
		  AND n.nspname NOT LIKE 'pg_toast%'
		  AND n.nspname NOT LIKE 'pg_temp_%'`).Scan(&count)
	if err != nil {
		return false, fmt.Errorf("检查目标数据库失败: %w", err)
	}
	return count == 0, nil
}

func restoreFile(source, target string) error {
	data, err := os.ReadFile(source)
	if err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(target), ".model.key-*")
	if err != nil {
		return err
	}
	tempName := temp.Name()
	defer os.Remove(tempName)
	if _, err := temp.Write(data); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Chmod(archiveFileMode); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(tempName, target)
}
