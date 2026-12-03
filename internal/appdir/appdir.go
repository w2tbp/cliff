// Package appdir 决定 cliff 的目录布局，是所有数据路径的唯一决策点。
//
// 数据目录默认 ./data（可被 CLIFF_DATA_DIR 或 -data-dir 覆盖）：
//
//	<root>/cliff.db            SQLite（WAL）
//	<root>/private/texts/…     原文与工作文本
//	<root>/private/model.key   模型 Key 加密主密钥（0600）
//	<root>/logs/app.log        运行日志
package appdir

import (
	"os"
	"path/filepath"
)

type Dirs struct {
	Root     string
	Database string
	Private  string
	Texts    string
	Logs     string
}

func Resolve(dataDir string) (Dirs, error) {
	root, err := filepath.Abs(dataDir)
	if err != nil {
		return Dirs{}, err
	}
	dirs := Dirs{
		Root:     root,
		Database: filepath.Join(root, "cliff.db"),
		Private:  filepath.Join(root, "private"),
		Texts:    filepath.Join(root, "private", "texts"),
		Logs:     filepath.Join(root, "logs"),
	}
	for _, d := range []string{dirs.Root, dirs.Private, dirs.Texts, dirs.Logs} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return Dirs{}, err
		}
	}
	return dirs, nil
}

// TextDir 是某本书的原文目录（original.bin / working.txt）。
func (d Dirs) TextDir(bookID string) string {
	return filepath.Join(d.Texts, bookID)
}
