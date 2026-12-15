package scratchpad

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/alexcatdad/scratchpad/mcp/internal/localcapture"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestWorkCommandsPreserveScopeAndClearFields(t *testing.T) {
	ctx, session := presenceStdioSession(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == "POST" && r.URL.Path == "/api/v1/work":
			var args map[string]any
			if json.NewDecoder(r.Body).Decode(&args) != nil || args["projectId"] != "one" || args["blocker"] != "" || args["expectedVersion"] != float64(2) || args["requestId"] != "edit-3" || args["workingDirectory"] != nil {
				t.Error("edit did not preserve scope, version and explicit empty field")
			}
			fmt.Fprint(w, `{"id":"task","version":3}`)
		case r.URL.Path == "/api/v1/work" && r.URL.Query().Get("projectId") == "one" && r.URL.Query().Get("status") == "open":
			if r.URL.Query().Get("limit") == "10" && r.URL.Query().Get("compact") != "true" {
				t.Error("unbounded task detail in brief")
			}
			fmt.Fprint(w, `{"items":[]}`)
		case r.URL.Path == "/api/v1/activity" && r.URL.Query().Get("projectId") == "one":
			fmt.Fprint(w, `{"enabled":true,"warnings":[]}`)
		case r.URL.Path == "/api/v1/projects/one/context" && r.URL.Query().Get("version") == "2":
			fmt.Fprint(w, `{"version":2,"records":[]}`)
		default:
			t.Error("unexpected route", r.URL.Path)
		}
	})
	for name, args := range map[string]map[string]any{
		"brief":     {"projectId": "one"},
		"list_work": {"projectId": "one", "status": "open"},
		"save_work": {"projectId": "one", "requestId": "edit-3", "id": "task", "expectedVersion": 2, "blocker": ""},
	} {
		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil || result.IsError {
			t.Fatalf("%s: %v %v", name, result, err)
		}
	}
}

func (s *fixtureCaptureService) ListReceipts(_ context.Context, req localcapture.ListReceiptsRequest) (localcapture.ListReceiptsResponse, error) {
	if req.WorkProjectID != "one" || req.Limit != 3 || req.Cursor != "synthetic" {
		return localcapture.ListReceiptsResponse{}, localcapture.ErrConflictSentinel
	}
	return localcapture.ListReceiptsResponse{Receipts: []localcapture.Receipt{{
		ReceiptID: "work_sample", State: localcapture.ReceiptRejected, DeliveryCode: localcapture.DeliveryConflict,
		WorkDraft: json.RawMessage(`{"projectId":"one","title":"Synthetic offline draft"}`),
	}}}, nil
}

func TestWorkOutboxUsesOnlyLocalReceipts(t *testing.T) {
	ctx, session := presenceStdioSession(t, func(http.ResponseWriter, *http.Request) {
		t.Error("local outbox reached backend")
	})
	args := map[string]any{"outbox": true, "projectId": "one", "limit": 3, "cursor": "synthetic"}
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "list_work", Arguments: args})
	if err != nil || result.IsError {
		t.Fatal(result, err)
	}
	data, err := json.Marshal(result.StructuredContent)
	if err != nil || !strings.Contains(string(data), "Synthetic offline draft") || !strings.Contains(string(data), "recovery") {
		t.Fatal("missing recovery details", string(data), err)
	}
	delete(args, "projectId")
	if result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "list_work", Arguments: args}); err != nil || !result.IsError {
		t.Fatal("outbox without scope", result, err)
	}
}

func TestWorkHTTPFailurePolicy(t *testing.T) {
	for _, tc := range []struct {
		status     int
		body, code string
	}{
		{408, "timeout", "SERVICE_UNAVAILABLE"},
		{429, `{"error":{"code":"THROTTLED"}}`, "SERVICE_UNAVAILABLE"},
		{503, `{"error":{"code":"MAINTENANCE"}}`, "SERVICE_UNAVAILABLE"},
		{409, `{"error":{"code":"CONFLICT"}}`, "CONFLICT"},
		{404, "unknown route", "SERVER_INCOMPATIBLE"},
		{200, "invalid revision", "SERVER_INCOMPATIBLE"},
	} {
		t.Run(http.StatusText(tc.status), func(t *testing.T) {
			api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
				fmt.Fprint(w, tc.body)
			}))
			defer api.Close()
			c, err := NewClient(Config{URL: api.URL})
			if err != nil {
				t.Fatal(err)
			}
			err = c.raw(t.Context(), "POST", "/work", nil, "", "", nil)
			var failure *APIError
			if !errors.As(err, &failure) || failure.Code != tc.code {
				t.Fatal("wrong work error", err)
			}
		})
	}
}

func TestWorkSubtasks(t *testing.T) {
	ctx, session := presenceStdioSession(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.RequestURI() {
		case "POST /api/v1/work":
			var body map[string]any
			if json.NewDecoder(r.Body).Decode(&body) != nil || body["parentId"] != "root" || body["projectId"] != "one" || body["id"] != nil {
				t.Error("wrong child creation")
			}
			fmt.Fprint(w, `{"id":"child","parentId":"root","version":1}`)
		case "GET /api/v1/work?parentId=root&projectId=one":
			fmt.Fprint(w, `{"items":[{"id":"child","parentId":"root"}]}`)
		case "GET /api/v1/work?projectId=one&roots=true":
			fmt.Fprint(w, `{"items":[{"id":"root","subtaskCount":2,"completedSubtaskCount":1}]}`)
		default:
			t.Error("unexpected request", r.URL.RequestURI())
		}
	})
	for _, tc := range []struct {
		name string
		args map[string]any
		want string
	}{
		{"save_work", map[string]any{"projectId": "one", "parentId": "root", "requestId": "create", "title": "Child"}, `"parentId":"root"`},
		{"list_work", map[string]any{"projectId": "one", "parentId": "root"}, `"parentId":"root"`},
		{"list_work", map[string]any{"projectId": "one", "roots": true}, `"completedSubtaskCount":1`},
		{"save_work", map[string]any{"projectId": "one", "parentId": "root", "requestId": "edit", "id": "child", "expectedVersion": 1}, ""},
		{"list_work", map[string]any{"projectId": "one", "parentId": "root", "roots": true}, ""},
		{"list_work", map[string]any{"projectId": "one", "parentId": "root", "outbox": true}, ""},
	} {
		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: tc.name, Arguments: tc.args})
		if err != nil || result.IsError != (tc.want == "") {
			t.Fatal(tc, result, err)
		}
		data, err := json.Marshal(result.StructuredContent)
		if err != nil || !strings.Contains(string(data), tc.want) {
			t.Fatal(tc, string(data), err)
		}
	}
}
