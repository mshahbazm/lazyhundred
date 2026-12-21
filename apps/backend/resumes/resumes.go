// Package resumes is the person's CVs. The PDF goes to the files disk at
// resumes/<userId>/<id>.pdf; the row holds its text, the text with contact
// details removed, and a generated CV's content and template. One CV per
// person may be the default.
//
// A generated CV is built here (build.go: the master CV from the profile;
// tailor.go: a version for one job, by our AI) and drawn by the client that
// opens it, with the shared templates (packages/cv), which uploads the PDF.
//
// Unless saved as a file only, an uploaded CV is read into the profile once. We take the
// PDF's text on upload (any text a client sends with an uploaded CV is
// ignored) and a queued job (Reading) reads it with our AI. Without AI the CV
// waits as "pending" and the scheduler's pass (ReadWaiting) queues it once
// this server has a key. Every client shows the status from here.
package resumes

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"time"
	"uuid"

	"github.com/ledongthuc/pdf"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/queue"
	"go.laravel.com/storage"

	"app/api"
	"app/models"
	"app/services"
)

const (
	// MaxBytes is the largest CV file we accept.
	MaxBytes = 10 * 1024 * 1024
	// downloadFor is how long a download link works.
	downloadFor = 5 * time.Minute
	// minReadableChars: less text than this is a scanned PDF, which we can't read.
	minReadableChars = 200
)

// Statuses: of an uploaded CV being read, or of a tailored CV being written
// (StatusWriting, then nil, or StatusFailed); nil for file-only uploads and other generated ones.
// Only this server sets them.
const (
	// StatusPending: stored, waiting for our AI (this server has none yet).
	StatusPending = "pending"
	// StatusLearning: queued or being read.
	StatusLearning = "learning"
	// StatusDone: read; what it added is in the profile.
	StatusDone = "done"
	// StatusFailed: we couldn't read it (a scan, or the reading failed), or
	// couldn't write a tailored one.
	StatusFailed = "failed"
)

// Statuses lists them, for validation.
var Statuses = []string{StatusPending, StatusLearning, StatusDone, StatusFailed, StatusWriting}

// Resume is a CV in a list, without its text (contracts/resumes.ts).
type Resume struct {
	ID         uuid.UUID  `json:"id"`
	Label      string     `json:"label"`
	Source     string     `json:"source"`
	FileName   *string    `json:"fileName"`
	SizeBytes  *int32     `json:"sizeBytes"`
	HasFile    bool       `json:"hasFile"`
	JobID      *uuid.UUID `json:"jobId"`
	TemplateID *string    `json:"templateId"`
	// RebuiltFrom is the uploaded CV this one was built from, to edit it in a design.
	RebuiltFrom *uuid.UUID `json:"rebuiltFrom"`
	Tags        []string   `json:"tags"`
	IsDefault   bool       `json:"isDefault"`
	Status      *string    `json:"status"`
	// Added is what reading the CV put into the profile (Added), once read; AddedSeen is whether the person has looked.
	Added     any       `json:"added"`
	AddedSeen bool      `json:"addedSeen"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Detail is one CV with its text and a generated CV's content.
type Detail struct {
	Resume
	Text *string `json:"text"`
	// TextRedacted is the text without contact details: what AI and companies may see.
	TextRedacted *string `json:"textRedacted"`
	// Content is a generated CV's content (null for others), to re-edit it.
	Content any `json:"content"`
}

// FileURL is a short-lived download link.
type FileURL struct {
	URL       string    `json:"url"`
	ExpiresAt time.Time `json:"expiresAt"`
}

func summary(r models.Resume) Resume {
	tags := []string(r.Tags)
	if tags == nil {
		tags = []string{}
	}
	var added any
	if r.Added != nil {
		added = r.Added.V
	}
	return Resume{
		Added: added, AddedSeen: r.AddedSeen,
		ID: r.ID, Label: r.Label, Source: r.Source, FileName: r.FileName, SizeBytes: r.SizeBytes,
		HasFile: r.FileKey != nil, JobID: r.JobID, TemplateID: r.TemplateID, RebuiltFrom: r.RebuiltFrom, Tags: tags,
		IsDefault: r.IsDefault, Status: r.Status, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

func detail(r models.Resume) Detail {
	d := Detail{Resume: summary(r), Text: r.Text, TextRedacted: r.TextRedacted}
	if r.Content != nil {
		d.Content = r.Content.V
	}
	return d
}

// summaryColumns are every column but the text bodies, for lists.
const summaryColumns = `id, user_id, label, source, file_key, file_name, size_bytes, job_id, template_id, rebuilt_from, tags,
	is_default, status, added, added_seen, created_at, updated_at`

// List is the person's CVs, the default first, then newest. A person has a
// handful, so this is one page.
//
// unfinished includes the CVs with no PDF yet (a generated one being
// written, written but not drawn yet, or whose writing failed). Only clients
// that know them ask: extensions installed before them download every CV's
// file, and one without a file would stop their whole list loading.
func List(ctx context.Context, userID uuid.UUID, unfinished bool) ([]Resume, error) {
	rows, err := db.Select[models.Resume](ctx, "select "+summaryColumns+` from app.resumes where user_id = ?
		and (? or file_key is not null)
		order by is_default desc, created_at desc, id desc`, userID, unfinished)
	if err != nil {
		return nil, err
	}
	out := make([]Resume, 0, len(rows))
	for _, r := range rows {
		out = append(out, summary(r))
	}
	return out, nil
}

// Latest is the newest CV uploaded for reading, or nil: the profile wizard
// watches it being read into the profile.
func Latest(ctx context.Context, userID uuid.UUID) (*Resume, error) {
	rows, err := db.Select[models.Resume](ctx, "select "+summaryColumns+` from app.resumes
		where user_id = ? and source = 'uploaded' and status is not null order by created_at desc, id desc limit 1`, userID)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	latest := summary(rows[0])
	return &latest, nil
}

// Get is one of the person's CVs.
func Get(ctx context.Context, userID, id uuid.UUID) (Detail, error) {
	row, err := find(ctx, userID, id, false)
	if err != nil {
		return Detail{}, err
	}
	return detail(row), nil
}

// New is a CV to store.
type New struct {
	Label  string
	Source string // uploaded | generated
	Tags   []string
	// Text is a generated CV's text, as the client that made it wrote it.
	// Ignored for an uploaded CV: we take its text from the file.
	Text       string
	Content    map[string]any
	JobID      *uuid.UUID
	TemplateID *string
	IsDefault  bool
	// DefaultIfNone keeps the person's existing choice, if any.
	DefaultIfNone bool
	// StoreOnly saves an uploaded PDF without extracting or importing its text.
	StoreOnly bool
	FileName  string
	PDF       []byte
}

// Upload stores a new CV: the row and the file land together (the file is
// written inside the transaction, so a failed write rolls the row back, and
// a failed commit removes the file again).
func Upload(ctx context.Context, userID uuid.UUID, in New) (Detail, error) {
	if err := checkPDF(in.PDF); err != nil {
		return Detail{}, err
	}
	if in.JobID != nil {
		found, err := db.SelectOne[bool](ctx, "select exists (select 1 from app.jobs where id = ?)", *in.JobID)
		if err != nil {
			return Detail{}, err
		}
		if !found {
			return Detail{}, api.Invalid("jobId", "No such job")
		}
	}

	id := uuid.NewV7()
	key := FileKey(userID, id)
	text := strings.TrimSpace(in.Text)
	var status *string
	weRead := false
	if in.Source == "uploaded" {
		text = ""
		if !in.StoreOnly {
			text, status = readableText(in.PDF), ptr(StatusPending)
			switch {
			case text == "":
				status = ptr(StatusFailed)
			case services.From(ctx).AI != nil:
				status, weRead = ptr(StatusLearning), true
			}
		}
	}
	tags := in.Tags
	if tags == nil {
		tags = []string{}
	}

	written := false
	row, err := db.TransactionValue(ctx, func(ctx context.Context) (models.Resume, error) {
		if in.IsDefault {
			if _, err := db.Exec(ctx, "update app.resumes set is_default = false, updated_at = now() where user_id = ? and is_default", userID); err != nil {
				return models.Resume{}, err
			}
		}
		content, err := jsonOrNil(in.Content)
		if err != nil {
			return models.Resume{}, err
		}
		rows, err := db.Select[models.Resume](ctx, `
			insert into app.resumes (id, user_id, label, source, file_key, file_name, size_bytes, text, text_redacted,
				content, job_id, template_id, tags, is_default, status)
			values (?, ?, ?, ?, ?, nullif(?, ''), ?, nullif(?, ''), nullif(?, ''), ?::jsonb, ?, ?, ?, ?, ?)
			returning *`,
			id, userID, in.Label, in.Source, key, in.FileName, len(in.PDF), text, RedactContacts(text),
			content, in.JobID, in.TemplateID, pgStrings(tags), in.IsDefault, status)
		if err != nil {
			return models.Resume{}, err
		}
		if err := put(ctx, key, in.PDF); err != nil {
			return models.Resume{}, err
		}
		written = true
		if weRead {
			// Pushed once the transaction commits.
			if _, err := queue.Dispatch(ctx, Reading{ResumeID: id, UserID: userID}); err != nil {
				return models.Resume{}, err
			}
		}
		if in.DefaultIfNone {
			return firstDefault(ctx, rows[0])
		}
		return rows[0], nil
	})
	if err != nil {
		if written {
			// A disconnected client must not cancel rollback cleanup.
			cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
			defer cancel()
			if cleanupErr := storage.Delete(cleanup, key); cleanupErr != nil {
				slog.ErrorContext(cleanup, "could not remove uncommitted CV from S3")
			}
		}
		return Detail{}, err
	}
	return detail(row), nil
}

// Replacement is a new file (and content) for an existing CV.
type Replacement struct {
	FileName   string
	PDF        []byte
	Text       *string
	Content    map[string]any
	TemplateID *string
}

// Replace gives a CV a new file and, for a generated CV, its content and
// design, keeping its id (anything pointing at it keeps working). The row is
// updated and the file overwritten in one transaction.
func Replace(ctx context.Context, userID, id uuid.UUID, in Replacement) (Detail, error) {
	if err := checkPDF(in.PDF); err != nil {
		return Detail{}, err
	}
	row, err := db.TransactionValue(ctx, func(ctx context.Context) (models.Resume, error) {
		existing, err := find(ctx, userID, id, true)
		if err != nil {
			return models.Resume{}, err
		}
		key := FileKey(userID, id)
		if existing.FileKey != nil {
			key = *existing.FileKey
		}
		var text, redacted *string
		if in.Text != nil {
			t := strings.TrimSpace(*in.Text)
			text, redacted = ptr(t), ptr(RedactContacts(t))
		}
		content, err := jsonOrNil(in.Content)
		if err != nil {
			return models.Resume{}, err
		}
		rows, err := db.Select[models.Resume](ctx, `
			update app.resumes set file_key = ?, file_name = coalesce(nullif(?, ''), file_name), size_bytes = ?,
				text = case when ?::boolean then nullif(?, '') else text end,
				text_redacted = case when ?::boolean then nullif(?, '') else text_redacted end,
				content = coalesce(?::jsonb, content),
				template_id = coalesce(?, template_id),
				updated_at = now()
			where id = ? and user_id = ?
			returning *`,
			key, in.FileName, len(in.PDF), text != nil, text, text != nil, redacted, content, in.TemplateID, id, userID)
		if err != nil {
			return models.Resume{}, err
		}
		if err := put(ctx, key, in.PDF); err != nil {
			return models.Resume{}, err
		}
		if existing.FileKey == nil {
			// A generated CV's first PDF: now it can go with an application,
			// it becomes the default when the person has none.
			return firstDefault(ctx, rows[0])
		}
		return rows[0], nil
	})
	if err != nil {
		return Detail{}, err
	}
	return detail(row), nil
}

// firstDefault makes cv the person's default CV when they have none. Under a
// per-person lock: two first PDFs drawn at once would both see none.
func firstDefault(ctx context.Context, cv models.Resume) (models.Resume, error) {
	if _, err := db.Exec(ctx, `select pg_advisory_xact_lock(hashtextextended(?, 0))`, "resume_default:"+cv.UserID.String()); err != nil {
		return models.Resume{}, err
	}
	rows, err := db.Select[models.Resume](ctx, `update app.resumes set is_default = true
		where id = ? and not exists (select 1 from app.resumes o where o.user_id = ? and o.is_default)
		returning *`, cv.ID, cv.UserID)
	if err != nil || len(rows) == 0 {
		return cv, err
	}
	return rows[0], nil
}

// Change is an edit to a CV's details; nil fields stay as they are. The
// reading status is ours alone, so it is not here.
type Change struct {
	Label     *string
	Tags      []string
	SetTags   bool
	IsDefault *bool
}

// Update edits a CV's details. Making one the default un-defaults the others
// first (the unique index allows one per person); a CV with no PDF yet can't
// be the default, since it can't go with an application.
func Update(ctx context.Context, userID, id uuid.UUID, c Change) (Detail, error) {
	if c.Label == nil && !c.SetTags && c.IsDefault == nil {
		return Get(ctx, userID, id)
	}
	row, err := db.TransactionValue(ctx, func(ctx context.Context) (models.Resume, error) {
		if c.IsDefault != nil && *c.IsDefault {
			unfinished, err := db.Select[models.Resume](ctx, "select "+summaryColumns+" from app.resumes where id = ? and user_id = ? and file_key is null", id, userID)
			if err != nil {
				return models.Resume{}, err
			}
			if len(unfinished) > 0 {
				return models.Resume{}, api.Invalid("isDefault", "A CV with no PDF yet can't be the default")
			}
			if _, err := db.Exec(ctx, "update app.resumes set is_default = false, updated_at = now() where user_id = ? and id <> ? and is_default", userID, id); err != nil {
				return models.Resume{}, err
			}
		}
		var tags any
		if c.SetTags {
			tags = pgStrings(c.Tags)
		}
		rows, err := db.Select[models.Resume](ctx, `
			update app.resumes set label = coalesce(?, label), tags = coalesce(?::text[], tags),
				is_default = coalesce(?, is_default), updated_at = now()
			where id = ? and user_id = ?
			returning *`, c.Label, tags, c.IsDefault, id, userID)
		if err != nil {
			return models.Resume{}, err
		}
		if len(rows) == 0 {
			// Rolls the un-defaulting back too.
			return models.Resume{}, api.Fail(api.NotFound, "No such CV")
		}
		return rows[0], nil
	})
	if err != nil {
		return Detail{}, err
	}
	return detail(row), nil
}

// Delete takes the same row lock as Replace, so a concurrent render cannot
// write the PDF back between removing the object and deleting its row.
func Delete(ctx context.Context, userID, id uuid.UUID) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		row, err := find(ctx, userID, id, true)
		if err != nil {
			return err
		}
		if row.FileKey != nil {
			if err := removeFile(ctx, *row.FileKey); err != nil {
				return err
			}
		}
		_, err = db.Exec(ctx, "delete from app.resumes where id = ? and user_id = ?", id, userID)
		return err
	})
}

// DeleteAllFiles removes every stored CV file of the person (account
// deletion; the rows go with the user): each file a row names, then the
// person's whole folder, so a file whose row never committed goes too.
func DeleteAllFiles(ctx context.Context, userID uuid.UUID) error {
	// account.Delete already locks the user against new CVs. Lock every CV
	// until the account is gone, including those awaiting their first PDF.
	rows, err := db.Select[models.Resume](ctx, "select file_key from app.resumes where user_id = ? order by id for update", userID)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if row.FileKey == nil {
			continue
		}
		if err := removeFile(ctx, *row.FileKey); err != nil {
			return err
		}
	}
	if !HasStorage(ctx) {
		// A development account without files can still be deleted.
		return nil
	}
	if err := storage.DeleteDirectory(ctx, fmt.Sprintf("resumes/%s", userID)); err != nil {
		return unavailable(err)
	}
	return nil
}

// Download is a short-lived link to the CV's file.
func Download(ctx context.Context, userID, id uuid.UUID) (FileURL, error) {
	row, err := find(ctx, userID, id, false)
	if err != nil {
		return FileURL{}, err
	}
	if row.FileKey == nil {
		return FileURL{}, api.Fail(api.NotFound, "This CV has no file")
	}
	key := *row.FileKey
	expires := time.Now().Add(downloadFor)

	onDisk, err := storage.Exists(ctx, key)
	if err != nil {
		return FileURL{}, unavailable(err)
	}
	if !onDisk {
		return FileURL{}, api.Fail(api.NotFound, "This CV's file is missing")
	}
	link, err := storage.TemporaryURL(ctx, key, downloadFor)
	if err != nil {
		return FileURL{}, unavailable(err)
	}
	return FileURL{URL: link, ExpiresAt: expires}, nil
}

// FileKey is where a CV's PDF is stored.
func FileKey(userID, id uuid.UUID) string {
	return fmt.Sprintf("resumes/%s/%s.pdf", userID, id)
}

func find(ctx context.Context, userID, id uuid.UUID, forUpdate bool) (models.Resume, error) {
	query := "select * from app.resumes where id = ? and user_id = ?"
	if forUpdate {
		query += " for update"
	}
	rows, err := db.Select[models.Resume](ctx, query, id, userID)
	if err != nil {
		return models.Resume{}, err
	}
	if len(rows) == 0 {
		return models.Resume{}, api.Fail(api.NotFound, "No such CV")
	}
	return rows[0], nil
}

// checkPDF refuses a file over the size cap or one that isn't a PDF (it
// starts with "%PDF-"; the spec allows a little junk first, real files have none).
func checkPDF(b []byte) error {
	if len(b) > MaxBytes {
		return api.Fail(api.FileTooLarge, "A CV can be at most 10 MB")
	}
	if !bytes.HasPrefix(b, []byte("%PDF-")) {
		return api.Fail(api.FileTypeNotAllowed, "A CV must be a PDF")
	}
	return nil
}

// HasStorage reports whether the application's CV disk has an S3 bucket.
func HasStorage(ctx context.Context) bool {
	disks := config.From(ctx).Filesystems
	disk, ok := disks.Disks[disks.Default].(config.S3Disk)
	return ok && disk.Bucket != ""
}

func put(ctx context.Context, key string, b []byte) error {
	if !HasStorage(ctx) {
		return unavailable(errors.New("CV uploads require S3-compatible storage"))
	}
	if err := storage.Put(ctx, key, b); err != nil {
		slog.ErrorContext(ctx, "storage put failed", "error", err)
		return api.Fail(api.StorageUnavailable, "Could not store the file: try again")
	}
	return nil
}

// removeFile deletes a CV's file from the storage disk.
func removeFile(ctx context.Context, key string) error {
	if err := storage.Delete(ctx, key); err != nil {
		return unavailable(err)
	}
	return nil
}

func unavailable(err error) error {
	slog.Error("storage failed", "error", err)
	return api.Fail(api.StorageUnavailable, "File storage failed: try again")
}

// readableText is the PDF's text, or "" when there is too little to read (a
// scan).
func readableText(b []byte) string {
	if text := pdfText(b); len(text) >= minReadableChars {
		return text
	}
	return ""
}

// pdfText is the PDF's text, or "" when it can't be read (a malformed file
// can panic the reader).
func pdfText(b []byte) (text string) {
	defer func() {
		if recover() != nil {
			text = ""
		}
	}()
	r, err := pdf.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return ""
	}
	plain, err := r.GetPlainText()
	if err != nil {
		return ""
	}
	out, err := io.ReadAll(io.LimitReader(plain, 1<<20))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(strings.ToValidUTF8(strings.ReplaceAll(string(out), "\x00", ""), ""))
}

func jsonOrNil(v map[string]any) (*string, error) {
	if v == nil {
		return nil, nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, errors.Join(api.Invalid("content", "content is not JSON"), err)
	}
	s := string(b)
	return &s, nil
}

func ptr[T any](v T) *T { return &v }
