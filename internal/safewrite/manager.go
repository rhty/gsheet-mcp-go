package safewrite

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sync"
	"time"
)

// PendingWrite represents a write operation that needs explicit approval.
type PendingWrite struct {
	ID               string    `json:"id"`
	CreatedAt        time.Time `json:"created_at"`
	ExpiresAt        time.Time `json:"expires_at"`
	SpreadsheetID    string    `json:"spreadsheet_id"`
	Range            string    `json:"range"`
	Values           [][]any   `json:"values"`
	BeforeValues     [][]any   `json:"before_values"`
	ValueInputOption string    `json:"value_input_option"`
	RequesterNote    string    `json:"requester_note,omitempty"`
	ConflictCells    int       `json:"conflict_cells"`
}

type Manager struct {
	ttl time.Duration
	mu  sync.Mutex
	ops map[string]PendingWrite
}

func NewManager(ttl time.Duration) *Manager {
	return &Manager{
		ttl: ttl,
		ops: make(map[string]PendingWrite),
	}
}

func (m *Manager) Create(op PendingWrite) (PendingWrite, error) {
	id, err := newID()
	if err != nil {
		return PendingWrite{}, err
	}

	now := time.Now().UTC()
	op.ID = id
	op.CreatedAt = now
	op.ExpiresAt = now.Add(m.ttl)

	m.mu.Lock()
	defer m.mu.Unlock()
	m.gcLocked(now)
	m.ops[id] = clonePending(op)
	return clonePending(op), nil
}

func (m *Manager) Get(id string) (PendingWrite, bool) {
	now := time.Now().UTC()

	m.mu.Lock()
	defer m.mu.Unlock()
	m.gcLocked(now)

	op, ok := m.ops[id]
	if !ok {
		return PendingWrite{}, false
	}
	return clonePending(op), true
}

func (m *Manager) Delete(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.ops, id)
}

func (m *Manager) List() []PendingWrite {
	now := time.Now().UTC()
	m.mu.Lock()
	defer m.mu.Unlock()
	m.gcLocked(now)

	out := make([]PendingWrite, 0, len(m.ops))
	for _, op := range m.ops {
		out = append(out, clonePending(op))
	}
	return out
}

func (m *Manager) gcLocked(now time.Time) {
	for id, op := range m.ops {
		if now.After(op.ExpiresAt) {
			delete(m.ops, id)
		}
	}
}

func CountNonEmpty(values [][]any) int {
	count := 0
	for _, row := range values {
		for _, cell := range row {
			if !isEmpty(cell) {
				count++
			}
		}
	}
	return count
}

func ValuesEqual(a, b [][]any) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if len(a[i]) != len(b[i]) {
			return false
		}
		for j := range a[i] {
			if fmt.Sprint(a[i][j]) != fmt.Sprint(b[i][j]) {
				return false
			}
		}
	}
	return true
}

func isEmpty(v any) bool {
	if v == nil {
		return true
	}
	return fmt.Sprint(v) == ""
}

func newID() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate pending write id: %w", err)
	}
	return hex.EncodeToString(buf), nil
}

func clonePending(op PendingWrite) PendingWrite {
	cp := op
	cp.Values = cloneValues(op.Values)
	cp.BeforeValues = cloneValues(op.BeforeValues)
	return cp
}

func cloneValues(values [][]any) [][]any {
	out := make([][]any, len(values))
	for i := range values {
		out[i] = make([]any, len(values[i]))
		copy(out[i], values[i])
	}
	return out
}
