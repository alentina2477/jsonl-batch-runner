package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

// Job is one JSONL record describing a unit of work.
type Job struct {
	ID      string            `json:"id"`
	Command string            `json:"command"`
	Args    []string          `json:"args"`
	Env     map[string]string `json:"env"`
}

// Result is the outcome of a single job.
type Result struct {
	ID       string
	ExitCode int
	Output   string
	Err      error
}

var (
	ErrEmptyBatch = errors.New("batch contains no jobs")
	ErrSkipped    = errors.New("skipped after earlier failure")
)

// ReadJobs decodes one job per line, ignoring blanks and # comments.
func ReadJobs(r io.Reader) ([]Job, error) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	jobs := make([]Job, 0, 16)
	line := 0
	for scanner.Scan() {
		line++
		text := strings.TrimSpace(scanner.Text())
		if text == "" || strings.HasPrefix(text, "#") {
			continue
		}
		var job Job
		if err := json.Unmarshal([]byte(text), &job); err != nil {
			return nil, fmt.Errorf("line %d: %w", line, err)
		}
		if job.ID == "" {
			job.ID = fmt.Sprintf("line-%d", line)
		}
		jobs = append(jobs, job)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("scan: %w", err)
	}
	return jobs, nil
}
