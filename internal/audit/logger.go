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

// Entry represents one auditable action.
type Entry struct {
	Timestamp     time.Time      `json:"timestamp"`
	Action        string         `json:"action"`
	SpreadsheetID string         `json:"spreadsheet_id,omitempty"`
	Range         string         `json:"range,omitempty"`
	OperationID   string         `json:"operation_id,omitempty"`
	Status        string         `json:"status"`
	RequesterNote string         `json:"requester_note,omitempty"`
	ConflictCells int            `json:"conflict_cells,omitempty"`
	BeforeValues  [][]any        `json:"before_values,omitempty"`
	AfterValues   [][]any        `json:"after_values,omitempty"`
	UpdatedRange  string         `json:"updated_range,omitempty"`
	Metadata      map[string]any `json:"metadata,omitempty"`
	Error         string         `json:"error,omitempty"`
}

// Logger writes JSONL audit logs.
type Logger struct {
	path string
	mu   sync.Mutex
}

func NewLogger(path string) (*Logger, error) {
	if path == "" {
		return nil, fmt.Errorf("audit log path is required")
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create audit log directory: %w", err)
	}

	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, fmt.Errorf("open audit log file: %w", err)
	}
	_ = f.Close()

	return &Logger{path: path}, nil
}

func (l *Logger) Path() string {
	return l.path
}

func (l *Logger) Log(entry Entry) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	if entry.Timestamp.IsZero() {
		entry.Timestamp = time.Now().UTC()
	}

	b, err := json.Marshal(entry)
	if err != nil {
		return fmt.Errorf("marshal audit entry: %w", err)
	}

	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("open audit log file: %w", err)
	}
	defer f.Close()

	if _, err := f.Write(append(b, '\n')); err != nil {
		return fmt.Errorf("write audit log: %w", err)
	}

	return nil
}

// ReadRecent returns most recent log entries, oldest-to-newest within the selected window.
func (l *Logger) ReadRecent(limit int) ([]Entry, error) {
	if limit <= 0 {
		limit = 50
	}

	f, err := os.Open(l.path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("open audit log file: %w", err)
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	lines := make([]string, 0, limit)
	for scanner.Scan() {
		line := scanner.Text()
		if len(lines) == limit {
			copy(lines, lines[1:])
			lines[len(lines)-1] = line
			continue
		}
		lines = append(lines, line)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("scan audit log: %w", err)
	}

	entries := make([]Entry, 0, len(lines))
	for _, line := range lines {
		var e Entry
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			continue
		}
		entries = append(entries, e)
	}
	return entries, nil
}
