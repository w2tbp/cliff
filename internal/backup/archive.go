package backup

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

const (
	formatVersion   = 1
	manifestName    = "manifest.json"
	databaseName    = "database.dump"
	modelKeyName    = "private/model.key"
	archiveFileMode = 0o600
)

// Manifest 是归档内的唯一索引；所有文件都必须与 manifest 中记录的大小和 sha256 一致。
type Manifest struct {
	FormatVersion    int                   `json:"formatVersion"`
	AppVersion       string                `json:"appVersion"`
	MigrationVersion int                   `json:"migrationVersion"`
	CreatedAt        string                `json:"createdAt"`
	Files            map[string]FileRecord `json:"files"`
}

type FileRecord struct {
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

type archiveEntry struct {
	Name string
	Path string
}

func writeArchive(dest string, entries []archiveEntry) error {
	file, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, archiveFileMode)
	if err != nil {
		return err
	}
	gzipWriter := gzip.NewWriter(file)
	tarWriter := tar.NewWriter(gzipWriter)
	for _, entry := range entries {
		info, err := os.Stat(entry.Path)
		if err != nil {
			closeArchive(tarWriter, gzipWriter, file)
			return err
		}
		header, err := tar.FileInfoHeader(info, "")
		if err != nil {
			closeArchive(tarWriter, gzipWriter, file)
			return err
		}
		header.Name = entry.Name
		header.Mode = archiveFileMode
		header.Uid = 0
		header.Gid = 0
		header.Uname = ""
		header.Gname = ""
		header.ModTime = time.Unix(0, 0)
		if err := tarWriter.WriteHeader(header); err != nil {
			closeArchive(tarWriter, gzipWriter, file)
			return err
		}
		source, err := os.Open(entry.Path)
		if err != nil {
			closeArchive(tarWriter, gzipWriter, file)
			return err
		}
		_, copyErr := io.Copy(tarWriter, source)
		closeErr := source.Close()
		if copyErr != nil {
			closeArchive(tarWriter, gzipWriter, file)
			return copyErr
		}
		if closeErr != nil {
			closeArchive(tarWriter, gzipWriter, file)
			return closeErr
		}
	}
	return closeArchive(tarWriter, gzipWriter, file)
}

func closeArchive(tarWriter *tar.Writer, gzipWriter *gzip.Writer, file *os.File) error {
	tarErr := tarWriter.Close()
	gzipErr := gzipWriter.Close()
	fileErr := file.Close()
	if tarErr != nil {
		return tarErr
	}
	if gzipErr != nil {
		return gzipErr
	}
	return fileErr
}

func hashFile(name string) (string, error) {
	file, err := os.Open(name)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func readArchive(src, targetDir string) (Manifest, error) {
	file, err := os.Open(src)
	if err != nil {
		return Manifest{}, err
	}
	defer file.Close()
	gzipReader, err := gzip.NewReader(file)
	if err != nil {
		return Manifest{}, fmt.Errorf("备份归档不是有效的 gzip: %w", err)
	}
	defer gzipReader.Close()
	tarReader := tar.NewReader(gzipReader)

	seen := make(map[string]struct{})
	allowed := map[string]bool{manifestName: true, databaseName: true, modelKeyName: true}
	for {
		header, err := tarReader.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return Manifest{}, fmt.Errorf("读取备份归档失败: %w", err)
		}
		name := path.Clean(header.Name)
		if name == "." || path.IsAbs(name) || strings.HasPrefix(name, "../") || strings.Contains(name, "/../") {
			return Manifest{}, fmt.Errorf("备份归档包含非法路径: %s", header.Name)
		}
		if !allowed[name] {
			return Manifest{}, fmt.Errorf("备份归档包含未知文件: %s", header.Name)
		}
		if header.Typeflag != tar.TypeReg {
			return Manifest{}, fmt.Errorf("备份归档包含非普通文件: %s", header.Name)
		}
		if _, ok := seen[name]; ok {
			return Manifest{}, fmt.Errorf("备份归档包含重复文件: %s", header.Name)
		}
		seen[name] = struct{}{}
		target := filepath.Join(targetDir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return Manifest{}, err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, archiveFileMode)
		if err != nil {
			return Manifest{}, err
		}
		if _, err := io.Copy(out, tarReader); err != nil {
			out.Close()
			return Manifest{}, err
		}
		if err := out.Close(); err != nil {
			return Manifest{}, err
		}
	}

	if _, ok := seen[manifestName]; !ok {
		return Manifest{}, errors.New("备份归档缺少 manifest.json")
	}
	if _, ok := seen[databaseName]; !ok {
		return Manifest{}, errors.New("备份归档缺少 database.dump")
	}
	manifest, err := readManifest(filepath.Join(targetDir, manifestName))
	if err != nil {
		return Manifest{}, err
	}
	if err := validateManifest(targetDir, manifest, seen); err != nil {
		return Manifest{}, err
	}
	return manifest, nil
}

func readManifest(path string) (Manifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Manifest{}, err
	}
	var manifest Manifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return Manifest{}, fmt.Errorf("manifest.json 格式错误: %w", err)
	}
	if manifest.FormatVersion != formatVersion {
		return Manifest{}, fmt.Errorf("不支持的备份格式版本: %d", manifest.FormatVersion)
	}
	if manifest.CreatedAt == "" {
		return Manifest{}, errors.New("manifest.json 缺少 createdAt")
	}
	if _, err := time.Parse(time.RFC3339, manifest.CreatedAt); err != nil {
		return Manifest{}, fmt.Errorf("manifest.json createdAt 格式错误: %w", err)
	}
	if manifest.MigrationVersion < 0 {
		return Manifest{}, errors.New("manifest.json migrationVersion 非法")
	}
	if manifest.Files == nil {
		return Manifest{}, errors.New("manifest.json 缺少 files")
	}
	return manifest, nil
}

func validateManifest(targetDir string, manifest Manifest, seen map[string]struct{}) error {
	if _, ok := manifest.Files[databaseName]; !ok {
		return errors.New("manifest.json 未记录 database.dump")
	}
	for name := range seen {
		if name == manifestName {
			continue
		}
		if _, ok := manifest.Files[name]; !ok {
			return fmt.Errorf("manifest.json 未记录文件: %s", name)
		}
	}
	for name, record := range manifest.Files {
		if name != databaseName && name != modelKeyName {
			return fmt.Errorf("manifest.json 包含未知文件: %s", name)
		}
		if _, ok := seen[name]; !ok {
			return fmt.Errorf("manifest.json 记录的文件不存在: %s", name)
		}
		info, err := os.Stat(filepath.Join(targetDir, filepath.FromSlash(name)))
		if err != nil {
			return err
		}
		if info.Size() != record.Size {
			return fmt.Errorf("文件大小与 manifest 不一致: %s", name)
		}
		actual, err := hashFile(filepath.Join(targetDir, filepath.FromSlash(name)))
		if err != nil {
			return err
		}
		if actual != record.SHA256 {
			return fmt.Errorf("文件 sha256 与 manifest 不一致: %s", name)
		}
	}
	return nil
}
