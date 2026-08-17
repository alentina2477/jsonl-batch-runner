package main

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestReadJobsSkipsBlankAndComment(t *testing.T) {
	input := "# header\n\n{\"id\":\"a\"}\n{\"id\":\"b\",\"args\":[\"-x\"]}\n"
	jobs, err := ReadJobs(strings.NewReader(input))
	if err != nil {
		t.Fatalf("ReadJobs: %v", err)
	}
	if len(jobs) != 2 {
		t.Fatalf("want 2 jobs, got %d", len(jobs))
	}
	if len(jobs[1].Args) != 1 || jobs[1].Args[0] != "-x" {
		t.Fatalf("args lost: %v", jobs[1].Args)
	}
}

func TestReadJobsAssignsDefaultID(t *testing.T) {
	jobs, err := ReadJobs(strings.NewReader("{\"args\":[]}\n"))
	if err != nil {
		t.Fatalf("ReadJobs: %v", err)
	}
	if jobs[0].ID != "line-1" {
		t.Fatalf("want line-1, got %q", jobs[0].ID)
	}
}

func TestReadJobsRejectsBadLine(t *testing.T) {
	_, err := ReadJobs(strings.NewReader("{\"id\":\"a\"}\nnot json\n"))
	if err == nil {
		t.Fatal("expected an error")
	}
	if !strings.Contains(err.Error(), "line 2") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestParseArgsFlagsAfterPath(t *testing.T) {
	opts, command, err := parseArgs([]string{"jobs.jsonl", "--concurrency", "4", "--timeout", "2s", "--", "sh", "run.sh"})
	if err != nil {
		t.Fatalf("parseArgs: %v", err)
	}
	if opts.path != "jobs.jsonl" || opts.concurrency != 4 || opts.timeout != 2*time.Second {
		t.Fatalf("unexpected options: %+v", opts)
	}
	if len(command) != 2 || command[0] != "sh" {
		t.Fatalf("unexpected command: %v", command)
	}
}

func TestParseArgsRequiresCommand(t *testing.T) {
	if _, _, err := parseArgs([]string{"jobs.jsonl"}); err == nil {
		t.Fatal("expected an error for a missing command")
	}
}

func TestRunnerPreservesOrder(t *testing.T) {
	jobs := []Job{{ID: "a"}, {ID: "b"}, {ID: "c"}}
	runner := Runner{Concurrency: 3, Timeout: 5 * time.Second, Command: []string{"sh", "-c", "echo run"}}
	results := runner.Run(context.Background(), jobs)
	want := []string{"a", "b", "c"}
	for i, id := range want {
		if results[i].ID != id {
			t.Fatalf("position %d: want %q, got %q", i, id, results[i].ID)
		}
		if results[i].ExitCode != 0 {
			t.Fatalf("job %q exited %d", id, results[i].ExitCode)
		}
	}
}

func TestRunnerReportsExitCode(t *testing.T) {
	runner := Runner{Concurrency: 1, Command: []string{"sh", "-c", "exit 3"}}
	results := runner.Run(context.Background(), []Job{{ID: "x"}})
	if results[0].ExitCode != 3 {
		t.Fatalf("want exit 3, got %d", results[0].ExitCode)
	}
}

func TestSummarize(t *testing.T) {
	ok, failed := Summarize([]Result{{ExitCode: 0}, {ExitCode: 1}, {ExitCode: -1}})
	if ok != 1 || failed != 2 {
		t.Fatalf("want 1/2, got %d/%d", ok, failed)
	}
}
