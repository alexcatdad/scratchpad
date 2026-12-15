package main

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseTaskInput(t *testing.T) {
	const base = `{"hook_event_name":"PostToolUse","session_id":"session","cwd":"/repo","tool_use_id":"call",`
	for _, tc := range []struct {
		body string
		want []taskChange
	}{
		{`"tool_name":"TaskCreate","tool_input":{"subject":" Write tests ","description":"ignored"},"tool_response":{"task":{"id":"3"}}`, []taskChange{{"task:3", "Write tests", "todo"}}},
		{`"tool_name":"TaskUpdate","tool_input":{"taskId":3,"status":"in_progress"}`, []taskChange{{"task:3", "", "active"}}},
		{`"tool_name":"TaskUpdate","tool_input":{"taskId":"3","subject":"Check tests"}`, []taskChange{{"task:3", "Check tests", ""}}},
		{`"tool_name":"TodoWrite","tool_input":{"todos":[{"content":"First","status":"completed"},{"content":"Next","status":"pending"}]}`, []taskChange{{"todo:1", "First", "done"}, {"todo:2", "Next", "todo"}}},
		{`"tool_name":"update_plan","tool_input":{"plan":[{"step":"Test","status":"in_progress"}]},"tool_response":"Plan updated"`, []taskChange{{"plan:1", "Test", "active"}}},
		{`"tool_name":"mcp__x__update_plan","tool_input":{"items":[{"content":"Setup"}]}`, []taskChange{{"plan:1", "Setup", "todo"}}},
		{`"tool_name":"mcp__x__update_plan","tool_input":{"done":[1],"start":2}`, []taskChange{{"plan:1", "", "done"}, {"plan:2", "", "active"}}},
		{`"tool_name":"update_plan","tool_input":{"advance":true}`, []taskChange{{"active", "", "done"}, {"next", "", "active"}}},
		{`"tool_name":"mcp__x__wrap_up","tool_input":{"recap":"ignored"}`, []taskChange{{"active", "", "done"}}},
		{`"tool_name":"TaskUpdate","tool_input":{"taskId":"3","status":"deleted"}`, nil},
		{`"tool_name":"TaskCreate","tool_input":{"subject":"Missing ID"}`, nil},
		{`"tool_name":"Bash","tool_input":{"advance":true}`, nil},
		{`"tool_name":"update_plan","tool_input":{"plan":[{"step":" "}]}`, nil},
		{`"tool_name":"update_plan","tool_input":{"plan":[{"step":"API_KEY=synthetic-unsafe-example"}]}`, nil},
		{`"tool_name":"update_plan","tool_input":{"advance":true},"tool_response":{"isError":true}`, nil},
		{`"tool_name":"wrap_up","tool_response":{"success":false}`, nil},
		{`"tool_name":"wrap_up","tool_response":{"exit_code":1}`, nil},
		{`"tool_name":`, nil},
	} {
		got, ok := parseTaskInput([]byte(base + tc.body + "}"))
		if ok != (tc.want != nil) || !reflect.DeepEqual(got.Changes, tc.want) || ok && (got.CWD != "/repo" || got.Session != "session" || got.EventID != "call") {
			t.Errorf("%s: got %+v, %v", tc.body, got, ok)
		}
	}
}

func TestTaskSnapshotsAndLimits(t *testing.T) {
	const base = `{"hook_event_name":"PostToolUse","cwd":"/repo","session_id":"session","tool_name":"update_plan","tool_input":`
	for _, tc := range []struct{ tool, input, snapshot string }{
		{"TodoWrite", `{"todos":[]}`, "todo:"},
		{"update_plan", `{"plan":[]}`, "plan:"},
		{"update_plan", `{"items":[{"content":"First"}]}`, "plan:"},
		{"update_plan", `{"start":1}`, ""},
	} {
		got, ok := parseTaskInput([]byte(strings.Replace(base, "update_plan", tc.tool, 1) + tc.input + "}"))
		if !ok || got.Snapshot != tc.snapshot {
			t.Errorf("%s: snapshot %q, ok %v", tc.input, got.Snapshot, ok)
		}
	}
	for _, session := range []string{" ", `ab\u0000c`, "token=synthetic-secret-example", strings.Repeat("é", 257)} {
		if _, ok := parseTaskInput([]byte(strings.Replace(base, `"session"`, `"`+session+`"`, 1) + `{"start":1}}`)); ok {
			t.Error("accepted invalid session")
		}
	}
	for _, n := range []int{100, 101} {
		data := base + `{"plan":[` + strings.Repeat(`{"step":"A"},`, n-1) + `{"step":"B"}]}}`
		if _, ok := parseTaskInput([]byte(data)); ok != (n <= 100) {
			t.Errorf("plan length %d", n)
		}
	}
	for _, n := range []int{256, 257} {
		data := base + `{"plan":[{"step":"` + strings.Repeat("é", n) + `"}]}}`
		if _, ok := parseTaskInput([]byte(data)); ok != (n <= 256) {
			t.Errorf("title length %d bytes", 2*n)
		}
	}
}
