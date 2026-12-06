package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

type stage0Handoff struct {
	SchemaVersion int `json:"schemaVersion"`
	Producer      struct {
		Course   string `json:"course"`
		Artifact string `json:"artifact"`
		Format   string `json:"format"`
	} `json:"producer"`
	Consumer struct {
		Course  string `json:"course"`
		Fixture string `json:"fixture"`
	} `json:"consumer"`
	TaskContract struct {
		ID                        string `json:"id"`
		TitleMaxUnicodeCodePoints int    `json:"titleMaxUnicodeCodePoints"`
		StateField                string `json:"stateField"`
		StateType                 string `json:"stateType"`
	} `json:"taskContract"`
	Tasks []stage0Task `json:"tasks"`
}

type stage0Task struct {
	ID    int    `json:"id"`
	Title string `json:"title"`
	Done  bool   `json:"done"`
}

func readStage0Handoff(t *testing.T, filename string) stage0Handoff {
	t.Helper()
	raw, err := os.ReadFile(filename)
	if err != nil {
		t.Fatal(err)
	}
	var handoff stage0Handoff
	if err := json.Unmarshal(raw, &handoff); err != nil {
		t.Fatal(err)
	}
	return handoff
}

func assertStage0Handoff(t *testing.T, handoff stage0Handoff) {
	t.Helper()
	if handoff.SchemaVersion != 1 || handoff.Producer.Course != "go-language-foundations" ||
		handoff.Producer.Artifact != "study-task-list" || handoff.Producer.Format != "json" {
		t.Fatalf("unexpected producer contract: %+v", handoff.Producer)
	}
	if handoff.Consumer.Course != "go-http-service-basics" || handoff.Consumer.Fixture != "fixtures/stage0-handoff.v1.json" {
		t.Fatalf("unexpected consumer contract: %+v", handoff.Consumer)
	}
	if handoff.TaskContract.ID != "positive unique integer" || handoff.TaskContract.TitleMaxUnicodeCodePoints != maxTitleRunes ||
		handoff.TaskContract.StateField != "done" || handoff.TaskContract.StateType != "boolean" {
		t.Fatalf("task contract drifted: %+v", handoff.TaskContract)
	}
	seen := make(map[int]struct{}, len(handoff.Tasks))
	for _, item := range handoff.Tasks {
		if item.ID < 1 || item.Title == "" || utf8.RuneCountInString(item.Title) > maxTitleRunes ||
			strings.IndexFunc(item.Title, func(r rune) bool { return r < 0x20 || r == 0x7f }) >= 0 {
			t.Fatalf("invalid handoff task: %+v", item)
		}
		if _, ok := seen[item.ID]; ok {
			t.Fatalf("duplicate handoff id: %d", item.ID)
		}
		seen[item.ID] = struct{}{}
	}
}

func TestStage0HandoffContract(t *testing.T) {
	assertStage0Handoff(t, readStage0Handoff(t, "stage0-handoff.v1.json"))
}

func TestCLIExportsCurrentTaskStateWithoutReplacingTheFixture(t *testing.T) {
	fixtureBefore, err := os.ReadFile("stage0-handoff.v1.json")
	if err != nil {
		t.Fatal(err)
	}
	outputPath := filepath.Join(t.TempDir(), "stage0-handoff-learner.v1.json")
	var output, failures bytes.Buffer
	input := strings.NewReader("add 复习 HTTP 状态码\ndone 1\nadd 检查任务完成状态\nhandoff " + outputPath + "\nquit\n")
	if err := runCLI(input, &output, &failures); err != nil {
		t.Fatal(err)
	}
	if output.String() != "ADDED 1\nDONE 1\nADDED 2\nEXPORTED\nBYE\n" || failures.Len() != 0 {
		t.Fatalf("output=%q failures=%q", output.String(), failures.String())
	}
	handoff := readStage0Handoff(t, outputPath)
	assertStage0Handoff(t, handoff)
	if len(handoff.Tasks) != 2 || handoff.Tasks[0] != (stage0Task{ID: 1, Title: "复习 HTTP 状态码", Done: true}) ||
		handoff.Tasks[1] != (stage0Task{ID: 2, Title: "检查任务完成状态", Done: false}) {
		t.Fatalf("exported tasks=%+v", handoff.Tasks)
	}

	originalHandoff, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	var collisionOutput, collisionFailures bytes.Buffer
	collisionInput := strings.NewReader("handoff " + outputPath + "\nlist\nquit\n")
	if err := runCLI(collisionInput, &collisionOutput, &collisionFailures); err != nil {
		t.Fatal(err)
	}
	if collisionFailures.String() != "ERROR handoff output already exists; choose a new path\n" ||
		collisionOutput.String() != "EMPTY\nBYE\n" {
		t.Fatalf("collision output=%q failures=%q", collisionOutput.String(), collisionFailures.String())
	}
	afterCollision, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(afterCollision, originalHandoff) {
		t.Fatal("existing learner handoff changed after rejected export")
	}
	fixtureAfter, err := os.ReadFile("stage0-handoff.v1.json")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(fixtureAfter, fixtureBefore) {
		t.Fatal("course fixture changed after learner export")
	}
}
