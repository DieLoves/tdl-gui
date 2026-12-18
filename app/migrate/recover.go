package migrate

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"slices"

	"github.com/AlecAivazis/survey/v2"
	"github.com/fatih/color"
	"github.com/go-faster/errors"
	"github.com/klauspost/compress/zstd"
	"go.uber.org/multierr"

	"github.com/iyear/tdl/pkg/kv"
)

// maxBackupSize bounds the decompressed backup: real backups hold sessions and
// peer caches, far below this, so a larger stream is a decompression bomb.
// Backup refuses to write more, so every backup can be recovered.
var maxBackupSize int64 = 64 << 20

// RecoverConfirm is asked before the backup is written; overwrite lists the
// namespaces that already exist in the current storage.
type RecoverConfirm func(namespaces, overwrite []string) (bool, error)

func AskRecover(namespaces, overwrite []string) (bool, error) {
	color.Yellow("Namespaces in the backup: %v", namespaces)
	if len(overwrite) > 0 {
		color.Red("These namespaces will be overwritten: %v", overwrite)
	}

	var confirm bool
	if err := survey.AskOne(&survey.Confirm{
		Message: "Recover the backup into the current storage?",
		Default: false,
	}, &confirm); err != nil {
		return false, errors.Wrap(err, "confirm")
	}
	return confirm, nil
}

func Recover(ctx context.Context, file string, confirm RecoverConfirm) (rerr error) {
	f, err := os.Open(file)
	if err != nil {
		return errors.Wrap(err, "open file")
	}
	defer multierr.AppendInvoke(&rerr, multierr.Close(f))

	meta, err := readBackup(f, maxBackupSize)
	if err != nil {
		return err
	}

	storage := kv.From(ctx)
	existing, err := storage.Namespaces()
	if err != nil {
		return errors.Wrap(err, "list namespaces")
	}

	namespaces := make([]string, 0, len(meta))
	overwrite := make([]string, 0)
	for ns := range meta {
		namespaces = append(namespaces, ns)
		if slices.Contains(existing, ns) {
			overwrite = append(overwrite, ns)
		}
	}
	slices.Sort(namespaces)
	slices.Sort(overwrite)

	ok, err := confirm(namespaces, overwrite)
	if err != nil {
		return err
	}
	if !ok {
		return nil
	}

	if err = storage.MigrateFrom(meta); err != nil {
		return errors.Wrap(err, "migrate from")
	}

	color.Green("Recover successfully, file: %s", file)
	return nil
}

func errBackupTooLarge(maxSize int64) error {
	return errors.Errorf("backup is too large (over %d bytes when decompressed)", maxSize)
}

func readBackup(r io.Reader, maxSize int64) (kv.Meta, error) {
	dec, err := zstd.NewReader(r, zstd.WithDecoderMaxMemory(uint64(maxSize)))
	if err != nil {
		return nil, errors.Wrap(err, "create zstd decoder")
	}
	defer dec.Close()

	tooLarge := errBackupTooLarge(maxSize)

	data, err := io.ReadAll(io.LimitReader(dec, maxSize+1))
	if errors.Is(err, zstd.ErrDecoderSizeExceeded) {
		return nil, tooLarge
	}
	if err != nil {
		return nil, errors.Wrap(err, "decompress backup")
	}
	if int64(len(data)) > maxSize {
		return nil, tooLarge
	}

	var meta kv.Meta
	if err = json.Unmarshal(data, &meta); err != nil {
		return nil, errors.Wrap(err, "unmarshal metadata")
	}
	return meta, nil
}
