// Package applog 把日志写到 <data-dir>/logs/app.log，同时输出到 stderr。
// app.log 超过 5 MiB 轮转为 app.old.log，最多保留两份；文件不可写时只退化到
// stderr，不影响服务本身。
package applog

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"sync"
)

const maxSize = 5 << 20

type rotatingWriter struct {
	mu   sync.Mutex
	path string
	f    *os.File
	size int64
}

func Open(logsDir string) (*log.Logger, func()) {
	w := &rotatingWriter{path: filepath.Join(logsDir, "app.log")}
	if err := w.open(); err != nil {
		return log.New(os.Stderr, "", log.LstdFlags), func() {}
	}
	return log.New(io.MultiWriter(os.Stderr, w), "", log.LstdFlags), func() { w.Close() }
}

func (w *rotatingWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.f == nil {
		if err := w.open(); err != nil {
			return len(p), nil
		}
	}
	if w.size+int64(len(p)) > maxSize {
		w.rotate()
	}
	n, err := w.f.Write(p)
	w.size += int64(n)
	return n, err
}

func (w *rotatingWriter) open() error {
	f, err := os.OpenFile(w.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	if st, err := f.Stat(); err == nil {
		w.size = st.Size()
	}
	w.f = f
	return nil
}

func (w *rotatingWriter) rotate() {
	w.f.Close()
	w.f = nil
	os.Rename(w.path, w.path+".old")
	w.size = 0
	if err := w.open(); err != nil {
		w.f = nil
	}
}

func (w *rotatingWriter) Close() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.f != nil {
		w.f.Close()
		w.f = nil
	}
}
