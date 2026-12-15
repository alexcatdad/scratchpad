package backend_test

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestActivityRequiresConsentAndCitesOnlyVisibleFailures(t *testing.T) {
	for _, engine := range []string{"sqlite", "postgres"} {
		t.Run(engine, func(t *testing.T) {
			path, databaseURL, browser := githubHistoricalBrowser(t, engine)
			origin := startServer(t, path, databaseURL)
			project := agentEventProject(t, origin, "https://git.invalid/work/team.git", true)
			other := agentEventProject(t, origin, "https://git.invalid/work/other.git", true)
			route := "/activity?projectId=" + project
			if status, _ := proxyAuthRequest(t, origin, "GET", route, "", nil, nil); status != 401 {
				t.Fatalf("anonymous activity: %d", status)
			}
			for _, q := range []string{"", "?projectId=..", "?projectId=one&projectId=two", "?projectId=one&extra=true"} {
				if status, _ := curationRequest(t, origin, "GET", "/activity"+q, nil); status != 400 {
					t.Fatalf("invalid scope %s: %d", q, status)
				}
			}
			if status, _ := curationRequest(t, origin, "GET", "/activity?projectId=unknown", nil); status != 404 {
				t.Fatalf("unknown scope: %d", status)
			}
			var events []any
			for i := range 52 {
				event := syntheticAgentEvent(fmt.Sprint(i), "prompt", "")
				event["projectId"] = project
				if i == 0 || i >= 46 {
					event["kind"] = "tool_failure"
					event["tool"] = map[string]any{"name": "Build", "input": "omit input", "error": "omit error", "interrupted": i == 47}
				}
				switch i {
				case 46:
					event["kind"] = "permission_denied"
				case 48:
					event["tool"] = map[string]any{"name": "omit unsafe name"}
				case 49:
					event["agent"], event["sessionId"] = "codex", "session-2"
				case 51:
					event["projectId"] = other
				}
				events = append(events, event)
			}
			if status, result := agentEventRequest(t, origin, "POST", "", map[string]any{"events": events}, restoredToken); status != 200 || result["accepted"] != float64(len(events)) {
				t.Fatalf("events rejected: %d %v", status, result)
			}
			status, result := proxyAuthRequest(t, origin, "GET", route, "", nil, browser)
			if status != 200 || result["enabled"] != true || result["projectId"] != project {
				t.Fatalf("browser activity: %d %v", status, result)
			}
			if status, machine := curationRequest(t, origin, "GET", route, nil); status != 200 || !reflect.DeepEqual(machine, result) {
				t.Fatalf("machine activity: %d", status)
			}
			raw, _ := json.Marshal(result)
			if strings.Contains(string(raw), "omit") || strings.Contains(string(raw), "synthetic") {
				t.Fatal("event body leaked into activity")
			}
			list := result["events"].([]any)
			warnings := result["warnings"].([]any)
			if len(list) != 50 || len(warnings) != 1 {
				t.Fatalf("expected 50 events and one warning, got %d and %d", len(list), len(warnings))
			}
			first, second := list[0].(map[string]any), list[1].(map[string]any)
			warning := warnings[0].(map[string]any)
			if first["agent"] != "claude-code" || second["sessionId"] != "session-2" || warning["tool"] != "Build" || warning["count"] != float64(2) ||
				!reflect.DeepEqual(warning["eventIds"], []any{first["id"], second["id"]}) {
				t.Fatalf("incorrect evidence: %v", warning)
			}

			_, current := projectRequest(t, origin, "GET", "/"+project+"/settings", nil, restoredToken)
			settings := current["settings"].(map[string]any)
			settings["agentEvents"] = false
			if status, _ := projectRequest(t, origin, "PATCH", "/"+project+"/settings", map[string]any{"settings": settings, "expectedVersion": current["version"]}, restoredToken); status != 200 {
				t.Fatalf("opt out: %d", status)
			}
			status, result = curationRequest(t, origin, "GET", route, nil)
			if status != 200 || result["enabled"] != false || len(result["events"].([]any)) != 0 || len(result["warnings"].([]any)) != 0 {
				t.Fatal("old events still visible after opt-out")
			}
		})
	}
}
