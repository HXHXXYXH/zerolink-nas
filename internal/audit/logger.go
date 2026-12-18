package audit

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Event represents a single audited operation in ZeroLink-NAS.
type Event struct {
	Timestamp  time.Time `json:"timestamp"`
	Action     string    `json:"action"` // e.g., hardlink.create, hardlink.unlink, bindmount.add, bindmount.mount, auth.login
	Actor      string    `json:"actor,omitempty"`
	SourcePath string    `json:"source_path,omitempty"`
	TargetPath string    `json:"target_path,omitempty"`
	DryRun     bool      `json:"dry_run,omitempty"`
	Count      int       `json:"count,omitempty"`
	Status     string    `json:"status"` // ok, warning, error, skipped
	Message    string    `json:"message,omitempty"`
}

// Logger persists audit events as JSON Lines (JSONL) and retains an in-memory tail ring
// for instant Dashboard queries without scanning large log files.
type Logger struct {
	mu               sync.RWMutex
	filePath         string
	maxMem           int
	recent           []Event
	hardLinksCreated int
}

// NewLogger opens or creates a JSONL audit log at filePath and preloads up to maxMem recent events.
func NewLogger(filePath string, maxMem int) (*Logger, error) {
	if maxMem <= 0 {
		maxMem = 500
	}
	if filePath != "" {
		if err := os.MkdirAll(filepath.Dir(filePath), 0o750); err != nil {
			return nil, fmt.Errorf("create audit log dir: %w", err)
		}
	}
	l := &Logger{
		filePath: filePath,
		maxMem:   maxMem,
		recent:   make([]Event, 0, maxMem),
	}
	if filePath != "" {
		if err := l.loadRecent(); err != nil {
			return nil, err
		}
	}
	return l, nil
}

func (l *Logger) loadRecent() error {
	f, err := os.Open(l.filePath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("open audit log: %w", err)
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		var ev Event
		if err := json.Unmarshal(line, &ev); err != nil {
			continue // ignore partial/corrupt lines
		}
		l.appendMemLocked(ev)
	}
	return scanner.Err()
}

func (l *Logger) appendMemLocked(ev Event) {
	if ev.Action == "hardlink.create" && !ev.DryRun && ev.Count > 0 {
		l.hardLinksCreated += ev.Count
	}
	if len(l.recent) >= l.maxMem {
		copy(l.recent, l.recent[1:])
		l.recent[len(l.recent)-1] = ev
	} else {
		l.recent = append(l.recent, ev)
	}
}

// Record logs an audit event to memory and appends it to the JSONL file.
func (l *Logger) Record(ev Event) error {
	if ev.Timestamp.IsZero() {
		ev.Timestamp = time.Now().UTC()
	}
	l.mu.Lock()
	defer l.mu.Unlock()

	l.appendMemLocked(ev)
	if l.filePath == "" {
		return nil
	}

	data, err := json.Marshal(ev)
	if err != nil {
		return fmt.Errorf("marshal audit event: %w", err)
	}
	data = append(data, '\n')

	f, err := os.OpenFile(l.filePath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return fmt.Errorf("append audit log: %w", err)
	}
	_, writeErr := f.Write(data)
	closeErr := f.Close()
	if writeErr != nil {
		return writeErr
	}
	return closeErr
}

// HardLinksCreatedCount returns the cumulative number of non-dry-run hard links created via ZeroLink-NAS.
func (l *Logger) HardLinksCreatedCount() int {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.hardLinksCreated
}

// Recent returns up to limit most recent events, ordered newest-first.
func (l *Logger) Recent(limit int) []Event {
	l.mu.RLock()
	defer l.mu.RUnlock()

	n := len(l.recent)
	if limit <= 0 || limit > n {
		limit = n
	}
	out := make([]Event, 0, limit)
	for i := n - 1; i >= n-limit; i-- {
		out = append(out, l.recent[i])
	}
	return out
}
