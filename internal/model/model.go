package model

import (
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Artist represents an entry from the participating-artist roster.
type Artist struct {
	Name     string `json:"name"`
	Edition  string `json:"edition"`
	Category string `json:"category"`
	Title    string `json:"title"`
}

// Member represents an entry from the member academic data sheet.
type Member struct {
	Name     string `json:"name"`
	MemberID string `json:"member_id"`
	Title    string `json:"title"`
}

// Work is a single artwork file discovered in the image catalog.
type Work struct {
	ID         string `json:"id"`
	SourcePath string `json:"source_path"`
	FileName   string `json:"file_name"`
	Edition    string `json:"edition"`
	Category   string `json:"category"`
	Author     string `json:"author"`
	Title      string `json:"title"`
	Format     string `json:"format"`
	Width      int    `json:"width"`
	Height     int    `json:"height"`
}

// NewWork constructs a Work from a discovered file path and its catalog
// coordinates (edition / category / author extracted from the directory tree).
func NewWork(source, edition, category, author string) *Work {
	w := &Work{
		SourcePath: source,
		FileName:   filepath.Base(source),
		Edition:    edition,
		Category:   category,
		Author:     author,
		Format:     strings.ToLower(filepath.Ext(source)),
		Title:      titleFromName(filepath.Base(source)),
	}
	w.ID = w.ComputeID()
	return w
}

// ComputeID returns a stable identifier for the work so that checkpoint state
// remains consistent across runs (idempotency / resume).
func (w *Work) ComputeID() string {
	h := sha256.Sum256([]byte(w.Edition + "|" + w.Category + "|" + w.Author + "|" + w.SourcePath))
	return hex.EncodeToString(h[:])[:16]
}

func titleFromName(name string) string {
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	base = strings.ReplaceAll(base, "_", " ")
	base = strings.ReplaceAll(base, "-", " ")
	return strings.TrimSpace(base)
}

// EditionIndex extracts the leading numeric edition index (e.g. "第14届" -> 14)
// used for deterministic cross-edition ordering.
func EditionIndex(s string) int {
	num := ""
	for _, r := range s {
		if r >= '0' && r <= '9' {
			num += string(r)
		} else if num != "" {
			break
		}
	}
	n, _ := strconv.Atoi(num)
	return n
}

// IssueType classifies an anomaly discovered while processing a work.
type IssueType string

const (
	IssueFormatInvalid  IssueType = "format_invalid"
	IssueResolutionLow  IssueType = "resolution_low"
	IssueAuthorMismatch IssueType = "author_mismatch"
	IssueDuplicate      IssueType = "duplicate"
	IssueMoveFailed     IssueType = "move_failed"
	IssueUndecodable    IssueType = "undecodable"
)

// Issue is a single recorded anomaly attached to a work.
type Issue struct {
	Work   *Work     `json:"work"`
	Type   IssueType `json:"type"`
	Detail string    `json:"detail"`
}

// RecordStatus is the lifecycle status of a work within a run.
type RecordStatus string

const (
	StatusPending   RecordStatus = "pending"
	StatusMoved     RecordStatus = "moved"
	StatusSkipped   RecordStatus = "skipped"
	StatusFailed    RecordStatus = "failed"
	StatusDuplicate RecordStatus = "duplicate"
)

// Record ties a Work to its planned/realized archive outcome.
type Record struct {
	Work        *Work        `json:"work"`
	TargetPath  string       `json:"target_path"`
	Status      RecordStatus `json:"status"`
	Hash        string       `json:"hash"`
	ArchivedAt  time.Time    `json:"archived_at"`
	Reason      string       `json:"reason,omitempty"`
	IssueType   IssueType    `json:"issue_type,omitempty"`
	IssueDetail string       `json:"issue_detail,omitempty"`
}
