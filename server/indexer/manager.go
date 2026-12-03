package indexer

import (
	"bufio"
	"fmt"
	"os/exec"
	"strings"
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

// Manager manages indexer child process execution
type Manager struct {
	dbURL      string
	indexerBin string

	mu      sync.Mutex
	state   JobState
	output  []string
	started string
	ended   string
	lastErr string
	cmd     *exec.Cmd
	cancel  func()
}

const maxOutputLines = 200

// NewManager creates a new indexer manager
func NewManager(dbURL string) *Manager {
	// Try to find the indexer binary
	bin := "codegraph-indexer"
	if path, err := exec.LookPath("codegraph-indexer"); err == nil {
		bin = path
	}
	return &Manager{
		dbURL:      dbURL,
		indexerBin: bin,
		state:      JobIdle,
	}
}

// StartJob spawns the indexer binary as a child process
func (m *Manager) StartJob(path string, languages []string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.state == JobRunning {
		return fmt.Errorf("indexing already in progress")
	}

	// Validate path
	if !strings.HasPrefix(path, "/") {
		return fmt.Errorf("path must be absolute")
	}

	args := []string{
		"--path", path,
		"--db-url", m.dbURL,
	}
	if len(languages) > 0 {
		args = append(args, "--languages", strings.Join(languages, ","))
	}

	cmd := exec.Command(m.indexerBin, args...)
	// Merge stdout and stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("stdout pipe: %w", err)
	}
	cmd.Stderr = cmd.Stdout

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start indexer: %w", err)
	}

	m.cmd = cmd
	m.state = JobRunning
	m.output = []string{}
	m.started = time.Now().UTC().Format(time.RFC3339)
	m.ended = ""
	m.lastErr = ""
	m.cancel = func() {
		_ = cmd.Process.Kill()
	}

	// Read output in background
	go func() {
		scanner := bufio.NewScanner(stdout)
		for scanner.Scan() {
			line := scanner.Text()
			m.mu.Lock()
			if len(m.output) >= maxOutputLines {
				m.output = m.output[1:]
			}
			m.output = append(m.output, line)
			m.mu.Unlock()
		}

		err := cmd.Wait()
		m.mu.Lock()
		m.ended = time.Now().UTC().Format(time.RFC3339)
		if err != nil {
			m.state = JobFailed
			m.lastErr = err.Error()
		} else {
			m.state = JobDone
		}
		m.cmd = nil
		m.cancel = nil
		m.mu.Unlock()
	}()

	return nil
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

// CancelJob kills the running indexer process
func (m *Manager) CancelJob() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.state != JobRunning || m.cancel == nil {
		return fmt.Errorf("no running job to cancel")
	}

	m.cancel()
	return nil
}
