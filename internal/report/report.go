package report

import (
	"encoding/csv"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"artarchive/internal/model"
)

func ensureParent(path string) error {
	if dir := filepath.Dir(path); dir != "" {
		return os.MkdirAll(dir, 0o755)
	}
	return nil
}

// WriteManifest writes the archive manifest CSV (one row per archived work).
func WriteManifest(path string, records []*model.Record) error {
	if err := ensureParent(path); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	w := csv.NewWriter(f)
	defer w.Flush()
	if err := w.Write([]string{"edition", "category", "author", "title", "format", "width", "height", "source", "target", "status", "hash", "archived_at"}); err != nil {
		return err
	}
	for _, r := range records {
		if r == nil || r.Work == nil {
			continue
		}
		if err := w.Write([]string{
			r.Work.Edition, r.Work.Category, r.Work.Author, r.Work.Title,
			r.Work.Format, strconv.Itoa(r.Work.Width), strconv.Itoa(r.Work.Height),
			r.Work.SourcePath, r.TargetPath, string(r.Status), r.Hash,
			r.ArchivedAt.Format(time.RFC3339),
		}); err != nil {
			return err
		}
	}
	return w.Error()
}

// WriteExceptions writes the exception report CSV (one row per anomaly).
func WriteExceptions(path string, issues []*model.Issue) error {
	if err := ensureParent(path); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	w := csv.NewWriter(f)
	defer w.Flush()
	if err := w.Write([]string{"edition", "category", "author", "title", "source", "issue_type", "detail"}); err != nil {
		return err
	}
	for _, iss := range issues {
		if iss == nil || iss.Work == nil {
			continue
		}
		if err := w.Write([]string{
			iss.Work.Edition, iss.Work.Category, iss.Work.Author, iss.Work.Title,
			iss.Work.SourcePath, string(iss.Type), iss.Detail,
		}); err != nil {
			return err
		}
	}
	return w.Error()
}

// WritePreview writes a dry-run plan CSV listing planned targets and issues
// without performing any file operations.
func WritePreview(path string, records []*model.Record) error {
	if err := ensureParent(path); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	w := csv.NewWriter(f)
	defer w.Flush()
	if err := w.Write([]string{"edition", "category", "author", "title", "source", "planned_target", "status", "issue"}); err != nil {
		return err
	}
	for _, r := range records {
		if r == nil || r.Work == nil {
			continue
		}
		issue := ""
		if r.IssueType != "" {
			issue = string(r.IssueType) + ": " + r.IssueDetail
		}
		if err := w.Write([]string{
			r.Work.Edition, r.Work.Category, r.Work.Author, r.Work.Title,
			r.Work.SourcePath, r.TargetPath, string(r.Status), issue,
		}); err != nil {
			return err
		}
	}
	return w.Error()
}
