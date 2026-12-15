package backend_test

import (
	"fmt"
	"net/url"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestWorkHandoff(t *testing.T) {
	for _, engine := range []string{"sqlite", "postgres"} {
		t.Run(engine, func(t *testing.T) {
			path, databaseURL, browser := githubHistoricalBrowser(t, engine)
			origin := startServer(t, path, databaseURL)
			project := agentEventProject(t, origin, "https://git.invalid/work/team.git", false)
			other := agentEventProject(t, origin, "https://git.invalid/work/other.git", false)
			create := map[string]any{
				"projectId": project, "requestId": "begin", "title": "Rehearse release", "status": "active",
				"owner": "worker A", "agent": "codex", "sessionId": "session-1", "branch": "feature",
			}
			code, first := curationRequest(t, origin, "POST", "/work", create)
			if code != 200 || first["version"] != float64(1) || first["actor"].(map[string]any)["kind"] != "agent" {
				t.Fatalf("create: %d %v", code, first)
			}
			id := first["id"].(string)
			handoff := map[string]any{
				"projectId": project, "requestId": "transfer", "id": id, "expectedVersion": 1,
				"owner": "worker B", "progress": "Built", "status": "blocked", "blocker": "Needs review", "nextAction": "Sign off",
			}
			if code, _ := proxyAuthRequest(t, origin, "POST", "/work", "", handoff, browser); code != 403 {
				t.Fatalf("browser edit: %d", code)
			}
			if code, _ := proxyAuthRequest(t, origin, "GET", "/work", "", nil, browser); code != 200 {
				t.Fatalf("browser read: %d", code)
			}
			code, second := curationRequest(t, origin, "POST", "/work", handoff)
			if code != 200 || second["version"] != float64(2) || second["actor"].(map[string]any)["kind"] != "agent" ||
				second["title"] != first["title"] || second["branch"] != "feature" || second["sessionId"] != "" || second["agent"] != "" {
				t.Fatalf("agent handoff: %d %v", code, second)
			}
			handoff["requestId"] = "stale"
			if code, response := curationRequest(t, origin, "POST", "/work", handoff); code != 409 || response["error"].(map[string]any)["details"].(map[string]any)["currentVersion"] != float64(2) {
				t.Fatalf("stale edit: %d %v", code, response)
			}
			handoff["projectId"] = other
			if code, _ := curationRequest(t, origin, "POST", "/work", handoff); code != 404 {
				t.Fatalf("cross-project edit: %d", code)
			}
			complete := map[string]any{
				"projectId": project, "requestId": "finish", "id": id, "expectedVersion": 2, "status": "done",
				"agent": "claude-code", "sessionId": "session-2", "blocker": "", "nextAction": "", "verification": "Passed",
			}
			code, last := curationRequest(t, origin, "POST", "/work", complete)
			if code != 200 || last["version"] != float64(3) || last["blocker"] != "" || last["owner"] != "worker B" || last["progress"] != "Built" {
				t.Fatalf("completion: %d %v", code, last)
			}
			if engine == "sqlite" {
				destination := filepath.Join(t.TempDir(), "backup", "work.sqlite")
				if out, err := backupCommand(path, "", destination).CombinedOutput(); err != nil {
					t.Fatalf("online backup: %v %s", err, out)
				}
				origin = startServer(t, restoreSnapshotFixture(t, destination), "")
			}
			// A later replay must recover the first result and never roll back the owner.
			if code, replay := curationRequest(t, origin, "POST", "/work", create); code != 200 || !reflect.DeepEqual(replay, first) {
				t.Fatalf("replay: %d %v", code, replay)
			}
			create["title"] = "Different request"
			if code, _ := curationRequest(t, origin, "POST", "/work", create); code != 409 {
				t.Fatalf("changed replay: %d", code)
			}
			for query, want := range map[string][]any{
				"?projectId=" + project:        {last},
				"?projectId=" + other:          {},
				"?id=" + id + "&history=true":  {last, second, first},
				"?status=open":                 {},
				"?status=active":               {},
				"?status=blocked":              {},
				"?history=true&status=blocked": {second},
			} {
				if code, got := curationRequest(t, origin, "GET", "/work"+query, nil); code != 200 || !reflect.DeepEqual(got["items"], want) {
					t.Fatalf("%s: %d %v", query, code, got)
				}
			}
		})
	}
}

func TestWorkPageSnapshot(t *testing.T) {
	path, databaseURL, _ := githubHistoricalBrowser(t, "sqlite")
	origin := startServer(t, path, databaseURL)
	project := agentEventProject(t, origin, "https://git.invalid/work/page.git", false)
	var items []map[string]any
	for i := range 3 {
		body := map[string]any{"projectId": project, "requestId": fmt.Sprint(i), "title": "Check delivery"}
		code, item := curationRequest(t, origin, "POST", "/work", body)
		if code != 200 || item["status"] != "todo" {
			t.Fatalf("create: %d %v", code, item)
		}
		items = append(items, item)
	}
	finish := func(index int) {
		t.Helper()
		body := map[string]any{"projectId": project, "requestId": fmt.Sprint("done", index), "id": items[index]["id"], "expectedVersion": 1, "status": "done"}
		if code, got := curationRequest(t, origin, "POST", "/work", body); code != 200 {
			t.Fatalf("finish: %d %v", code, got)
		}
	}
	finish(0)
	code, page := curationRequest(t, origin, "GET", "/work?status=open&limit=1", nil)
	if code != 200 || !reflect.DeepEqual(page["items"], []any{items[2]}) {
		t.Fatalf("first page: %d %v", code, page)
	}
	finish(1)
	cursor := url.QueryEscape(page["nextCursor"].(string))
	code, page = curationRequest(t, origin, "GET", "/work?status=open&cursor="+cursor, nil)
	if code != 200 || page["nextCursor"] != nil || !reflect.DeepEqual(page["items"], []any{items[1]}) {
		t.Fatalf("snapshot: %d %v", code, page)
	}
	for _, query := range []string{"?cursor=" + cursor, "?cursor=bad", "?history=1", "?compact=1", "?limit=0", "?limit=101", "?status=all", "?projectId=", "?id=..", "?id=a&id=b", "?typo=1"} {
		if code, _ := curationRequest(t, origin, "GET", "/work"+query, nil); code != 400 {
			t.Fatalf("invalid selector %s: %d", query, code)
		}
	}
}

func TestWorkValidation(t *testing.T) {
	path, databaseURL, browser := githubHistoricalBrowser(t, "sqlite")
	origin := startServer(t, path, databaseURL)
	for _, method := range []string{"GET", "POST"} {
		if code, _ := proxyAuthRequest(t, origin, method, "/work", "", nil, nil); code != 401 {
			t.Fatalf("anonymous %s: %d", method, code)
		}
	}
	project := agentEventProject(t, origin, "https://git.invalid/work/validate.git", false)
	if code, _ := proxyAuthRequest(t, origin, "POST", "/work", "", map[string]any{"projectId": project, "title": "Browser task", "requestId": "web"}, browser); code != 403 {
		t.Fatalf("browser creation: %d", code)
	}
	for _, sample := range []string{"password=synthetic123", "Bearer " + strings.Repeat("x", 20), "https://user:example@host.invalid"} {
		body := map[string]any{"projectId": project, "requestId": "request", "title": "Check", "progress": sample}
		code, got := curationRequest(t, origin, "POST", "/work", body)
		if code != 400 || strings.Contains(fmt.Sprint(got), sample) {
			t.Fatalf("unsafe agent request: %d", code)
		}
	}
	for _, body := range []map[string]any{
		{"title": "  "}, {"title": "Invalid", "actor": "spoof"}, {"title": "Invalid", "status": "unknown"},
		{"title": "Invalid", "owner": nil}, {"title": "Invalid", "expectedVersion": 1}, {"title": "Invalid", "owner": "bad\x00value"},
	} {
		body["projectId"], body["requestId"] = project, "request"
		if code, _ := curationRequest(t, origin, "POST", "/work", body); code != 400 {
			t.Fatalf("accepted invalid request: %d", code)
		}
	}
}

func TestWorkCompact(t *testing.T) {
	path, databaseURL, _ := githubHistoricalBrowser(t, "sqlite")
	origin := startServer(t, path, databaseURL)
	project := agentEventProject(t, origin, "https://git.invalid/work/brief.git", false)
	prefix := strings.Repeat("a", 119)
	progress := prefix + "🐈" + strings.Repeat("b", 2000)
	body := map[string]any{"projectId": project, "requestId": "new", "title": "Deliver", "progress": progress}
	code, item := curationRequest(t, origin, "POST", "/work", body)
	if code != 200 {
		t.Fatalf("create: %d", code)
	}
	code, result := curationRequest(t, origin, "GET", "/work?compact=true&status=open", nil)
	if code != 200 || len(result["items"].([]any)) != 1 {
		t.Fatalf("compact: %d", code)
	}
	brief := result["items"].([]any)[0].(map[string]any)
	if brief["progress"] != prefix || !reflect.DeepEqual(brief["truncatedFields"], []any{"progress"}) || brief["id"] != item["id"] {
		t.Fatal("compact result lost truncation, text boundary or source")
	}
	if code, got := curationRequest(t, origin, "GET", "/work?id="+item["id"].(string), nil); code != 200 || !reflect.DeepEqual(got["items"], []any{item}) {
		t.Fatal("source changed after compact read")
	}
}

func TestConcurrentWorkClaim(t *testing.T) {
	path, databaseURL, _ := githubHistoricalBrowser(t, "sqlite")
	origin := startServer(t, path, databaseURL)
	project := agentEventProject(t, origin, "https://git.invalid/work/claim.git", false)
	code, first := curationRequest(t, origin, "POST", "/work", map[string]any{
		"projectId": project, "requestId": "begin", "title": "Check release",
	})
	if code != 200 {
		t.Fatalf("create: %d", code)
	}
	id := first["id"].(string)
	var codes [2]int
	t.Run("claim", func(t *testing.T) {
		for i, agent := range []string{"claude-code", "codex"} {
			t.Run(agent, func(t *testing.T) {
				t.Parallel()
				codes[i], _ = curationRequest(t, origin, "POST", "/work", map[string]any{
					"projectId": project, "requestId": agent, "id": id, "expectedVersion": 1,
					"owner": agent, "agent": agent, "status": "active",
				})
			})
		}
	})
	if codes != [2]int{200, 409} && codes != [2]int{409, 200} {
		t.Fatalf("expected one winner and one conflict, got %v", codes)
	}
	code, history := curationRequest(t, origin, "GET", "/work?id="+id+"&history=true", nil)
	if code != 200 || len(history["items"].([]any)) != 2 {
		t.Fatal("concurrent claims must append exactly one revision")
	}
}

func TestWorkSubtasks(t *testing.T) {
	for _, engine := range []string{"sqlite", "postgres"} {
		t.Run(engine, func(t *testing.T) {
			path, db, _ := githubHistoricalBrowser(t, engine)
			origin := startServer(t, path, db)
			project := agentEventProject(t, origin, "https://git.invalid/work/main.git", false)
			other := agentEventProject(t, origin, "https://git.invalid/work/other.git", false)
			save := func(id string, fields map[string]any, want int) map[string]any {
				t.Helper()
				fields["requestId"] = id
				if fields["projectId"] == nil {
					fields["projectId"] = project
				}
				code, item := curationRequest(t, origin, "POST", "/work", fields)
				if code != want {
					t.Fatalf("%s: %d %v", id, code, item)
				}
				return item
			}
			list := func(q string) []any {
				t.Helper()
				code, page := curationRequest(t, origin, "GET", "/work?projectId="+project+"&"+q, nil)
				if code != 200 {
					t.Fatalf("list %s: %d %v", q, code, page)
				}
				return page["items"].([]any)
			}
			parent := save("main", map[string]any{"title": "Review", "status": "active"}, 200)["id"].(string)
			create := map[string]any{"title": "Check output", "parentId": parent, "owner": "Worker"}
			first := save("child", create, 200)
			id := first["id"].(string)
			save("nested", map[string]any{"title": "Nested", "parentId": id}, 400)
			save("foreign", map[string]any{"title": "Other", "parentId": parent, "projectId": other}, 400)
			save("missing", map[string]any{"title": "Missing", "parentId": "work_missing"}, 400)
			save("move", map[string]any{"id": id, "expectedVersion": 1, "parentId": parent, "status": "done"}, 400)
			save("complete", map[string]any{"id": id, "expectedVersion": 1, "status": "done", "verification": "Reviewed"}, 200)
			if !reflect.DeepEqual(save("child", create, 200), first) {
				t.Fatal("child replay changed")
			}
			children := list("parentId=" + parent)
			if len(children) != 1 || children[0].(map[string]any)["parentId"] != parent || children[0].(map[string]any)["owner"] != "Worker" {
				t.Fatal(children)
			}
			roots := list("status=open&roots=true")
			if len(roots) != 1 {
				t.Fatal(roots)
			}
			root := roots[0].(map[string]any)
			if root["id"] != parent || root["status"] != "active" || root["subtaskCount"] != float64(1) || root["completedSubtaskCount"] != float64(1) {
				t.Fatal(root)
			}
			save("close", map[string]any{"id": parent, "expectedVersion": 1, "status": "done"}, 200)
			if len(list("status=open&roots=true")) != 0 {
				t.Fatal("completed group shown")
			}
			save("reopen", map[string]any{"id": id, "expectedVersion": 2, "status": "todo"}, 200)
			if len(list("parentId="+parent+"&history=true")) != 3 || len(list("roots=true&status=open")) != 1 || len(list("status=open")) != 1 {
				t.Fatal("lost reopened task or history")
			}
		})
	}
}
