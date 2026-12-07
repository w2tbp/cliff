package backup

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cliff/internal/appdir"
	"cliff/internal/store"
	"cliff/internal/testdb"
)

func writeTestFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	target := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte(content), archiveFileMode); err != nil {
		t.Fatal(err)
	}
	return target
}

func buildTestArchive(t *testing.T, dir, archivePath string) Manifest {
	t.Helper()
	dump := writeTestFile(t, dir, databaseName, "database-dump")
	key := writeTestFile(t, dir, modelKeyName, "model-key-bytes")
	manifest := Manifest{
		FormatVersion:    formatVersion,
		AppVersion:       "test-version",
		MigrationVersion: 9,
		CreatedAt:        "2026-12-06T00:00:00Z",
		Files:            make(map[string]FileRecord),
	}
	for name, source := range map[string]string{databaseName: dump, modelKeyName: key} {
		info, err := os.Stat(source)
		if err != nil {
			t.Fatal(err)
		}
		hash, err := hashFile(source)
		if err != nil {
			t.Fatal(err)
		}
		manifest.Files[name] = FileRecord{Size: info.Size(), SHA256: hash}
	}
	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	manifestPath := filepath.Join(dir, manifestName)
	if err := os.WriteFile(manifestPath, data, archiveFileMode); err != nil {
		t.Fatal(err)
	}
	entries := []archiveEntry{
		{Name: manifestName, Path: manifestPath},
		{Name: databaseName, Path: dump},
		{Name: modelKeyName, Path: key},
	}
	if err := writeArchive(archivePath, entries); err != nil {
		t.Fatal(err)
	}
	return manifest
}

func TestArchiveRoundTrip(t *testing.T) {
	source := t.TempDir()
	archivePath := filepath.Join(t.TempDir(), "backup.tar.gz")
	want := buildTestArchive(t, source, archivePath)
	target := t.TempDir()
	got, err := readArchive(archivePath, target)
	if err != nil {
		t.Fatal(err)
	}
	if got.AppVersion != want.AppVersion || got.MigrationVersion != want.MigrationVersion ||
		got.MigrationVersion != 9 || len(got.Files) != 2 {
		t.Fatalf("manifest = %+v", got)
	}
	data, err := os.ReadFile(filepath.Join(target, modelKeyName))
	if err != nil || string(data) != "model-key-bytes" {
		t.Fatalf("model.key = %q, err = %v", data, err)
	}
	info, err := os.Stat(filepath.Join(target, modelKeyName))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("model.key 权限 = %v, err = %v", info.Mode().Perm(), err)
	}
}

func TestArchiveRefusesOverwrite(t *testing.T) {
	source := t.TempDir()
	archivePath := filepath.Join(t.TempDir(), "backup.tar.gz")
	buildTestArchive(t, source, archivePath)
	if err := os.WriteFile(filepath.Join(source, databaseName), []byte("database-DUMP"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeArchive(archivePath, []archiveEntry{
		{Name: manifestName, Path: filepath.Join(source, manifestName)},
		{Name: databaseName, Path: filepath.Join(source, databaseName)},
		{Name: modelKeyName, Path: filepath.Join(source, modelKeyName)},
	}); err == nil {
		t.Fatal("已存在的归档不应被覆盖")
	}
}

func TestReadArchiveDetectsHashMismatch(t *testing.T) {
	source := t.TempDir()
	dump := writeTestFile(t, source, databaseName, "database-dump")
	manifest := Manifest{
		FormatVersion:    formatVersion,
		AppVersion:       "test",
		MigrationVersion: 1,
		CreatedAt:        "2026-12-06T00:00:00Z",
		Files: map[string]FileRecord{
			databaseName: {Size: int64(len("database-dump")), SHA256: strings.Repeat("0", 64)},
		},
	}
	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	manifestPath := filepath.Join(source, manifestName)
	if err := os.WriteFile(manifestPath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	archivePath := filepath.Join(t.TempDir(), "tampered.tar.gz")
	if err := writeArchive(archivePath, []archiveEntry{
		{Name: manifestName, Path: manifestPath},
		{Name: databaseName, Path: dump},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := readArchive(archivePath, t.TempDir()); err == nil || !strings.Contains(err.Error(), "sha256") {
		t.Fatalf("应检测到 sha256 不一致，得到 %v", err)
	}
}

func TestReadArchiveRejectsUnknownFile(t *testing.T) {
	source := t.TempDir()
	archivePath := filepath.Join(t.TempDir(), "unknown.tar.gz")
	buildTestArchive(t, source, archivePath)
	extra := writeTestFile(t, source, "extra.txt", "extra")
	targetDir := t.TempDir()
	if err := os.Remove(archivePath); err != nil {
		t.Fatal(err)
	}
	if err := writeArchive(archivePath, []archiveEntry{
		{Name: manifestName, Path: filepath.Join(source, manifestName)},
		{Name: databaseName, Path: filepath.Join(source, databaseName)},
		{Name: modelKeyName, Path: filepath.Join(source, modelKeyName)},
		{Name: "extra.txt", Path: extra},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := readArchive(archivePath, targetDir); err == nil || !strings.Contains(err.Error(), "未知文件") {
		t.Fatalf("应拒绝未知文件，得到 %v", err)
	}
}

func TestRunPostgresToolMissingBinary(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	err := runPostgresTool(context.Background(), "pg_dump", "postgres://localhost/db", "-Fc")
	if err == nil || !strings.Contains(err.Error(), "未找到 pg_dump") {
		t.Fatalf("应提示缺少 pg_dump，得到 %v", err)
	}
}

func TestPGCommandEnvKeepsPasswordOutOfArgs(t *testing.T) {
	environment, err := pgCommandEnv("postgres://user:secret@127.0.0.1:5433/cliff?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(environment.env, "\n")
	for _, want := range []string{"PGPASSWORD=secret", "PGSSLMODE=disable", "PGUSER=user", "PGDATABASE=cliff"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("缺少环境变量 %s:\n%s", want, joined)
		}
	}
	if strings.Contains(joined, "postgres://user:secret") {
		t.Fatal("连接串不应出现在子进程环境变量中")
	}
}

func TestCreateBackupWithFakePGDump(t *testing.T) {
	dsn := testdb.DSN(t)
	db, err := store.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	fakeBin := t.TempDir()
	script := `#!/bin/sh
out=""
prev=""
for arg in "$@"; do
  if [ "$prev" = "-f" ]; then out="$arg"; fi
  prev="$arg"
done
if [ -z "$out" ]; then echo "missing -f" >&2; exit 2; fi
printf 'fake-database-dump' > "$out"
`
	if err := os.WriteFile(filepath.Join(fakeBin, "pg_dump"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", fakeBin+":"+os.Getenv("PATH"))

	dataDir := t.TempDir()
	dirs, err := appdir.Resolve(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dirs.Private, "model.key"), []byte("0123456789abcdef0123456789abcdef"), 0o600); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(t.TempDir(), "backup.tar.gz")
	result, err := Create(context.Background(), CreateOptions{
		Dirs: dirs, DatabaseURL: dsn, OutputPath: output, AppVersion: "test-version",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.IncludesModelKey || result.MigrationVersion < 9 || result.Size == 0 {
		t.Fatalf("result = %+v", result)
	}
	target := t.TempDir()
	manifest, err := readArchive(output, target)
	if err != nil {
		t.Fatal(err)
	}
	if manifest.AppVersion != "test-version" || manifest.MigrationVersion != result.MigrationVersion {
		t.Fatalf("manifest = %+v", manifest)
	}
	if _, ok := manifest.Files[modelKeyName]; !ok {
		t.Fatal("manifest 缺少 model.key")
	}
}

func TestCreateRefusesExistingOutput(t *testing.T) {
	dirs, err := appdir.Resolve(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(t.TempDir(), "exists.tar.gz")
	if err := os.WriteFile(output, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = Create(context.Background(), CreateOptions{
		Dirs: dirs, DatabaseURL: "postgres://localhost/nope", OutputPath: output,
	})
	if err == nil || !strings.Contains(err.Error(), "已存在") {
		t.Fatalf("应拒绝覆盖已有文件，得到 %v", err)
	}
}

func TestRestoreRefusesNonEmptyTargetWithoutForce(t *testing.T) {
	dsn := testdb.DSN(t)
	db, err := store.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	archivePath := filepath.Join(t.TempDir(), "backup.tar.gz")
	buildTestArchive(t, t.TempDir(), archivePath)
	dirs, err := appdir.Resolve(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	_, err = Restore(context.Background(), RestoreOptions{
		Dirs: dirs, DatabaseURL: dsn, ArchivePath: archivePath,
	})
	if err == nil || !strings.Contains(err.Error(), "非空") {
		t.Fatalf("非空目标库应要求 --force，得到 %v", err)
	}
}
