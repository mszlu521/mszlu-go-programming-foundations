package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const maxTasks = 100
const maxTitleRunes = 80

var (
	ErrEmptyTitle   = errors.New("title is empty")
	ErrTitleLong    = errors.New("title is too long")
	ErrControl      = errors.New("title contains a control character")
	ErrTaskLimit    = errors.New("task limit reached")
	ErrInvalidID    = errors.New("task id must be a positive integer")
	ErrNotFound     = errors.New("task not found")
	ErrCompleted    = errors.New("task is already completed")
	ErrNotCompleted = errors.New("task is not completed")
)

type task struct {
	id        int
	title     string
	completed bool
}

type taskList struct {
	items     []task
	positions map[int]int
	nextID    int
}

type taskHandoffPayload struct {
	SchemaVersion int                 `json:"schemaVersion"`
	Producer      taskHandoffProducer `json:"producer"`
	Consumer      taskHandoffConsumer `json:"consumer"`
	TaskContract  taskHandoffContract `json:"taskContract"`
	Tasks         []taskHandoffItem   `json:"tasks"`
}

type taskHandoffProducer struct {
	Course   string `json:"course"`
	Artifact string `json:"artifact"`
	Format   string `json:"format"`
}

type taskHandoffConsumer struct {
	Course  string `json:"course"`
	Fixture string `json:"fixture"`
}

type taskHandoffContract struct {
	ID                        string `json:"id"`
	TitleMaxUnicodeCodePoints int    `json:"titleMaxUnicodeCodePoints"`
	StateField                string `json:"stateField"`
	StateType                 string `json:"stateType"`
}

type taskHandoffItem struct {
	ID    int    `json:"id"`
	Title string `json:"title"`
	Done  bool   `json:"done"`
}

func newTaskList() *taskList {
	return &taskList{items: []task{}, positions: make(map[int]int), nextID: 1}
}

func (list *taskList) add(title string) (task, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return task{}, ErrEmptyTitle
	}
	if utf8.RuneCountInString(title) > maxTitleRunes {
		return task{}, ErrTitleLong
	}
	for _, r := range title {
		if unicode.IsControl(r) {
			return task{}, ErrControl
		}
	}
	if len(list.items) >= maxTasks {
		return task{}, ErrTaskLimit
	}
	created := task{id: list.nextID, title: title}
	list.items = append(list.items, created)
	list.positions[created.id] = len(list.items) - 1
	list.nextID++
	return created, nil
}

func (list *taskList) complete(id int) error {
	if id < 1 {
		return ErrInvalidID
	}
	index, ok := list.positions[id]
	if !ok {
		return ErrNotFound
	}
	if list.items[index].completed {
		return ErrCompleted
	}
	list.items[index].completed = true
	return nil
}

func (list *taskList) reopen(id int) error {
	if id < 1 {
		return ErrInvalidID
	}
	index, ok := list.positions[id]
	if !ok {
		return ErrNotFound
	}
	if !list.items[index].completed {
		return ErrNotCompleted
	}
	list.items[index].completed = false
	return nil
}

func (list *taskList) snapshot() []task {
	return append([]task(nil), list.items...)
}

func (list *taskList) pending() []task {
	items := make([]task, 0, len(list.items))
	for _, item := range list.items {
		if !item.completed {
			items = append(items, item)
		}
	}
	return items
}

func writeTaskHandoff(path string, tasks []task) error {
	items := make([]taskHandoffItem, 0, len(tasks))
	for _, item := range tasks {
		items = append(items, taskHandoffItem{ID: item.id, Title: item.title, Done: item.completed})
	}
	payload := taskHandoffPayload{
		SchemaVersion: 1,
		Producer:      taskHandoffProducer{Course: "go-language-foundations", Artifact: "study-task-list", Format: "json"},
		Consumer:      taskHandoffConsumer{Course: "go-http-service-basics", Fixture: "fixtures/stage0-handoff.v1.json"},
		TaskContract:  taskHandoffContract{ID: "positive unique integer", TitleMaxUnicodeCodePoints: maxTitleRunes, StateField: "done", StateType: "boolean"},
		Tasks:         items,
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := file.Write(data); err != nil {
		_ = file.Close()
		_ = os.Remove(path)
		return err
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(path)
		return err
	}
	return nil
}

func splitCommand(line string) (command string, argument string, hasArgument bool) {
	line = strings.TrimSpace(line)
	command, argument, hasArgument = strings.Cut(line, " ")
	return command, strings.TrimSpace(argument), hasArgument
}

func runCLI(input io.Reader, output, failures io.Writer) error {
	list := newTaskList()
	scanner := bufio.NewScanner(input)
	scanner.Buffer(make([]byte, 256), 4096)
	for scanner.Scan() {
		command, argument, hasArgument := splitCommand(scanner.Text())
		if command == "" {
			continue
		}
		var err error
		switch command {
		case "add":
			if !hasArgument {
				err = ErrEmptyTitle
				break
			}
			var created task
			created, err = list.add(argument)
			if err == nil {
				if _, writeErr := fmt.Fprintf(output, "ADDED %d\n", created.id); writeErr != nil {
					return writeErr
				}
			}
		case "list":
			if argument != "" {
				err = fmt.Errorf("list accepts no argument")
			} else if err = writeTasks(output, list.snapshot()); err != nil {
				return err
			}
		case "pending":
			if argument != "" {
				err = fmt.Errorf("pending accepts no argument")
			} else if err = writeTasks(output, list.pending()); err != nil {
				return err
			}
		case "handoff":
			if argument == "" {
				err = fmt.Errorf("handoff requires a new output path")
			} else if err = writeTaskHandoff(argument, list.snapshot()); err != nil {
				if errors.Is(err, os.ErrExist) {
					err = fmt.Errorf("handoff output already exists; choose a new path")
				} else {
					return fmt.Errorf("handoff export failed: %w", err)
				}
			} else if _, err = fmt.Fprintln(output, "EXPORTED"); err != nil {
				return err
			}
		case "reopen":
			id, parseErr := strconv.Atoi(argument)
			if !hasArgument || parseErr != nil || strings.ContainsAny(argument, " \t") {
				err = ErrInvalidID
			} else {
				err = list.reopen(id)
			}
			if err == nil {
				if _, writeErr := fmt.Fprintf(output, "REOPENED %d\n", id); writeErr != nil {
					return writeErr
				}
			}
		case "done":
			id, parseErr := strconv.Atoi(argument)
			if !hasArgument || parseErr != nil || strings.ContainsAny(argument, " \t") {
				err = ErrInvalidID
			} else {
				err = list.complete(id)
			}
			if err == nil {
				if _, writeErr := fmt.Fprintf(output, "DONE %d\n", id); writeErr != nil {
					return writeErr
				}
			}
		case "quit":
			if argument != "" {
				err = fmt.Errorf("quit accepts no argument")
			} else {
				_, err = fmt.Fprintln(output, "BYE")
				return err
			}
		default:
			err = fmt.Errorf("unknown command %q", command)
		}
		if err != nil {
			if _, writeErr := fmt.Fprintf(failures, "ERROR %v\n", err); writeErr != nil {
				return writeErr
			}
		}
	}
	return scanner.Err()
}

func writeTasks(output io.Writer, items []task) error {
	if len(items) == 0 {
		_, err := fmt.Fprintln(output, "EMPTY")
		return err
	}
	for _, item := range items {
		state := "OPEN"
		if item.completed {
			state = "DONE"
		}
		if _, err := fmt.Fprintf(output, "%d\t%s\t%s\n", item.id, state, item.title); err != nil {
			return err
		}
	}
	return nil
}

func main() {
	if err := runCLI(os.Stdin, os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "FATAL", err)
		os.Exit(1)
	}
}
