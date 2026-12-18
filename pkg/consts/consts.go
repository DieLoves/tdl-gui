package consts

import (
	"os"
	"path/filepath"
)

func init() {
	dir, err := os.UserHomeDir()
	if err != nil {
		panic(err)
	}

	HomeDir = dir
	DataDir = filepath.Join(dir, ".tdl")
	LogPath = filepath.Join(DataDir, "log")
	ExtensionsPath = filepath.Join(DataDir, "extensions")
	ExtensionsDataPath = filepath.Join(ExtensionsPath, "data")

	if err = mkdirPrivate(DataDir, ExtensionsPath, ExtensionsDataPath); err != nil {
		panic(err)
	}
}

// mkdirPrivate creates dirs readable only by the user: they hold the Telegram
// session. Existing dirs are tightened too; that is best effort, so a dir owned
// by another user (e.g. root) does not stop tdl.
func mkdirPrivate(dirs ...string) error {
	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
		_ = os.Chmod(dir, 0o700)
	}
	return nil
}
