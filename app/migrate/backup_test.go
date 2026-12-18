package migrate

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/iyear/tdl/pkg/kv"
)

func TestBackupIsPrivateAndNew(t *testing.T) {
	ctx, _ := storageWith(t, kv.Meta{"default": {"session": []byte("mine")}})
	dst := filepath.Join(t.TempDir(), "x.backup.tdl")

	require.NoError(t, Backup(ctx, dst))
	if runtime.GOOS != "windows" {
		info, err := os.Stat(dst)
		require.NoError(t, err)
		require.Zero(t, info.Mode().Perm()&0o077, "backup is accessible by other users: %v", info.Mode().Perm())
	}

	existing := filepath.Join(t.TempDir(), "existing")
	require.NoError(t, os.WriteFile(existing, []byte("keep"), 0o600))
	require.Error(t, Backup(ctx, existing))
	data, err := os.ReadFile(existing)
	require.NoError(t, err)
	require.Equal(t, "keep", string(data))
}

func TestBackupRefusesDataRecoverWouldReject(t *testing.T) {
	previous := maxBackupSize
	maxBackupSize = 16
	t.Cleanup(func() { maxBackupSize = previous })

	ctx, _ := storageWith(t, kv.Meta{"default": {"session": []byte("a long enough session")}})
	dst := filepath.Join(t.TempDir(), "x.backup.tdl")

	require.ErrorContains(t, Backup(ctx, dst), "too large")
	require.NoFileExists(t, dst)
}
