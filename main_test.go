package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
)

func TestAddNormalizesAndAssignsIDs(t *testing.T) {
	list := newTaskList()
	first, err := list.add("  阅读 Go 文档  ")
	if err != nil || first.id != 1 || first.title != "阅读 Go 文档" {
		t.Fatalf("first task = %#v, error = %v", first, err)
	}
	second, err := list.add("write tests")
	if err != nil || second.id != 2 {
		t.Fatalf("second task = %#v, error = %v", second, err)
	}
	if got := list.positions[second.id]; got != 1 {
		t.Fatalf("position for task %d = %d, want 1", second.id, got)
	}
}

func TestInvalidAddDoesNotChangeStateOrConsumeID(t *testing.T) {
	list := newTaskList()
	for _, test := range []struct {
		name  string
		title string
		want  error
	}{
		{name: "empty", title: " \t", want: ErrEmptyTitle},
		{name: "too long in runes", title: strings.Repeat("界", maxTitleRunes+1), want: ErrTitleLong},
		{name: "control", title: "line\nbreak", want: ErrControl},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := list.add(test.title); !errors.Is(err, test.want) {
				t.Fatalf("add error = %v, want %v", err, test.want)
			}
			if got := list.snapshot(); len(got) != 0 {
				t.Fatalf("failed add changed state: %#v", got)
			}
			if len(list.positions) != 0 {
				t.Fatalf("failed add changed position index: %#v", list.positions)
			}
		})
	}
	created, err := list.add("valid")
	if err != nil || created.id != 1 {
		t.Fatalf("first successful task = %#v, error = %v", created, err)
	}
}

func TestRuneLimitAndTaskCapacity(t *testing.T) {
	list := newTaskList()
	if _, err := list.add(strings.Repeat("界", maxTitleRunes)); err != nil {
		t.Fatalf("title at rune limit: %v", err)
	}
	for len(list.items) < maxTasks {
		if _, err := list.add("task"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := list.add("overflow"); !errors.Is(err, ErrTaskLimit) {
		t.Fatalf("capacity error = %v", err)
	}
}

func TestCompleteStateAndErrors(t *testing.T) {
	list := newTaskList()
	if err := list.complete(0); !errors.Is(err, ErrInvalidID) {
		t.Fatalf("zero ID error = %v", err)
	}
	if err := list.complete(1); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown ID error = %v", err)
	}
	created, err := list.add("task")
	if err != nil {
		t.Fatal(err)
	}
	if err := list.complete(created.id); err != nil {
		t.Fatal(err)
	}
	if !list.snapshot()[0].completed {
		t.Fatal("task was not completed")
	}
	if err := list.complete(created.id); !errors.Is(err, ErrCompleted) {
		t.Fatalf("repeat completion error = %v", err)
	}
}

func TestSnapshotDoesNotExposeBackingArray(t *testing.T) {
	list := newTaskList()
	if _, err := list.add("original"); err != nil {
		t.Fatal(err)
	}
	snapshot := list.snapshot()
	snapshot[0].title = "changed"
	if got := list.snapshot()[0].title; got != "original" {
		t.Fatalf("snapshot mutation changed list title to %q", got)
	}
	if _, err := list.add("second"); err != nil {
		t.Fatal(err)
	}
	if len(snapshot) != 1 {
		t.Fatal("snapshot length changed after append")
	}
}

func TestPendingPreservesOrderAndDoesNotExposeListState(t *testing.T) {
	list := newTaskList()
	for _, title := range []string{"first", "second", "third"} {
		if _, err := list.add(title); err != nil {
			t.Fatal(err)
		}
	}
	if err := list.complete(2); err != nil {
		t.Fatal(err)
	}
	got := list.pending()
	if len(got) != 2 || got[0].id != 1 || got[1].id != 3 {
		t.Fatalf("pending tasks = %#v, want IDs 1 and 3 in creation order", got)
	}
	got[0].title = "changed"
	if list.snapshot()[0].title != "first" {
		t.Fatal("pending result exposed the task list backing state")
	}
	if empty := newTaskList().pending(); len(empty) != 0 {
		t.Fatalf("empty pending result = %#v, want empty", empty)
	}
}

func TestCLICompleteSession(t *testing.T) {
	var output, failures bytes.Buffer
	input := strings.NewReader("add 学习 Go\nlist\ndone 1\nlist\nquit\nadd ignored\n")
	if err := runCLI(input, &output, &failures); err != nil {
		t.Fatal(err)
	}
	want := "ADDED 1\n1\tOPEN\t学习 Go\nDONE 1\n1\tDONE\t学习 Go\nBYE\n"
	if output.String() != want || failures.Len() != 0 {
		t.Fatalf("output = %q, failures = %q", output.String(), failures.String())
	}
}

func TestCLIErrorsLeaveTaskListUsable(t *testing.T) {
	var output, failures bytes.Buffer
	input := strings.NewReader("add first\nadd \nadd " + strings.Repeat("界", maxTitleRunes+1) + "\ndone x\nlist extra\nunknown\nlist\n")
	if err := runCLI(input, &output, &failures); err != nil {
		t.Fatal(err)
	}
	if strings.Count(failures.String(), "ERROR ") != 5 {
		t.Fatalf("expected five input errors, got %q", failures.String())
	}
	if !strings.HasSuffix(output.String(), "1\tOPEN\tfirst\n") || strings.Count(output.String(), "ADDED ") != 1 {
		t.Fatalf("unexpected success output after invalid input: %q", output.String())
	}
}

func TestCLIEndOfInputAndLineLimit(t *testing.T) {
	var output, failures bytes.Buffer
	if err := runCLI(strings.NewReader(""), &output, &failures); err != nil {
		t.Fatal(err)
	}
	if output.Len() != 0 || failures.Len() != 0 {
		t.Fatalf("EOF output=%q failures=%q", output.String(), failures.String())
	}
	tooLong := strings.Repeat("x", 4097)
	if err := runCLI(strings.NewReader(tooLong), &output, &failures); err == nil {
		t.Fatal("oversized input line must return scanner error")
	}
}

func TestCLIPendingShowsOnlyOpenTasks(t *testing.T) {
	var output, failures bytes.Buffer
	input := strings.NewReader("add first\nadd second\ndone 1\npending\npending extra\n")
	if err := runCLI(input, &output, &failures); err != nil {
		t.Fatal(err)
	}
	want := "ADDED 1\nADDED 2\nDONE 1\n2\tOPEN\tsecond\n"
	if output.String() != want || failures.String() != "ERROR pending accepts no argument\n" {
		t.Fatalf("output = %q, failures = %q", output.String(), failures.String())
	}
}

func TestTaskLimitDoesNotPreventCompletion(t *testing.T) {
	list := newTaskList()
	for i := 0; i < maxTasks; i++ {
		if _, err := list.add(fmt.Sprintf("task %d", i)); err != nil {
			t.Fatal(err)
		}
	}
	if err := list.complete(1); err != nil {
		t.Fatalf("completion at capacity: %v", err)
	}
}

type failAfterWriter struct {
	remaining int
	err       error
	bytes.Buffer
}

func (writer *failAfterWriter) Write(data []byte) (int, error) {
	if writer.remaining == 0 {
		return 0, writer.err
	}
	writer.remaining--
	return writer.Buffer.Write(data)
}

// Each Read supplies one line, so a stopped CLI cannot hide further processing
// behind Scanner's normal read-ahead buffer.
type lineReader struct {
	lines []string
	reads int
}

func (reader *lineReader) Read(data []byte) (int, error) {
	if len(reader.lines) == 0 {
		return 0, io.EOF
	}
	n := copy(data, reader.lines[0])
	reader.lines[0] = reader.lines[0][n:]
	if reader.lines[0] == "" {
		reader.lines = reader.lines[1:]
	}
	reader.reads++
	return n, nil
}

func TestCLIOutputFailureStopsSession(t *testing.T) {
	broken := errors.New("test output unavailable")
	for _, test := range []struct {
		name      string
		lines     []string
		successes int
	}{
		{"add", []string{"add first\n", "unknown\n"}, 0},
		{"done", []string{"add first\n", "done 1\n", "unknown\n"}, 1},
		{"list empty", []string{"list\n", "unknown\n"}, 0},
		{"list row", []string{"add first\n", "list\n", "unknown\n"}, 1},
		{"pending", []string{"add first\n", "pending\n", "unknown\n"}, 1},
		{"quit", []string{"quit\n", "unknown\n"}, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			input := &lineReader{lines: append([]string(nil), test.lines...)}
			output := &failAfterWriter{remaining: test.successes, err: broken}
			var failures bytes.Buffer
			if err := runCLI(input, output, &failures); !errors.Is(err, broken) {
				t.Fatalf("error = %v, want output failure", err)
			}
			if input.reads != len(test.lines)-1 || failures.Len() != 0 {
				t.Fatalf("reads = %d, failures = %q; must stop before next command", input.reads, failures.String())
			}
		})
	}
}

func TestCLIErrorStreamFailureStopsSession(t *testing.T) {
	broken := errors.New("test error stream unavailable")
	input := &lineReader{lines: []string{"unknown\n", "add ignored\n"}}
	var output bytes.Buffer
	failures := &failAfterWriter{err: broken}
	if err := runCLI(input, &output, failures); !errors.Is(err, broken) {
		t.Fatalf("error = %v, want error stream failure", err)
	}
	if input.reads != 1 || output.Len() != 0 {
		t.Fatalf("reads = %d, output = %q; must stop after error stream failure", input.reads, output.String())
	}
}

type failingReader struct{ err error }

func (reader failingReader) Read([]byte) (int, error) { return 0, reader.err }

func TestCLIReadFailurePreservesEarlierOutput(t *testing.T) {
	broken := errors.New("test input unavailable")
	input := io.MultiReader(strings.NewReader("add first\n"), failingReader{err: broken})
	var output, failures bytes.Buffer
	if err := runCLI(input, &output, &failures); !errors.Is(err, broken) {
		t.Fatalf("error = %v, want input failure", err)
	}
	if output.String() != "ADDED 1\n" || failures.Len() != 0 {
		t.Fatalf("output = %q, failures = %q", output.String(), failures.String())
	}
}
