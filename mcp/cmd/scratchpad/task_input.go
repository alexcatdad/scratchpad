package main

import (
	"encoding/json"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/alexcatdad/scratchpad/mcp/internal/secretguard"
)

type taskInput struct {
	CWD, Session, EventID, Snapshot string
	Changes                         []taskChange
}

type taskChange struct{ Key, Title, Status string }

type planStep struct{ Step, Content, Status string }

// Work rejects assigned keys even when they resemble low-entropy examples.
var taskCredential = regexp.MustCompile(`(?i)(?:password|passwd|secret|token|api[_-]?key|access[_-]?key|private[_-]?key)["']?\s*[:=]\s*["']?[^\s"',;:]{8,}`)

func parseTaskInput(raw []byte) (taskInput, bool) {
	var p struct {
		Event    string `json:"hook_event_name"`
		Session  string `json:"session_id"`
		CWD      string `json:"cwd"`
		Tool     string `json:"tool_name"`
		ToolID   string `json:"tool_use_id"`
		CallID   string `json:"call_id"`
		Error    any
		Response json.RawMessage `json:"tool_response"`
		Input    struct {
			TaskID             json.Number
			Subject, Status    string
			Plan, Items, Todos []planStep
			Advance            bool
			Done               []int
			Start              int
		} `json:"tool_input"`
	}
	if json.Unmarshal(raw, &p) != nil || p.Event != "PostToolUse" || !filepath.IsAbs(p.CWD) || p.Error != nil ||
		len(p.Session) > 512 || strings.TrimSpace(p.Session) == "" || strings.ContainsRune(p.Session, 0) || taskCredential.MatchString(p.Session) {
		return taskInput{}, false
	}
	var result struct {
		Task     struct{ ID json.Number }
		Success  *bool
		IsError  bool
		Failed   bool `json:"is_error"`
		Error    any
		Code     int `json:"exit_code"`
		ExitCode int
	}
	// Codex can return a plain string instead of a structured tool result.
	if len(p.Response) > 0 && p.Response[0] != '"' {
		if json.Unmarshal(p.Response, &result) != nil || result.IsError || result.Failed || result.Error != nil || result.Code != 0 || result.ExitCode != 0 || result.Success != nil && !*result.Success {
			return taskInput{}, false
		}
	}
	t := taskInput{CWD: p.CWD, Session: p.Session, EventID: p.ToolID}
	if t.EventID == "" {
		t.EventID = p.CallID
	}
	in := p.Input
	switch {
	case p.Tool == "TaskCreate", p.Tool == "TaskUpdate":
		id, status := in.TaskID, in.Status
		if p.Tool == "TaskCreate" {
			id, status = result.Task.ID, "pending"
		}
		n, err := id.Int64()
		if err != nil || n < 1 || (status == "" && in.Subject == "") {
			return taskInput{}, false
		}
		t.Changes = []taskChange{{"task:" + id.String(), in.Subject, status}}
	case p.Tool == "wrap_up", strings.HasPrefix(p.Tool, "mcp__") && strings.HasSuffix(p.Tool, "__wrap_up"):
		t.Changes = []taskChange{{"active", "", "completed"}}
	case p.Tool == "TodoWrite", p.Tool == "update_plan", strings.HasPrefix(p.Tool, "mcp__") && strings.HasSuffix(p.Tool, "__update_plan"):
		steps, prefix := in.Plan, "plan:"
		if p.Tool == "TodoWrite" {
			steps, prefix = in.Todos, "todo:"
		} else if in.Items != nil {
			steps = in.Items
		}
		switch {
		case len(steps) > 100 || len(in.Done) > 100:
			return taskInput{}, false
		case steps != nil:
			t.Snapshot = prefix
			for i, step := range steps {
				title := step.Step
				if in.Items != nil || prefix == "todo:" {
					title = step.Content
				}
				status := step.Status
				if status == "" {
					status = "pending"
				}
				t.Changes = append(t.Changes, taskChange{prefix + strconv.Itoa(i+1), title, status})
			}
		case p.Tool == "TodoWrite":
			return taskInput{}, false
		case in.Advance:
			t.Changes = []taskChange{{"active", "", "completed"}, {"next", "", "in_progress"}}
		default:
			for _, n := range in.Done {
				if n < 1 || n == in.Start {
					return taskInput{}, false
				}
				t.Changes = append(t.Changes, taskChange{"plan:" + strconv.Itoa(n), "", "completed"})
			}
			if in.Start > 0 {
				t.Changes = append(t.Changes, taskChange{"plan:" + strconv.Itoa(in.Start), "", "in_progress"})
			}
		}
	}
	if (t.Snapshot == "" && len(t.Changes) == 0) || len(t.Changes) > 100 {
		return taskInput{}, false
	}
	var scan secretguard.Scan
	scan.Text(t.Session)
	scan.Text(t.EventID)
	for i := range t.Changes {
		c := &t.Changes[i]
		switch c.Status {
		case "pending", "todo":
			c.Status = "todo"
		case "in_progress", "active":
			c.Status = "active"
		case "completed", "done":
			c.Status = "done"
		case "blocked", "":
		default:
			return taskInput{}, false
		}
		if c.Title != "" || p.Tool == "TaskCreate" || t.Snapshot != "" {
			c.Title = strings.TrimSpace(c.Title)
			if c.Title == "" || len(c.Title) > 512 || strings.ContainsRune(c.Title, 0) || taskCredential.MatchString(c.Title) {
				return taskInput{}, false
			}
			scan.Text(c.Title)
		}
	}
	if len(scan.Findings()) > 0 {
		return taskInput{}, false
	}
	return t, true
}
