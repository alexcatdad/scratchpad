package backend_test

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestScheduledAnalysisSkipsOnlyUnchangedInputs(t *testing.T) {
	t.Run("unchanged", func(t *testing.T) { scheduledReuse(t, "clean") })
	t.Run("partial warning", func(t *testing.T) { scheduledReuse(t, "warning") })
	t.Run("mixed", func(t *testing.T) { scheduledReuse(t, "mixed") })
}

func scheduledReuse(t *testing.T, mode string) {
	t.Helper()
	var calls atomic.Int32
	provider := completionService(t, func(input map[string]any) any {
		calls.Add(1)
		if mode != "clean" {
			r := input["records"].([]any)[0].(map[string]any)
			if r["title"] == "Retry" {
				artifacts := []any{map[string]any{"kind": "pattern", "title": "Unsupported", "content": map[string]any{"text": "Insufficient evidence"}, "sourceRecordIds": []any{r["id"]}}}
				if mode == "mixed" {
					artifacts = append(artifacts, map[string]any{"kind": "summary", "title": "Valid", "content": map[string]any{"text": "Supported summary"}, "sourceRecordIds": []any{r["id"]}})
				}
				return map[string]any{"artifacts": artifacts}
			}
		}
		return map[string]any{"artifacts": []any{}}
	})
	defer provider.Close()
	embedding := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"index":0,"embedding":[1,0]}]}`))
	}))
	defer embedding.Close()
	path, databaseURL := portableInstance(t, "sqlite")
	origin := startServer(t, path, databaseURL)
	project := jobProject(t, origin, "Scheduled analysis", true, false)
	curationCapture(t, origin, project, "First observation")
	expected := []int32{1, 1, 2}
	if mode != "clean" {
		status, _ := captureRequest(t, origin, project, "", map[string]any{"type": "decision", "title": "Retry", "authority": "explicit", "payload": map[string]any{"decision": strings.Repeat("evidence ", 1800)}})
		if status != 201 {
			t.Fatal("long capture failed")
		}
		expected = []int32{2, 3}
		if mode == "mixed" {
			expected[1] = 2
		}
	}
	db, err := sql.Open("sqlite", sqliteTestDSN(path))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	status, _ := curationRequest(t, origin, "PATCH", "/ai/settings", map[string]any{"expectedVersion": 0, "enabled": true, "scheduleMinutes": 60, "baseUrl": provider.URL + "/v1", "embeddingBaseUrl": embedding.URL + "/v1", "embeddingDimensions": 2, "analysisModes": []any{"summary", "pattern"}})
	if status != 200 {
		t.Fatal("configuration failed")
	}
	seen := map[string]bool{}
	for round, want := range expected {
		if round == 2 {
			curationCapture(t, origin, project, "New evidence")
		}
		if round > 0 {
			if _, err = db.Exec(`UPDATE entities SET data=json_set(data,'$.nextAt',0) WHERE kind='ai_schedule' AND id='global'`); err != nil {
				t.Fatal(err)
			}
		}
		for _, raw := range scheduledJobs(t, origin, (round+1)*2) {
			job := raw.(map[string]any)
			id := job["id"].(string)
			if !seen[id] {
				waitAIJob(t, origin, id, "completed")
				seen[id] = true
			}
		}
		if calls.Load() != want {
			t.Fatalf("round %d: got %d calls, want %d", round, calls.Load(), want)
		}
	}
	status, result := curationRequest(t, origin, "POST", "/ai/jobs", map[string]any{"type": "analyze", "projectId": project})
	if status != 202 {
		t.Fatal("manual request failed")
	}
	waitAIJob(t, origin, result["job"].(map[string]any)["id"].(string), "completed")
	if calls.Load() != expected[len(expected)-1]+expected[0] {
		t.Fatal("manual request was skipped")
	}
}
