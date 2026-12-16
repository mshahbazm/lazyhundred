package commands

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/console"
	"go.laravel.com/db"
	"go.laravel.com/storage"

	"app/models"
	"app/resumes"
)

// MigrateCVs runs once with CV writes and deletions paused. No application
// request uses this directory. Only copy PDFs referenced by their owner.
type MigrateCVs struct{ check, copyMissing, retire bool }

func (*MigrateCVs) Name() string { return "resumes:s3" }
func (*MigrateCVs) Description() string {
	return "Check object storage or verify local CVs against S3"
}
func (m *MigrateCVs) Flags(f *flag.FlagSet) {
	f.BoolVar(&m.check, "check", false, "Check S3 write, read and deletion with a temporary object only")
	f.BoolVar(&m.copyMissing, "copy", false, "Copy missing objects before verification, with all writers stopped")
	f.BoolVar(&m.retire, "remove-verified", false, "Remove verified local duplicates after switching to S3")
}

func (m *MigrateCVs) Run(ctx context.Context, c *console.Console) error {
	if !resumes.HasStorage(ctx) {
		return errors.New("configure the required S3 settings first")
	}
	if (m.check && (m.copyMissing || m.retire)) || (m.copyMissing && m.retire) {
		return errors.New("run storage checks, copying and removal separately")
	}
	if m.check {
		if err := checkStorage(ctx); err != nil {
			return err
		}
		c.Successf("S3 write, read and deletion verified.")
		return nil
	}
	root, err := os.OpenRoot(filepath.Join(config.From(ctx).App.BasePath, "storage/app/files"))
	if err != nil {
		return errors.New("legacy CV directory unavailable, check the volume mount")
	}
	defer root.Close()
	rows, err := db.Select[models.Resume](ctx, "select id, user_id, file_key, size_bytes from app.resumes where file_key is not null")
	if err != nil {
		return err
	}
	for i, row := range rows {
		if err := m.verify(ctx, root, row); err != nil {
			return fmt.Errorf("CV %d of %d: %w", i+1, len(rows), err)
		}
	}
	if m.retire {
		// Verify the entire set before removing any duplicate. Never remove
		// directories, unreferenced files or an object in the bucket.
		for _, row := range rows {
			if err := root.Remove(resumes.FileKey(row.UserID, row.ID)); err != nil {
				return errors.New("could not remove a verified local duplicate")
			}
		}
		c.Successf("Removed %d verified local duplicates.", len(rows))
		return nil
	}
	c.Successf("Verified %d referenced CVs against S3. No local files removed.", len(rows))
	return nil
}

// Check permissions before stopping the old web and queue containers.
func checkStorage(ctx context.Context) (err error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	key := "ops-checks/" + rand.Text()
	body := []byte("LazyHundred storage check")
	if err := storage.Put(ctx, key, body); err != nil {
		return errors.New("S3 write failed, check bucket permissions")
	}
	defer func() {
		cleanup, stop := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
		defer stop()
		if storage.Delete(cleanup, key) != nil {
			err = fmt.Errorf("S3 deletion failed for temporary object %s", key)
			return
		}
		if exists, checkErr := storage.Exists(cleanup, key); checkErr != nil || exists {
			err = fmt.Errorf("could not verify removal of temporary object %s", key)
		}
	}()
	got, err := storage.GetWithLimit(ctx, key, int64(len(body)))
	if err != nil || !bytes.Equal(got, body) {
		return errors.New("S3 read verification failed")
	}
	return nil
}

func (m *MigrateCVs) verify(ctx context.Context, root *os.Root, row models.Resume) error {
	key := resumes.FileKey(row.UserID, row.ID)
	if row.FileKey == nil || *row.FileKey != key || row.SizeBytes == nil {
		return errors.New("unexpected CV key or missing file size")
	}
	f, err := root.Open(key)
	if err != nil {
		return errors.New("cannot open the referenced local PDF")
	}
	defer f.Close()
	pdf, err := io.ReadAll(io.LimitReader(f, resumes.MaxBytes+1))
	if err != nil || len(pdf) > resumes.MaxBytes || len(pdf) != int(*row.SizeBytes) || !bytes.HasPrefix(pdf, []byte("%PDF-")) {
		return errors.New("invalid local PDF or size mismatch")
	}
	exists, err := storage.Exists(ctx, key)
	if err != nil {
		return errors.New("cannot check S3 object, verify bucket permissions and credentials")
	}
	if !exists {
		if !m.copyMissing {
			return errors.New("missing S3 object, pause writers and run with --copy")
		}
		if err := storage.Put(ctx, key, pdf); err != nil {
			return errors.New("S3 upload failed")
		}
	}
	remote, err := storage.GetWithLimit(ctx, key, resumes.MaxBytes)
	if err != nil {
		return errors.New("cannot read S3 object for verification")
	}
	if len(remote) != len(pdf) || sha256.Sum256(remote) != sha256.Sum256(pdf) {
		return errors.New("S3 content differs from local PDF, refusing to overwrite")
	}
	return nil
}
