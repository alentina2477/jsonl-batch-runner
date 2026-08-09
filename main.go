package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type options struct {
	path        string
	concurrency int
	timeout     time.Duration
	failFast    bool
}

type outputRecord struct {
	ID       string `json:"id"`
	ExitCode int    `json:"exit_code"`
	Output   string `json:"output,omitempty"`
	Error    string `json:"error,omitempty"`
}

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "batchrun:", err)
		os.Exit(1)
	}
}

func parseArgs(argv []string) (options, []string, error) {
	opts := options{concurrency: 1}
	head := argv
	var command []string
	for i, arg := range argv {
		if arg == "--" {
			head = argv[:i]
			command = argv[i+1:]
			break
		}
	}
	var positional []string
	for i := 0; i < len(head); i++ {
		arg := head[i]
		switch {
		case arg == "--concurrency":
			i++
			if i >= len(head) {
				return opts, nil, errors.New("--concurrency needs a value")
			}
			n, err := strconv.Atoi(head[i])
			if err != nil || n < 1 {
				return opts, nil, errors.New("--concurrency must be a positive integer")
			}
			opts.concurrency = n
		case strings.HasPrefix(arg, "--concurrency="):
			n, err := strconv.Atoi(strings.TrimPrefix(arg, "--concurrency="))
			if err != nil || n < 1 {
				return opts, nil, errors.New("--concurrency must be a positive integer")
			}
			opts.concurrency = n
		case arg == "--timeout":
			i++
			if i >= len(head) {
				return opts, nil, errors.New("--timeout needs a value")
			}
			d, err := time.ParseDuration(head[i])
			if err != nil {
				return opts, nil, fmt.Errorf("bad --timeout: %w", err)
			}
			opts.timeout = d
		case arg == "--fail-fast":
			opts.failFast = true
		case strings.HasPrefix(arg, "-"):
			return opts, nil, fmt.Errorf("unknown flag %q", arg)
		default:
			positional = append(positional, arg)
		}
	}
	if len(positional) != 1 {
		return opts, nil, errors.New("usage: batchrun jobs.jsonl [--concurrency N] [--timeout D] [--fail-fast] -- command")
	}
	if len(command) == 0 {
		return opts, nil, errors.New("missing command after --")
	}
	opts.path = positional[0]
	return opts, command, nil
}

func run(argv []string, stdout, stderr io.Writer) error {
	opts, command, err := parseArgs(argv)
	if err != nil {
		return err
	}
	file, err := os.Open(opts.path)
	if err != nil {
		return err
	}
	defer file.Close()
	jobs, err := ReadJobs(file)
	if err != nil {
		return err
	}
	if len(jobs) == 0 {
		return ErrEmptyBatch
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	runner := Runner{
		Concurrency: opts.concurrency,
		Timeout:     opts.timeout,
		Command:     command,
		FailFast:    opts.failFast,
	}
	results := runner.Run(ctx, jobs)
	enc := json.NewEncoder(stdout)
	for _, res := range results {
		rec := outputRecord{ID: res.ID, ExitCode: res.ExitCode, Output: res.Output}
		if res.Err != nil {
			rec.Error = res.Err.Error()
		}
		if err := enc.Encode(rec); err != nil {
			return err
		}
	}
	ok, failed := Summarize(results)
	fmt.Fprintf(stderr, "batchrun: %d ok, %d failed\n", ok, failed)
	if failed > 0 {
		return fmt.Errorf("%d of %d jobs failed", failed, len(results))
	}
	return nil
}
