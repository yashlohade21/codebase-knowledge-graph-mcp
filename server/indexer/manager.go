package indexer

import (
	"context"
	"database/sql"
	"fmt"
	"sync"
	"time"
)

// JobState represents the current state of an indexing job
type JobState string

const (
	JobIdle    JobState = "idle"
	JobRunning JobState = "running"
	JobDone    JobState = "done"
	JobFailed  JobState = "failed"
)

// Status holds the current indexer job status
type Status struct {
	State     JobState `json:"state"`
	Output    []string `json:"output"`
	StartedAt string   `json:"started_at,omitempty"`
	EndedAt   string   `json:"ended_at,omitempty"`
	Error     string   `json:"error,omitempty"`
}

// Manager manages indexer job execution
type Manager struct {
	db *sql.DB

	mu      sync.Mutex
	state   JobState
	output  []string
	started string
	ended   string
	lastErr string
	cancel  context.CancelFunc
}

const maxOutputLines = 200

// NewManager creates a new indexer manager
func NewManager(db *sql.DB) *Manager {
	return &Manager{
		db:    db,
		state: JobIdle,
	}
}

// StartJob runs the indexer in a goroutine
func (m *Manager) StartJob(path string, languages []string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.state == JobRunning {
		return fmt.Errorf("indexing already in progress")
	}

	ctx, cancel := context.WithCancel(context.Background())

	m.state = JobRunning
	m.output = []string{}
	m.started = time.Now().UTC().Format(time.RFC3339)
	m.ended = ""
	m.lastErr = ""
	m.cancel = cancel

	go func() {
		err := IndexDirectory(ctx, m.db, path, languages, m.addOutput)

		m.mu.Lock()
		m.ended = time.Now().UTC().Format(time.RFC3339)
		if err != nil {
			m.state = JobFailed
			m.lastErr = err.Error()
		} else {
			m.state = JobDone
		}
		m.cancel = nil
		m.mu.Unlock()
	}()

	return nil
}

func (m *Manager) addOutput(line string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.output) >= maxOutputLines {
		m.output = m.output[1:]
	}
	m.output = append(m.output, line)
}

// GetStatus returns the current job status
func (m *Manager) GetStatus() Status {
	m.mu.Lock()
	defer m.mu.Unlock()

	out := make([]string, len(m.output))
	copy(out, m.output)

	return Status{
		State:     m.state,
		Output:    out,
		StartedAt: m.started,
		EndedAt:   m.ended,
		Error:     m.lastErr,
	}
}

// CancelJob stops the running indexer
func (m *Manager) CancelJob() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.state != JobRunning || m.cancel == nil {
		return fmt.Errorf("no running job to cancel")
	}

	m.cancel()
	return nil
}
