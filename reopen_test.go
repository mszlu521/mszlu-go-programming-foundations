package main

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestReopenRestoresPendingTask(t *testing.T) {
	list := newTaskList()
	first, err := list.add("first")
	if err != nil {
		t.Fatal(err)
	}
	second, err := list.add("second")
	if err != nil {
		t.Fatal(err)
	}
	if err := list.complete(first.id); err != nil {
		t.Fatal(err)
	}
	if err := list.reopen(first.id); err != nil {
		t.Fatal(err)
	}
	if got := list.pending(); len(got) != 2 || got[0].id != first.id || got[1].id != second.id {
		t.Fatalf("pending after reopen = %#v, want IDs %d and %d", got, first.id, second.id)
	}
	if got := list.snapshot(); len(got) != 2 || got[0].title != first.title || got[1].title != second.title {
		t.Fatalf("snapshot after reopen = %#v, want original tasks", got)
	}
	if index, ok := list.positions[first.id]; !ok || index != 0 {
		t.Fatalf("position after reopen = %d, present=%v; want index 0", index, ok)
	}
}

func TestReopenErrorsDoNotChangeState(t *testing.T) {
	list := newTaskList()
	pending, err := list.add("still open")
	if err != nil {
		t.Fatal(err)
	}
	completed, err := list.add("completed")
	if err != nil {
		t.Fatal(err)
	}
	if err := list.complete(completed.id); err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct {
		name string
		id   int
		want error
	}{
		{name: "invalid id", id: 0, want: ErrInvalidID},
		{name: "missing id", id: 99, want: ErrNotFound},
		{name: "not completed", id: pending.id, want: ErrNotCompleted},
	} {
		t.Run(test.name, func(t *testing.T) {
			before := list.snapshot()
			if err := list.reopen(test.id); !errors.Is(err, test.want) {
				t.Fatalf("reopen error = %v, want %v", err, test.want)
			}
			if got := list.snapshot(); !equalTasks(got, before) {
				t.Fatalf("failed reopen changed state: got %#v, want %#v", got, before)
			}
		})
	}
	if err := list.reopen(completed.id); err != nil {
		t.Fatal(err)
	}
	before := list.snapshot()
	if err := list.reopen(completed.id); !errors.Is(err, ErrNotCompleted) {
		t.Fatalf("repeat reopen error = %v, want %v", err, ErrNotCompleted)
	}
	if got := list.snapshot(); !equalTasks(got, before) {
		t.Fatalf("repeat reopen changed state: got %#v, want %#v", got, before)
	}
}

func TestCLIReopenErrorKeepsSessionUsable(t *testing.T) {
	var output, failures bytes.Buffer
	input := strings.NewReader("add review\ndone 1\nreopen 1\nreopen 1\nlist\nquit\n")
	if err := runCLI(input, &output, &failures); err != nil {
		t.Fatal(err)
	}
	want := "ADDED 1\nDONE 1\nREOPENED 1\n1\tOPEN\treview\nBYE\n"
	if output.String() != want {
		t.Fatalf("output = %q, want %q", output.String(), want)
	}
	if failures.String() != "ERROR task is not completed\n" {
		t.Fatalf("failures = %q, want repeated-reopen error", failures.String())
	}
}

func TestCLIReopenRejectsMalformedIDsAndContinues(t *testing.T) {
	var output, failures bytes.Buffer
	input := strings.NewReader("add review\ndone 1\nreopen\nreopen x\nreopen 1 extra\nlist\nquit\n")
	if err := runCLI(input, &output, &failures); err != nil {
		t.Fatal(err)
	}
	wantOutput := "ADDED 1\nDONE 1\n1\tDONE\treview\nBYE\n"
	if output.String() != wantOutput {
		t.Fatalf("output = %q, want %q", output.String(), wantOutput)
	}
	wantFailures := "ERROR task id must be a positive integer\n"
	wantFailures += "ERROR task id must be a positive integer\n"
	wantFailures += "ERROR task id must be a positive integer\n"
	if failures.String() != wantFailures {
		t.Fatalf("failures = %q, want %q", failures.String(), wantFailures)
	}
}

func equalTasks(left, right []task) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}

func TestCLIReopenOutputFailureStopsSession(t *testing.T) {
	broken := errors.New("test reopen output unavailable")
	input := &lineReader{lines: []string{"add first\n", "done 1\n", "reopen 1\n", "unknown\n"}}
	output := &failAfterWriter{remaining: 2, err: broken}
	var failures bytes.Buffer
	if err := runCLI(input, output, &failures); !errors.Is(err, broken) {
		t.Fatalf("error = %v, want output failure", err)
	}
	if input.reads != 3 || output.String() != "ADDED 1\nDONE 1\n" || failures.Len() != 0 {
		t.Fatalf("reads = %d, output = %q, failures = %q", input.reads, output.String(), failures.String())
	}
}
