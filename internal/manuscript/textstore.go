package manuscript

import (
	"os"
	"path/filepath"
)

type textStore struct {
	root string
}

func (t textStore) writeOriginal(bookID string, data []byte) error {
	return t.write(bookID, "original.bin", data)
}

func (t textStore) writeWorking(bookID string, text string) error {
	return t.write(bookID, "working.txt", []byte(text))
}

func (t textStore) readWorking(bookID string) ([]byte, error) {
	return os.ReadFile(filepath.Join(t.root, bookID, "working.txt"))
}

func (t textStore) write(bookID, name string, data []byte) error {
	directory := filepath.Join(t.root, bookID)
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return err
	}
	target := filepath.Join(directory, name)
	temporary, err := os.CreateTemp(directory, "write-*.tmp")
	if err != nil {
		return err
	}
	temporaryName := temporary.Name()
	if _, err := temporary.Write(data); err != nil {
		temporary.Close()
		os.Remove(temporaryName)
		return err
	}
	if err := temporary.Close(); err != nil {
		os.Remove(temporaryName)
		return err
	}
	if err := os.Rename(temporaryName, target); err != nil {
		os.Remove(temporaryName)
		return err
	}
	return nil
}
