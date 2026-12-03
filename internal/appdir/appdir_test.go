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
	for _, d := range []string{dirs.Root, dirs.Private, dirs.Texts, dirs.Logs} {
		if st, err := os.Stat(d); err != nil || !st.IsDir() {
			t.Fatalf("目录未创建: %s", d)
		}
	}
	if filepath.Ext(dirs.Database) != ".db" {
		t.Fatalf("Database = %s", dirs.Database)
	}
	if want := filepath.Join(dirs.Texts, "b1"); dirs.TextDir("b1") != want {
		t.Fatalf("TextDir = %s, want %s", dirs.TextDir("b1"), want)
	}
}
