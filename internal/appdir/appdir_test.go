package appdir

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveCreatesLayout(t *testing.T) {
	root := filepath.Join(t.TempDir(), "data")
	dirs, err := Resolve(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{dirs.Root, dirs.Private, dirs.Logs} {
		if st, err := os.Stat(d); err != nil || !st.IsDir() {
			t.Fatalf("目录未创建: %s", d)
		}
	}
}
