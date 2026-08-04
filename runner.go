package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"time"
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

// Runner executes jobs with a bounded worker pool.
type Runner struct {
	Concurrency int
	Timeout     time.Duration
	Command     []string
	FailFast    bool
}

// Run keeps result order stable while jobs finish out of order.
func (r Runner) Run(ctx context.Context, jobs []Job) []Result {
	workers := r.Concurrency
	if workers < 1 {
		workers = 1
	}
	results := make([]Result, len(jobs))
	queue := make(chan int)
	var wg sync.WaitGroup
	var stopped atomic.Bool

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range queue {
				res := r.runOne(ctx, jobs[idx])
				results[idx] = res
				if r.FailFast && res.ExitCode != 0 {
					stopped.Store(true)
				}
			}
		}()
	}

	for i := range jobs {
		if r.FailFast && stopped.Load() {
			results[i] = Result{ID: jobs[i].ID, ExitCode: -1, Err: ErrSkipped}
			continue
		}
		queue <- i
	}
	close(queue)
	wg.Wait()
	return results
}

func (r Runner) runOne(parent context.Context, job Job) Result {
	ctx := parent
	var cancel context.CancelFunc
	if r.Timeout > 0 {
		ctx, cancel = context.WithTimeout(parent, r.Timeout)
		defer cancel()
	}
	argv := r.Command
	if job.Command != "" {
		argv = strings.Fields(job.Command)
	}
	if len(argv) == 0 {
		return Result{ID: job.ID, ExitCode: -1, Err: errors.New("no command given")}
	}
	argv = append(append([]string{}, argv...), job.Args...)
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	if len(job.Env) > 0 {
		env := os.Environ()
		for key, value := range job.Env {
			env = append(env, key+"="+value)
		}
		cmd.Env = env
	}
	out, err := cmd.CombinedOutput()
	res := Result{ID: job.ID, Output: string(out)}
	if err != nil {
		res.Err = err
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			res.ExitCode = exitErr.ExitCode()
		} else {
			res.ExitCode = -1
		}
	}
	return res
}

// Summarize counts successful and failed results.
func Summarize(results []Result) (ok, failed int) {
	for _, res := range results {
		if res.ExitCode == 0 {
			ok++
			continue
		}
		failed++
	}
	return ok, failed
}
