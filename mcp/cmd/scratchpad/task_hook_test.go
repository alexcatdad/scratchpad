package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alexcatdad/scratchpad/mcp/internal/localcapture"
)

type fakeWork struct {
	projects string
	writes   []map[string]any
	fail     bool
}

func (f *fakeWork) OnlineRequest(_ context.Context, r localcapture.OnlineRequest) (localcapture.OnlineResponse, error) {
	if r.Method == "GET" && r.Path == "/projects" {
		return localcapture.OnlineResponse{Body: json.RawMessage(f.projects)}, nil
	}
	if r.Method != "POST" || r.Path != "/work" {
		return localcapture.OnlineResponse{}, errTaskSync
	}
	var edit map[string]any
	if err := json.Unmarshal(r.Body, &edit); err != nil {
		return localcapture.OnlineResponse{}, err
	}
	f.writes = append(f.writes, edit)
	if f.fail {
		return localcapture.OnlineResponse{ErrorCode: "CONFLICT"}, nil
	}
	id, _ := edit["id"].(string)
	if id == "" {
		id = fmt.Sprintf("work_%d", len(f.writes))
	}
	version, _ := edit["expectedVersion"].(float64)
	body, _ := json.Marshal(map[string]any{"id": id, "version": version + 1, "status": edit["status"]})
	return localcapture.OnlineResponse{Body: body}, nil
}
func TestTaskHook(t *testing.T) {
	ctx := t.Context()
	f := &fakeWork{projects: `{"projects":[{"id":"proj","sources":[{"kind":"git_remote","identity":"example.org/team/project"}],"settings":{"agentEvents":true}},{"id":"private","sources":[{"kind":"git_remote","identity":"example.org/team/private"}]}]}`}
	for repo, want := range map[string]string{"project": "proj", "private": "", "unknown": ""} {
		if got, err := taskProject(ctx, f, "example.org/team/"+repo); err != nil || got != want {
			t.Fatal(got, err)
		}
	}
	dir := t.TempDir()
	in := taskInput{Session: "synthetic-session", EventID: "1", Snapshot: "plan:", Changes: []taskChange{{"plan:1", "First step", "active"}, {"plan:2", "Second step", "todo"}}}
	sync := func() {
		t.Helper()
		if err := syncTasks(ctx, f, dir, "proj", "codex", in); err != nil {
			t.Fatal(err)
		}
	}
	sync()
	sync()
	in.EventID = "2"
	sync()
	if len(f.writes) != 2 {
		t.Fatal("duplicate tasks")
	}
	in.EventID = "3"
	in.Changes = []taskChange{{"plan:1", "Second step", "active"}, {"plan:2", "First step", "done"}}
	sync()
	if len(f.writes) != 4 || f.writes[2]["id"] != "work_2" || f.writes[3]["id"] != "work_1" || f.writes[2]["expectedVersion"] != float64(1) {
		t.Fatal("reordered plan lost identity")
	}
	in.EventID = "4"
	in.Snapshot = ""
	in.Changes = []taskChange{{"active", "", "done"}}
	sync()
	if f.writes[4]["id"] != "work_2" || f.writes[4]["status"] != "done" {
		t.Fatal("wrap up")
	}
	in.Session = "other"
	in.Changes = []taskChange{{"task:1", "First step", "todo"}}
	sync()
	if f.writes[5]["id"] != nil {
		t.Fatal("cross-session overwrite")
	}
	in.EventID = "5"
	in.Changes = []taskChange{{"task:1", "", "active"}}
	f.fail = true
	if syncTasks(ctx, f, dir, "proj", "codex", in) == nil {
		t.Fatal("hidden conflict")
	}
	f.fail = false
	sync()
	if f.writes[6]["requestId"] != f.writes[7]["requestId"] || f.writes[7]["id"] != "work_6" {
		t.Fatal("lost retry identity")
	}
	files, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		data, err := os.ReadFile(filepath.Join(dir, file.Name()))
		if err != nil || strings.Contains(string(data), "First step") || strings.Contains(string(data), "synthetic-session") {
			t.Fatal("task content cached")
		}
	}
}
func TestTaskHookConfig(t *testing.T) {
	for _, agent := range []string{"claude-code", "codex"} {
		code, out, _ := printHooks(t, "/path with spaces/cli", "print", "--agent", agent, "--tasks")
		var config printedHooks
		if code != 0 || json.Unmarshal([]byte(out), &config) != nil {
			t.Fatal("invalid configuration")
		}
		handlers := config.Hooks["PostToolUse"]
		if len(handlers) == 0 || agent == "codex" && len(handlers) != 2 {
			t.Fatal("missing handler")
		}
		task := handlers[len(handlers)-1]
		if !strings.Contains(task.Matcher, "update_plan") || task.Hooks[0].Async || !strings.Contains(out, "task-hook") {
			t.Fatal("missing task matcher")
		}
	}
}
