package backend_test

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestEmbeddingWorkerReusesCurrentEmbeddingsAndReportsCoverage(t *testing.T) {
	var calls, completions atomic.Int32
	embedding := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"index":0,"embedding":[1,0]}]}`))
	}))
	defer embedding.Close()
	completion := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		completions.Add(1)
		http.Error(w, "unexpected request", 400)
	}))
	defer completion.Close()
	path, databaseURL := portableInstance(t, "sqlite")
	origin := startServer(t, path, databaseURL)
	status, _ := curationRequest(t, origin, "PATCH", "/ai/settings", map[string]any{"expectedVersion": 0, "enabled": true, "scheduleMinutes": 0, "baseUrl": completion.URL + "/v1", "embeddingBaseUrl": embedding.URL + "/v1", "embeddingDimensions": 2})
	if status != 200 {
		t.Fatal("settings failed")
	}
	project := jobProject(t, origin, "Incremental embedding reuse", true, false)
	db, err := sql.Open("sqlite", sqliteTestDSN(path))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	stored := func(recordID string) string {
		t.Helper()
		rows, err := db.Query("SELECT data FROM entities WHERE kind='ai_embedding'")
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		found := ""
		for rows.Next() {
			var raw string
			var item map[string]any
			if rows.Scan(&raw) != nil || json.Unmarshal([]byte(raw), &item) != nil {
				t.Fatal("stored embedding unreadable")
			}
			if item["recordId"] == recordID {
				if found != "" {
					t.Fatal("source has duplicate embeddings")
				}
				found = raw
			}
		}
		if rows.Err() != nil || found == "" {
			t.Fatal("stored embedding missing")
		}
		return found
	}
	embed := func(sources float64) {
		t.Helper()
		status, queued := curationRequest(t, origin, "POST", "/ai/jobs", map[string]any{"type": "embed", "projectId": project})
		if status != 202 {
			t.Fatal("enqueue failed")
		}
		if job := waitAIJob(t, origin, queued["job"].(map[string]any)["id"].(string), "completed"); job["sourceCount"] != sources {
			t.Fatalf("job covered %v sources, expected %v", job["sourceCount"], sources)
		}
	}
	search := func(results int, coverage string) {
		t.Helper()
		status, response := curationRequest(t, origin, "POST", "/search/semantic", map[string]any{"projectId": project, "query": "Retain durable knowledge"})
		if status != 200 || len(response["results"].([]any)) != results || response["indexCoverage"] != coverage {
			t.Fatalf("expected %d results with %s coverage: HTTP%d %v", results, coverage, status, response["indexCoverage"])
		}
	}

	first := curationCapture(t, origin, project, "First indexed source")["id"].(string)
	embed(1)
	if calls.Load() != 1 {
		t.Fatalf("first run made %d embedding requests", calls.Load())
	}
	original := stored(first)
	var item map[string]any
	if json.Unmarshal([]byte(original), &item) != nil || item["generator"].(map[string]any)["provider"] != embedding.URL+"/v1" {
		t.Fatal("embedding provenance does not name the embedding endpoint")
	}
	search(1, "complete")

	second := curationCapture(t, origin, project, "Second pending source")["id"].(string)
	search(1, "incomplete")
	before := calls.Load()
	embed(2)
	if calls.Load() != before+1 {
		t.Fatalf("incremental run made %d embedding requests for one new source", calls.Load()-before)
	}
	if stored(first) != original {
		t.Fatal("reused embedding was rewritten")
	}
	stored(second)
	search(2, "complete")

	before = calls.Load()
	embed(2)
	if calls.Load() != before || stored(first) != original {
		t.Fatal("unchanged sources were sent to the provider or rewritten")
	}
	if completions.Load() != 0 {
		t.Fatal("embedding work reached the completion endpoint")
	}
}
