package migrate

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/klauspost/compress/zstd"
	"github.com/stretchr/testify/require"

	"github.com/iyear/tdl/pkg/kv"
)

func writeBackup(t *testing.T, meta kv.Meta) string {
	t.Helper()

	data, err := json.Marshal(meta)
	require.NoError(t, err)

	var buf bytes.Buffer
	enc, err := zstd.NewWriter(&buf)
	require.NoError(t, err)
	_, err = enc.Write(data)
	require.NoError(t, err)
	require.NoError(t, enc.Close())

	path := filepath.Join(t.TempDir(), "x.backup.tdl")
	require.NoError(t, os.WriteFile(path, buf.Bytes(), 0o600))
	return path
}

func storageWith(t *testing.T, meta kv.Meta) (context.Context, kv.Storage) {
	t.Helper()

	s, err := kv.New(kv.DriverBolt, map[string]any{"path": t.TempDir()})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, s.Close()) })
	require.NoError(t, s.MigrateFrom(meta))
	return kv.With(context.Background(), s), s
}

func TestRecoverAsksBeforeOverwriting(t *testing.T) {
	ctx, s := storageWith(t, kv.Meta{"default": {"session": []byte("mine")}})
	file := writeBackup(t, kv.Meta{
		"default": {"session": []byte("theirs")},
		"other":   {"session": []byte("x")},
	})

	var asked []string
	var askedOverwrite []string
	decline := func(namespaces, overwrite []string) (bool, error) {
		asked, askedOverwrite = namespaces, overwrite
		return false, nil
	}

	require.NoError(t, Recover(ctx, file, decline))

	require.ElementsMatch(t, []string{"default", "other"}, asked)
	require.Equal(t, []string{"default"}, askedOverwrite)
	got, err := s.MigrateTo()
	require.NoError(t, err)
	require.Equal(t, kv.Meta{"default": {"session": []byte("mine")}}, got)
}

func TestRecoverWritesAfterConfirmation(t *testing.T) {
	ctx, s := storageWith(t, kv.Meta{})
	file := writeBackup(t, kv.Meta{"default": {"session": []byte("theirs")}})

	accept := func([]string, []string) (bool, error) { return true, nil }
	require.NoError(t, Recover(ctx, file, accept))

	got, err := s.MigrateTo()
	require.NoError(t, err)
	require.Equal(t, kv.Meta{"default": {"session": []byte("theirs")}}, got)
}

func TestReadBackupRejectsOversizedData(t *testing.T) {
	file := writeBackup(t, kv.Meta{"default": {"session": []byte(strings.Repeat("a", 4096))}})
	f, err := os.Open(file)
	require.NoError(t, err)
	t.Cleanup(func() { _ = f.Close() })

	_, err = readBackup(f, 1024)
	require.ErrorContains(t, err, "too large")
}

func TestReadBackupLimitsTotalSizeAcrossFrames(t *testing.T) {
	// Each frame is small enough for the decoder limit; only the total is too large.
	var buf bytes.Buffer
	for range 2 {
		enc, err := zstd.NewWriter(&buf)
		require.NoError(t, err)
		_, err = enc.Write([]byte(strings.Repeat("a", 800)))
		require.NoError(t, err)
		require.NoError(t, enc.Close())
	}

	_, err := readBackup(&buf, 1024)
	require.ErrorContains(t, err, "too large")
}
