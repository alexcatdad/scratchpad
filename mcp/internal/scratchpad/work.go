package scratchpad

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strconv"

	"github.com/alexcatdad/scratchpad/mcp/internal/localcapture"
	"github.com/alexcatdad/scratchpad/mcp/internal/secretguard"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type WorkEdit struct {
	RequestID       string  `json:"requestId" jsonschema:"Stable ID for this edit. Reuse it and the same fields when retrying."`
	ID              string  `json:"id,omitempty"`
	ParentID        string  `json:"parentId,omitempty" jsonschema:"Create a subtask under this top-level task in the same project."`
	ExpectedVersion *int    `json:"expectedVersion,omitempty"`
	Title           *string `json:"title,omitempty"`
	Status          *string `json:"status,omitempty" jsonschema:"todo, active, blocked or done"`
	Owner           *string `json:"owner,omitempty"`
	Agent           *string `json:"agent,omitempty"`
	SessionID       *string `json:"sessionId,omitempty"`
	Branch          *string `json:"branch,omitempty"`
	Progress        *string `json:"progress,omitempty"`
	Blocker         *string `json:"blocker,omitempty"`
	NextAction      *string `json:"nextAction,omitempty"`
	Verification    *string `json:"verification,omitempty"`
}

func registerWork(s *mcp.Server, c *Client) {
	type Save struct {
		Scope
		WorkEdit
	}
	mcp.AddTool(s, &mcp.Tool{Name: "save_work", Description: "Create a task with title or edit by id and expectedVersion. Supply the author agent and sessionId for handoffs. Pass projectId for offline intake. Reuse requestId on retry."}, func(ctx context.Context, _ *mcp.CallToolRequest, in Save) (*mcp.CallToolResult, any, error) {
		if in.ParentID != "" && (in.ID != "" || in.ExpectedVersion != nil) {
			return nil, nil, errors.New("parentId is only valid when creating a task")
		}
		p, _, err := c.resolve(ctx, in.Scope)
		if err != nil {
			return nil, nil, err
		}
		data, err := json.Marshal(struct {
			ProjectID any `json:"projectId"`
			WorkEdit
		}{p["id"], in.WorkEdit})
		if err != nil {
			return nil, nil, err
		}
		var scan secretguard.Scan
		if _, err = scan.JSON(data); err != nil || len(scan.Findings()) > 0 {
			return nil, nil, errors.New("remove credential-like values before saving work")
		}
		var out any
		err = c.request(ctx, "POST", "/work", json.RawMessage(data), "", &out)
		return nil, out, err
	})
	type List struct {
		Outbox bool `json:"outbox,omitempty" jsonschema:"Show pending and rejected local drafts for an explicit projectId"`
		Scope
		ID       string `json:"id,omitempty"`
		ParentID string `json:"parentId,omitempty" jsonschema:"List direct subtasks of this task."`
		Roots    bool   `json:"roots,omitempty" jsonschema:"List top-level tasks only."`
		Status   string `json:"status,omitempty" jsonschema:"open, todo, active, blocked or done"`
		Cursor   string `json:"cursor,omitempty"`
		Limit    int    `json:"limit,omitempty"`
		History  bool   `json:"history,omitempty"`
	}
	mcp.AddTool(s, &mcp.Tool{Name: "list_work", Description: "List project tasks and handoffs. Use history for earlier versions and nextCursor to page. Use outbox with projectId to recover local drafts."}, func(ctx context.Context, _ *mcp.CallToolRequest, in List) (*mcp.CallToolResult, any, error) {
		if in.Roots && in.ParentID != "" {
			return nil, nil, errors.New("choose roots or parentId, not both")
		}
		if in.Outbox {
			if c.CaptureService == nil || in.ProjectID == "" || in.History || in.Roots || in.ParentID != "" || in.Status != "" || in.ID != "" {
				return nil, nil, errors.New("local outbox requires the capture service and an explicit projectId with optional limit and cursor")
			}
			page, err := c.CaptureService.ListReceipts(ctx, localcapture.ListReceiptsRequest{WorkProjectID: in.ProjectID, Limit: in.Limit, Cursor: in.Cursor})
			if err != nil {
				return nil, nil, err
			}
			return nil, map[string]any{
				"items": page.Receipts, "nextCursor": page.NextCursor,
				"recovery": "Pending edits retry automatically. After restoring authentication, resend the identical workDraft with save-work. For conflicts, compare the current task before saving a reconciled edit with its latest version and a new requestId.",
			}, nil
		}
		p, _, err := c.resolve(ctx, in.Scope)
		if err != nil {
			return nil, nil, err
		}
		id, _ := p["id"].(string)
		if id == "" {
			return nil, nil, errors.New("missing resolved project")
		}
		q := url.Values{"projectId": {id}}
		for k, v := range map[string]string{"id": in.ID, "parentId": in.ParentID, "status": in.Status, "cursor": in.Cursor} {
			if v != "" {
				q.Set(k, v)
			}
		}
		if in.Roots {
			q.Set("roots", "true")
		}
		if in.History {
			q.Set("history", "true")
		}
		if in.Limit != 0 {
			q.Set("limit", strconv.Itoa(in.Limit))
		}
		var out any
		err = c.request(ctx, "GET", "/work?"+q.Encode(), nil, "", &out)
		return nil, out, err
	})
	mcp.AddTool(s, &mcp.Tool{Name: "brief", Description: "Read current project guidance and concurrent open work before starting. Check omissions and follow source IDs."}, func(ctx context.Context, _ *mcp.CallToolRequest, in Scope) (*mcp.CallToolResult, any, error) {
		p, _, err := c.resolve(ctx, in)
		if err != nil {
			return nil, nil, err
		}
		id, _ := p["id"].(string)
		if id == "" {
			return nil, nil, errors.New("missing resolved project")
		}
		var memory, work json.RawMessage
		if err = c.request(ctx, "GET", "/projects/"+url.PathEscape(id)+"/context?version=2&maxChars=8192", nil, "", &memory); err != nil {
			return nil, nil, err
		}
		if err = c.request(ctx, "GET", "/work?projectId="+url.QueryEscape(id)+"&status=open&limit=10&compact=true", nil, "", &work); err != nil {
			return nil, nil, err
		}
		var activity struct {
			Enabled  bool            `json:"enabled"`
			Warnings json.RawMessage `json:"warnings"`
		}
		if err = c.request(ctx, "GET", "/activity?projectId="+url.QueryEscape(id), nil, "", &activity); err != nil {
			return nil, nil, err
		}
		return nil, map[string]any{"memory": memory, "work": work, "activityEnabled": activity.Enabled, "warnings": activity.Warnings}, nil
	})
}
