package consts

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestMkdirPrivate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix permissions")
	}

	existing := filepath.Join(t.TempDir(), ".tdl")
	if err := os.Mkdir(existing, 0o755); err != nil {
		t.Fatal(err)
	}
	fresh := filepath.Join(existing, "extensions", "data")

	if err := mkdirPrivate(existing, fresh); err != nil {
		t.Fatal(err)
	}

	for _, dir := range []string{existing, fresh} {
		info, err := os.Stat(dir)
		if err != nil {
			t.Fatal(err)
		}
		if perm := info.Mode().Perm(); perm&0o077 != 0 {
			t.Errorf("%s is accessible by other users: %v", dir, perm)
		}
	}
}
