package audit

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Entry is a single auditable operation record.
type Entry struct {
	Time   time.Time `json:"time"`
	Action string    `json:"action"`
	Actor  string    `json:"actor"`
	Source string    `json:"source"`
	Target string    `json:"target"`
	Status string    `json:"status"`
	Perm   string    `json:"perm,omitempty"`
	Detail string    `json:"detail,omitempty"`
}

// Logger is an append-only, concurrency-safe audit log writer.
type Logger struct {
	mu   sync.Mutex
	file *os.File
	w    *bufio.Writer
}

// Open creates or appends to the audit log at path, creating parent dirs.
func Open(path string) (*Logger, error) {
	if dir := filepath.Dir(path); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, err
		}
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, err
	}
	return &Logger{file: f, w: bufio.NewWriter(f)}, nil
}

// Log appends one structured entry, flushing immediately so that an
// interruption never loses committed operations.
func (l *Logger) Log(e Entry) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if e.Time.IsZero() {
		e.Time = time.Now().UTC()
	}
	b, _ := json.Marshal(e)
	l.w.Write(b)
	l.w.WriteByte('\n')
	l.w.Flush()
}

// Close flushes and closes the underlying file.
func (l *Logger) Close() error {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.w != nil {
		l.w.Flush()
	}
	return l.file.Close()
}
