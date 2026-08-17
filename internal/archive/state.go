package archive

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"artarchive/internal/model"
)

// StateItem is the persisted outcome for a single work, used as the source of
// truth for the manifest, exception report and idempotent resume.
type StateItem struct {
	WorkID      string    `json:"work_id"`
	Source      string    `json:"source"`
	Target      string    `json:"target"`
	Edition     string    `json:"edition"`
	Category    string    `json:"category"`
	Author      string    `json:"author"`
	Title       string    `json:"title"`
	Format      string    `json:"format"`
	Width       int       `json:"width"`
	Height      int       `json:"height"`
	Status      string    `json:"status"`
	Hash        string    `json:"hash,omitempty"`
	IssueType   string    `json:"issue_type,omitempty"`
	IssueDetail string    `json:"issue_detail,omitempty"`
	MovedAt     time.Time `json:"moved_at,omitempty"`
	Error       string    `json:"error,omitempty"`
}

// ToRecord converts a state item into a model.Record for report generation.
func (it StateItem) ToRecord() *model.Record {
	return &model.Record{
		Work: &model.Work{
			ID: it.WorkID, Edition: it.Edition, Category: it.Category,
			Author: it.Author, Title: it.Title, Format: it.Format,
			Width: it.Width, Height: it.Height, SourcePath: it.Source,
		},
		TargetPath: it.Target,
		Status:     model.RecordStatus(it.Status),
		Hash:       it.Hash,
		ArchivedAt: it.MovedAt,
		Reason:     it.Error,
	}
}

// State is the checkpoint store: a map of work-id -> outcome, persisted to disk
// atomically and safe for concurrent access.
type State struct {
	path  string
	mu    sync.Mutex
	Items map[string]StateItem `json:"items"`
}

// LoadState reads the checkpoint file at path; a missing file yields empty state.
func LoadState(path string) (*State, error) {
	s := &State{path: path, Items: map[string]StateItem{}}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return s, nil
		}
		return nil, err
	}
	if len(data) == 0 {
		return s, nil
	}
	if err := json.Unmarshal(data, s); err != nil {
		return nil, err
	}
	if s.Items == nil {
		s.Items = map[string]StateItem{}
	}
	return s, nil
}

// Get returns the item for id and whether it existed.
func (s *State) Get(id string) (StateItem, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	it, ok := s.Items[id]
	return it, ok
}

// Set stores or replaces an item.
func (s *State) Set(it StateItem) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Items[it.WorkID] = it
}

// Save atomically writes the checkpoint to disk (temp file + rename).
func (s *State) Save() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if dir := filepath.Dir(s.path); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// Sorted returns all items ordered for deterministic manifest output.
func (s *State) Sorted() []StateItem {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]StateItem, 0, len(s.Items))
	for _, it := range s.Items {
		out = append(out, it)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if model.EditionIndex(out[i].Edition) != model.EditionIndex(out[j].Edition) {
			return model.EditionIndex(out[i].Edition) < model.EditionIndex(out[j].Edition)
		}
		if out[i].Category != out[j].Category {
			return out[i].Category < out[j].Category
		}
		if out[i].Author != out[j].Author {
			return out[i].Author < out[j].Author
		}
		return out[i].Title < out[j].Title
	})
	return out
}
