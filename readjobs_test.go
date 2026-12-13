package main

import (
	"strings"
	"testing"
)

func TestReadJobsSkipsComments(t *testing.T) {
	input := "# first\n{\"id\":\"a\"}\n\n{\"id\":\"b\"}\n"
	jobs, err := ReadJobs(strings.NewReader(input))
	if err != nil {
		t.Fatalf("ReadJobs: %v", err)
	}
	if len(jobs) != 2 {
		t.Fatalf("want 2 jobs, got %d", len(jobs))
	}
	if jobs[0].ID != "a" || jobs[1].ID != "b" {
		t.Fatalf("unexpected ids: %q %q", jobs[0].ID, jobs[1].ID)
	}
}
