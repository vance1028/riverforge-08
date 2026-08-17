package archive

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"artarchive/internal/audit"
	"artarchive/internal/catalog"
	"artarchive/internal/config"
	"artarchive/internal/dedup"
	"artarchive/internal/model"
	"artarchive/internal/naming"
	"artarchive/internal/report"
	"artarchive/internal/validate"
)

// Engine orchestrates scanning, validation, dedup, archival and reporting.
type Engine struct {
	cfg   *config.Config
	audit *audit.Logger
	state *State
}

// New creates an engine, loading any existing checkpoint for resume.
func New(cfg *config.Config, al *audit.Logger) (*Engine, error) {
	st, err := LoadState(cfg.State.Checkpoint)
	if err != nil {
		return nil, fmt.Errorf("load state: %w", err)
	}
	return &Engine{cfg: cfg, audit: al, state: st}, nil
}

// Plan is the fully resolved preview of a run: works, records and issues.
type Plan struct {
	Works   []*model.Work
	Records []*model.Record
	Issues  []*model.Issue
}

// Report summarizes a preview or an executed run.
type Report struct {
	Total         int
	ToMove        int
	Moved         int
	Skipped       int
	Failed        int
	Duplicates    int
	ManifestPath  string
	ExceptionPath string
	PreviewPath   string
	Records       []*model.Record
	Issues        []*model.Issue
}

// BuildPlan scans inputs, validates each work, applies dedup and resolves
// archive target paths. It performs no file mutations and is therefore the
// basis of the mandatory dry-run preview.
func (e *Engine) BuildPlan(ctx context.Context) (*Plan, error) {
	current, err := catalog.ScanImageTree(e.cfg.Inputs.ImageRoot, e.cfg.Archive.Structure)
	if err != nil {
		return nil, fmt.Errorf("scan images: %w", err)
	}
	artists, err := catalog.LoadArtists(e.cfg.Inputs.ArtistList)
	if err != nil {
		return nil, fmt.Errorf("load artists: %w", err)
	}
	type akey struct{ edition, category, author string }
	artistSet := map[akey]bool{}
	for _, a := range artists {
		artistSet[akey{a.Edition, a.Category, a.Name}] = true
	}

	// Include previously-moved works so dedup "keep" decisions stay stable on
	// resume (their sources have left the catalog but they remain the keeper).
	stateMoved := map[string]bool{}
	all := append([]*model.Work{}, current...)
	for _, it := range e.state.Items {
		if it.Status == string(model.StatusMoved) {
			all = append(all, &model.Work{
				ID: it.WorkID, Edition: it.Edition, Category: it.Category,
				Author: it.Author, Title: it.Title, SourcePath: it.Source,
			})
			stateMoved[it.WorkID] = true
		}
	}
	dup := dedup.Find(all, e.cfg.Dedup.Fields, e.cfg.Dedup.CrossEdition, stateMoved)

	plan := &Plan{Works: current}
	seqCounter := map[string]int{}
	for _, w := range current {
		rec := &model.Record{Work: w, Status: model.StatusPending}

		// Format gate.
		if !validate.CheckFormat(w.Format, e.cfg.Archive.AllowedFormats) {
			rec.Status = model.StatusFailed
			rec.Reason = "format_invalid"
			rec.IssueType = model.IssueFormatInvalid
			rec.IssueDetail = w.Format
			plan.Issues = append(plan.Issues, &model.Issue{Work: w, Type: model.IssueFormatInvalid, Detail: w.Format})
			plan.Records = append(plan.Records, rec)
			continue
		}

		// Resolution gate (decode header; warn or fail per strict flag).
		width, height, derr := validate.ReadDimensions(w.SourcePath)
		if derr != nil {
			plan.Issues = append(plan.Issues, &model.Issue{Work: w, Type: model.IssueUndecodable, Detail: derr.Error()})
			if e.cfg.Archive.StrictResolution {
				rec.Status = model.StatusFailed
				rec.Reason = "undecodable"
				rec.IssueType = model.IssueUndecodable
				rec.IssueDetail = derr.Error()
				plan.Records = append(plan.Records, rec)
				continue
			}
		} else {
			w.Width = width
			w.Height = height
			if !validate.CheckResolution(width, height, e.cfg.Archive.MinWidth, e.cfg.Archive.MinHeight) {
				detail := fmt.Sprintf("%dx%d < %dx%d", width, height, e.cfg.Archive.MinWidth, e.cfg.Archive.MinHeight)
				plan.Issues = append(plan.Issues, &model.Issue{Work: w, Type: model.IssueResolutionLow, Detail: detail})
				if e.cfg.Archive.StrictResolution {
					rec.Status = model.StatusFailed
					rec.Reason = "resolution_low"
					rec.IssueType = model.IssueResolutionLow
					rec.IssueDetail = fmt.Sprintf("%dx%d", width, height)
					plan.Records = append(plan.Records, rec)
					continue
				}
				rec.IssueType = model.IssueResolutionLow
				rec.IssueDetail = fmt.Sprintf("%dx%d", width, height)
			}
		}

		// Author-work correspondence gate.
		if len(artists) > 0 && !artistSet[akey{w.Edition, w.Category, w.Author}] {
			plan.Issues = append(plan.Issues, &model.Issue{Work: w, Type: model.IssueAuthorMismatch, Detail: w.Author})
			rec.Status = model.StatusFailed
			rec.Reason = "author_mismatch"
			rec.IssueType = model.IssueAuthorMismatch
			rec.IssueDetail = w.Author
			plan.Records = append(plan.Records, rec)
			continue
		}

		// Dedup gate.
		if dup.DuplicateIDs[w.ID] {
			plan.Issues = append(plan.Issues, &model.Issue{Work: w, Type: model.IssueDuplicate, Detail: dup.Reasons[w.ID]})
			rec.Status = model.StatusDuplicate
			rec.Reason = "duplicate"
			rec.IssueType = model.IssueDuplicate
			rec.IssueDetail = dup.Reasons[w.ID]
			plan.Records = append(plan.Records, rec)
			continue
		}

		// Resolve target path with a per-author sequence for uniqueness.
		gk := w.Edition + "|" + w.Category + "|" + w.Author
		seqCounter[gk]++
		fields := map[string]string{
			"edition":  w.Edition,
			"category": w.Category,
			"author":   w.Author,
			"title":    w.Title,
		}
		rec.TargetPath = naming.ResolveTarget(
			e.cfg.Archive.Root, e.cfg.Archive.Structure,
			e.cfg.Archive.NamingPattern, fields, seqCounter[gk], w.Format,
		)
		plan.Records = append(plan.Records, rec)
	}
	return plan, nil
}

// SummarizePreview turns a plan into a preview Report without writing files.
func (e *Engine) SummarizePreview(plan *Plan) *Report {
	rep := &Report{Records: plan.Records, Issues: plan.Issues, Total: len(plan.Records)}
	for _, rec := range plan.Records {
		switch rec.Status {
		case model.StatusPending:
			rep.ToMove++
		case model.StatusFailed:
			rep.Failed++
		case model.StatusDuplicate:
			rep.Duplicates++
		case model.StatusSkipped:
			rep.Skipped++
		}
	}
	return rep
}

// WritePreview writes the dry-run preview CSVs (planned actions + issues).
func (e *Engine) WritePreview(plan *Plan) error {
	pvPath := e.cfg.Output.Manifest + ".preview.csv"
	pePath := e.cfg.Output.ExceptionReport + ".preview.csv"
	if err := report.WritePreview(pvPath, plan.Records); err != nil {
		return err
	}
	if err := report.WriteExceptions(pePath, plan.Issues); err != nil {
		return err
	}
	return nil
}

// Preview builds the plan and writes preview files; it moves nothing.
func (e *Engine) Preview(ctx context.Context) (*Report, error) {
	plan, err := e.BuildPlan(ctx)
	if err != nil {
		return nil, err
	}
	rep := e.SummarizePreview(plan)
	if err := e.WritePreview(plan); err != nil {
		return nil, err
	}
	rep.PreviewPath = e.cfg.Output.Manifest + ".preview.csv"
	return rep, nil
}

// Run builds the plan and executes it (idempotent and resumable).
func (e *Engine) Run(ctx context.Context) (*Report, error) {
	plan, err := e.BuildPlan(ctx)
	if err != nil {
		return nil, err
	}
	return e.Execute(ctx, plan)
}

// Resume is an alias for Run: execution is idempotent and resumes from the
// checkpoint automatically.
func (e *Engine) Resume(ctx context.Context) (*Report, error) {
	return e.Run(ctx)
}

// Execute performs the planned moves, recording state and audit entries, and
// then writes the manifest and exception report from the checkpoint state.
func (e *Engine) Execute(ctx context.Context, plan *Plan) (*Report, error) {
	batch := e.cfg.Archive.BatchSize
	processed := 0
	for _, rec := range plan.Records {
		if err := ctx.Err(); err != nil {
			_ = e.state.Save()
			return nil, err
		}
		w := rec.Work
		switch rec.Status {
		case model.StatusFailed, model.StatusDuplicate:
			e.state.Set(e.itemFromRecord(rec, rec.Status, ""))
			e.audit.Log(audit.Entry{
				Action: "skip", Actor: "archive-tool", Source: w.SourcePath,
				Target: rec.TargetPath, Status: string(rec.Status), Detail: rec.IssueDetail,
			})
			continue
		case model.StatusPending:
			// proceed to move
		default:
			continue
		}
		perm := e.permOf(w.SourcePath)
		if err := e.moveOne(rec); err != nil {
			rec.Status = model.StatusFailed
			rec.Reason = err.Error()
			rec.IssueType = model.IssueMoveFailed
			rec.IssueDetail = err.Error()
			e.state.Set(e.itemFromRecord(rec, model.StatusFailed, err.Error()))
			e.audit.Log(audit.Entry{
				Action: "move", Actor: "archive-tool", Source: w.SourcePath,
				Target: rec.TargetPath, Status: "failed", Perm: perm, Detail: err.Error(),
			})
		} else {
			e.audit.Log(audit.Entry{
				Action: "move", Actor: "archive-tool", Source: w.SourcePath,
				Target: rec.TargetPath, Status: "moved", Perm: perm,
			})
		}
		processed++
		if batch > 0 && processed%batch == 0 {
			if err := e.state.Save(); err != nil {
				return nil, fmt.Errorf("save state: %w", err)
			}
		}
	}
	if err := e.state.Save(); err != nil {
		return nil, fmt.Errorf("save state: %w", err)
	}
	return e.finalize(plan)
}

func (e *Engine) finalize(plan *Plan) (*Report, error) {
	items := e.state.Sorted()
	rep := &Report{Records: plan.Records, Issues: plan.Issues}
	var manifestRecs []*model.Record
	var excIssues []*model.Issue
	for _, it := range items {
		rep.Total++
		switch model.RecordStatus(it.Status) {
		case model.StatusMoved:
			rep.Moved++
			manifestRecs = append(manifestRecs, it.ToRecord())
		case model.StatusSkipped:
			rep.Skipped++
		case model.StatusFailed:
			rep.Failed++
		case model.StatusDuplicate:
			rep.Duplicates++
		}
		if it.IssueType != "" || it.Status == string(model.StatusFailed) || it.Status == string(model.StatusDuplicate) {
			itype := model.IssueType(it.IssueType)
			detail := it.IssueDetail
			if itype == "" {
				itype = model.IssueMoveFailed
				detail = it.Error
			}
			excIssues = append(excIssues, &model.Issue{
				Work: &model.Work{
					ID: it.WorkID, Edition: it.Edition, Category: it.Category,
					Author: it.Author, Title: it.Title, SourcePath: it.Source,
				},
				Type:   itype,
				Detail: detail,
			})
		}
	}
	if err := report.WriteManifest(e.cfg.Output.Manifest, manifestRecs); err != nil {
		return nil, err
	}
	if err := report.WriteExceptions(e.cfg.Output.ExceptionReport, excIssues); err != nil {
		return nil, err
	}
	rep.ManifestPath = e.cfg.Output.Manifest
	rep.ExceptionPath = e.cfg.Output.ExceptionReport
	return rep, nil
}

func (e *Engine) moveOne(rec *model.Record) error {
	target := rec.TargetPath
	if target == "" {
		return errors.New("empty target path")
	}
	srcHash, err := e.hashFile(rec.Work.SourcePath)
	if err != nil {
		return fmt.Errorf("hash source: %w", err)
	}
	// Idempotency: target already present with identical content.
	if _, err := os.Stat(target); err == nil {
		if tgtHash, _ := e.hashFile(target); tgtHash == srcHash {
			rec.Status = model.StatusMoved
			rec.Hash = tgtHash
			rec.ArchivedAt = time.Now().UTC()
			e.state.Set(e.itemFromRecord(rec, model.StatusMoved, ""))
			return nil
		}
		target = e.resolveCollision(target, srcHash)
		rec.TargetPath = target
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return fmt.Errorf("mkdir: %w", err)
	}
	if err := moveFile(rec.Work.SourcePath, target); err != nil {
		return fmt.Errorf("move file: %w", err)
	}
	rec.Status = model.StatusMoved
	rec.Hash = srcHash
	rec.ArchivedAt = time.Now().UTC()
	e.state.Set(e.itemFromRecord(rec, model.StatusMoved, ""))
	return nil
}

func (e *Engine) resolveCollision(target, srcHash string) string {
	dir := filepath.Dir(target)
	ext := filepath.Ext(target)
	base := strings.TrimSuffix(filepath.Base(target), ext)
	for i := 2; ; i++ {
		cand := filepath.Join(dir, fmt.Sprintf("%s_%d%s", base, i, ext))
		if _, err := os.Stat(cand); os.IsNotExist(err) {
			return cand
		}
		if h, _ := e.hashFile(cand); h == srcHash {
			return cand
		}
	}
}

func (e *Engine) itemFromRecord(rec *model.Record, status model.RecordStatus, errMsg string) StateItem {
	w := rec.Work
	return StateItem{
		WorkID:      w.ID,
		Source:      w.SourcePath,
		Target:      rec.TargetPath,
		Edition:     w.Edition,
		Category:    w.Category,
		Author:      w.Author,
		Title:       w.Title,
		Format:      w.Format,
		Width:       w.Width,
		Height:      w.Height,
		Status:      string(status),
		Hash:        rec.Hash,
		IssueType:   string(rec.IssueType),
		IssueDetail: rec.IssueDetail,
		MovedAt:     rec.ArchivedAt,
		Error:       errMsg,
	}
}

func (e *Engine) hashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func (e *Engine) permOf(path string) string {
	info, err := os.Stat(path)
	if err != nil {
		return ""
	}
	return info.Mode().String()
}

// moveFile tries an atomic rename and falls back to copy+remove for
// cross-device moves (the source and archive root may be on different mounts).
func moveFile(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	if err := copyFile(src, dst); err != nil {
		return err
	}
	_ = os.Remove(src)
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Sync(); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
