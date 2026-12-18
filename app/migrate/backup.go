package migrate

import (
	"context"
	"encoding/json"
	"os"

	"github.com/fatih/color"
	"github.com/go-faster/errors"
	"github.com/klauspost/compress/zstd"
	"go.uber.org/multierr"

	"github.com/iyear/tdl/pkg/kv"
)

func Backup(ctx context.Context, dst string) (rerr error) {
	meta, err := kv.From(ctx).MigrateTo()
	if err != nil {
		return errors.Wrap(err, "read metadata")
	}

	metaB, err := json.Marshal(meta)
	if err != nil {
		return errors.Wrap(err, "marshal metadata")
	}
	if int64(len(metaB)) > maxBackupSize {
		return errBackupTooLarge(maxBackupSize)
	}

	// the backup holds sessions: private, and never written over an existing file
	f, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return errors.Wrap(err, "create file")
	}
	defer multierr.AppendInvoke(&rerr, multierr.Close(f))

	enc, err := zstd.NewWriter(f, zstd.WithEncoderLevel(zstd.SpeedBestCompression))
	if err != nil {
		return errors.Wrap(err, "create zstd encoder")
	}
	defer multierr.AppendInvoke(&rerr, multierr.Close(enc))

	if _, err = enc.Write(metaB); err != nil {
		return errors.Wrap(err, "write metadata")
	}

	color.Green("Backup successfully, file: %s", dst)
	return nil
}
