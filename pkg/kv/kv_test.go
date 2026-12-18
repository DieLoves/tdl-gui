package kv

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func forEachStorage(t *testing.T, fn func(e Storage, t *testing.T)) {
	storages := map[Driver]map[string]any{
		DriverBolt:   {"path": t.TempDir()},
		DriverLegacy: {"path": filepath.Join(t.TempDir(), "test.db")},
		DriverFile:   {"path": filepath.Join(t.TempDir(), "test.json")},
	}

	for driver, opts := range storages {
		storage, err := New(driver, opts)
		require.NoError(t, err)

		t.Run(driver.String(), func(t *testing.T) {
			fn(storage, t)
		})
		assert.NoError(t, storage.Close())
	}
}

func TestNew(t *testing.T) {
	tests := map[Driver][]struct {
		name    string
		opts    map[string]any
		wantErr bool
	}{
		DriverBolt: {
			{name: "valid", opts: map[string]any{"path": t.TempDir()}, wantErr: false},
			{name: "invalid", opts: map[string]any{"path": ""}, wantErr: true},
		},
		DriverLegacy: {
			{name: "valid", opts: map[string]any{"path": filepath.Join(t.TempDir(), "test.db")}, wantErr: false},
			{name: "invalid", opts: map[string]any{"path": ""}, wantErr: true},
		},
		DriverFile: {
			{name: "valid", opts: map[string]any{"path": filepath.Join(t.TempDir(), "test.json")}, wantErr: false},
		},
		Driver("unknown"): {
			{name: "unknown", opts: map[string]any{"path": ""}, wantErr: true},
		},
	}

	for driver, tests := range tests {
		for _, tt := range tests {
			t.Run(fmt.Sprintf("%v/%s", driver, tt.name), func(t *testing.T) {
				kv, err := New(driver, tt.opts)
				if tt.wantErr {
					assert.Error(t, err)
					assert.Nil(t, kv)
				} else {
					assert.NoError(t, err)
					assert.NotNil(t, kv)
					assert.NoError(t, kv.Close())
				}
			})
		}
	}
}

func TestStorage_Open(t *testing.T) {
	forEachStorage(t, func(e Storage, t *testing.T) {
		for _, ns := range []string{"foo", "bar", "foo"} {
			kv, err := e.Open(ns)
			require.NoError(t, err)
			require.NotNil(t, kv)
		}
	})
}

func TestStorage_Namespaces(t *testing.T) {
	namespaces := []string{"foo", "bar", "baz"}

	forEachStorage(t, func(e Storage, t *testing.T) {
		for _, ns := range namespaces {
			kv, err := e.Open(ns)
			require.NoError(t, err)
			require.NotNil(t, kv)
		}

		ns, err := e.Namespaces()
		require.NoError(t, err)
		require.ElementsMatch(t, namespaces, ns)
	})
}

func TestStorage_MigrateTo(t *testing.T) {
	meta := Meta{
		"foo": {
			"1": []byte("2"),
			"3": []byte("4"),
			"5": []byte("6"),
		},
		"bar": {
			"7":  []byte("8"),
			"9":  []byte("10"),
			"11": []byte("12"),
		},
	}

	forEachStorage(t, func(e Storage, t *testing.T) {
		for ns, pairs := range meta {
			kv, err := e.Open(ns)
			require.NoError(t, err)
			require.NotNil(t, kv)

			for key, value := range pairs {
				require.NoError(t, kv.Set(context.TODO(), key, value))
			}
		}

		m, err := e.MigrateTo()
		assert.NoError(t, err)
		assert.Equal(t, meta, m)
	})
}

func TestStorage_MigrateFrom(t *testing.T) {
	meta := Meta{
		"foo": {
			"1": []byte("2"),
			"3": []byte("4"),
			"5": []byte("6"),
		},
		"bar": {
			"7":  []byte("8"),
			"9":  []byte("10"),
			"11": []byte("12"),
		},
	}

	forEachStorage(t, func(e Storage, t *testing.T) {
		require.NoError(t, e.MigrateFrom(meta))

		for ns, pairs := range meta {
			kv, err := e.Open(ns)
			require.NoError(t, err)
			require.NotNil(t, kv)

			for key, value := range pairs {
				v, err := kv.Get(context.TODO(), key)
				require.NoError(t, err)
				require.Equal(t, value, v)
			}
		}
	})
}

func TestBoltRejectsUnsafeNamespace(t *testing.T) {
	for _, ns := range []string{"../escape", "a/b", `a\b`, "..", ".", "a\x00b"} {
		t.Run(ns, func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, "data")
			e, err := New(DriverBolt, map[string]any{"path": dir})
			require.NoError(t, err)
			t.Cleanup(func() { assert.NoError(t, e.Close()) })

			_, err = e.Open(ns)
			require.Error(t, err)

			err = e.MigrateFrom(Meta{"good": {"k": []byte("v")}, ns: {"k": []byte("v")}})
			require.Error(t, err)

			require.NoFileExists(t, filepath.Join(root, "escape"))
			namespaces, err := e.Namespaces()
			require.NoError(t, err)
			require.Empty(t, namespaces, "nothing may be written when the backup has an unsafe namespace")
		})
	}
}

func requirePrivate(t *testing.T, path string) {
	t.Helper()
	info, err := os.Stat(path)
	require.NoError(t, err)
	require.Zero(t, info.Mode().Perm()&0o077, "%s is accessible by other users: %v", path, info.Mode().Perm())
}

func TestStorageFilesArePrivate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix permissions")
	}

	t.Run("bolt", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "data")
		e, err := New(DriverBolt, map[string]any{"path": dir})
		require.NoError(t, err)
		t.Cleanup(func() { assert.NoError(t, e.Close()) })
		_, err = e.Open("default")
		require.NoError(t, err)

		requirePrivate(t, filepath.Join(dir, "default"))

		fresh := filepath.Join(t.TempDir(), "fresh")
		e2, err := New(DriverBolt, map[string]any{"path": fresh})
		require.NoError(t, err)
		t.Cleanup(func() { assert.NoError(t, e2.Close()) })
		requirePrivate(t, fresh)
	})

	t.Run("bolt existing file", func(t *testing.T) {
		dir := t.TempDir()
		e, err := New(DriverBolt, map[string]any{"path": dir})
		require.NoError(t, err)
		_, err = e.Open("default")
		require.NoError(t, err)
		require.NoError(t, e.Close())
		require.NoError(t, os.Chmod(filepath.Join(dir, "default"), 0o644))

		e, err = New(DriverBolt, map[string]any{"path": dir})
		require.NoError(t, err)
		t.Cleanup(func() { assert.NoError(t, e.Close()) })
		_, err = e.Open("default")
		require.NoError(t, err)
		requirePrivate(t, filepath.Join(dir, "default"))
	})

	t.Run("bolt other namespaces", func(t *testing.T) {
		dir := t.TempDir()
		e, err := New(DriverBolt, map[string]any{"path": dir})
		require.NoError(t, err)
		for _, ns := range []string{"default", "other"} {
			_, err = e.Open(ns)
			require.NoError(t, err)
			require.NoError(t, os.Chmod(filepath.Join(dir, ns), 0o644))
		}
		require.NoError(t, e.Close())

		e, err = New(DriverBolt, map[string]any{"path": dir})
		require.NoError(t, err)
		t.Cleanup(func() { assert.NoError(t, e.Close()) })
		_, err = e.Open("default")
		require.NoError(t, err)
		requirePrivate(t, filepath.Join(dir, "other"))
	})

	t.Run("legacy", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "data.kv")
		require.NoError(t, os.WriteFile(path, nil, 0o644))
		e, err := New(DriverLegacy, map[string]any{"path": path})
		require.NoError(t, err)
		t.Cleanup(func() { assert.NoError(t, e.Close()) })
		requirePrivate(t, path)
	})

	t.Run("file", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "sub", "data.json")
		e, err := New(DriverFile, map[string]any{"path": path})
		require.NoError(t, err)
		t.Cleanup(func() { assert.NoError(t, e.Close()) })
		requirePrivate(t, path)
		requirePrivate(t, filepath.Dir(path))

		require.NoError(t, os.Chmod(path, 0o644))
		e2, err := New(DriverFile, map[string]any{"path": path})
		require.NoError(t, err)
		t.Cleanup(func() { assert.NoError(t, e2.Close()) })
		requirePrivate(t, path)
	})
}

func TestStorage_MigrateFromKeepsOtherNamespaces(t *testing.T) {
	forEachStorage(t, func(e Storage, t *testing.T) {
		work, err := e.Open("work")
		require.NoError(t, err)
		require.NoError(t, work.Set(context.TODO(), "session", []byte("work")))

		require.NoError(t, e.MigrateFrom(Meta{"personal": {"session": []byte("personal")}}))

		got, err := e.MigrateTo()
		require.NoError(t, err)
		require.Equal(t, Meta{
			"work":     {"session": []byte("work")},
			"personal": {"session": []byte("personal")},
		}, got)
	})
}
