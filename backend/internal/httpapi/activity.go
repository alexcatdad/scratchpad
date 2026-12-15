package httpapi

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

type activityEvent struct {
	ID         string `json:"id"`
	Agent      string `json:"agent"`
	SessionID  string `json:"sessionId"`
	Kind       string `json:"kind"`
	OccurredAt string `json:"occurredAt"`
	Tool       string `json:"tool,omitempty"`
}

type activityWarning struct {
	Tool     string   `json:"tool"`
	Count    int      `json:"count"`
	Message  string   `json:"message"`
	EventIDs []string `json:"eventIds"`
}

type activitySummary struct {
	ProjectID string            `json:"projectId"`
	Enabled   bool              `json:"enabled"`
	Events    []activityEvent   `json:"events"`
	Warnings  []activityWarning `json:"warnings"`
}

// Activity reads opt-in evidence and consent from the same snapshot. Warnings
// expire with the evidence and never become permanent knowledge records.
func (s *SSH) Activity() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		options := &sql.TxOptions{ReadOnly: true}
		if s.Store.Engine == "postgres" {
			options.Isolation = sql.LevelRepeatableRead
		}
		tx, err := s.Store.DB.BeginTx(ctx, options)
		if err != nil {
			s.fail(w, err)
			return
		}
		defer func() { _ = tx.Rollback() }()
		if _, err = apiActor(ctx, tx, r, s.Origin); err != nil {
			s.fail(w, err)
			return
		}
		q, err := url.ParseQuery(r.URL.RawQuery)
		projectID := q.Get("projectId")
		if err != nil || len(q) != 1 || len(q["projectId"]) != 1 || !portableID(projectID) {
			Error(w, 400, "VALIDATION_FAILED", "Choose a single project for activity.")
			return
		}
		project, err := projectEntity(ctx, tx, projectID)
		if err != nil {
			s.fail(w, err)
			return
		}
		result := activitySummary{
			ProjectID: projectID, Enabled: objectValue(project, "settings")["agentEvents"] == true,
			Events: []activityEvent{}, Warnings: []activityWarning{},
		}
		if result.Enabled {
			if err = result.load(ctx, tx); err != nil {
				s.fail(w, err)
				return
			}
		}
		JSON(w, http.StatusOK, result)
	}
}

func (a *activitySummary) load(ctx context.Context, tx *sql.Tx) error {
	// Never select text, inputs, errors or tool output into the summary.
	rows, err := tx.QueryContext(ctx, `SELECT id,agent,session_id,kind,occurred_at,
 CASE WHEN length(data->'tool'->>'name') BETWEEN 1 AND 128 THEN data->'tool'->>'name' ELSE '' END,
 COALESCE(CAST(data->'tool'->>'interrupted' AS TEXT),'false') IN ('0','false')
 FROM agent_events WHERE project_id=$1 ORDER BY seq DESC LIMIT 50`, a.ProjectID)
	if err != nil {
		return err
	}
	defer rows.Close()
	failures := map[string][]string{}
	var order []string
	for rows.Next() {
		var event activityEvent
		var uninterrupted bool
		if err = rows.Scan(&event.ID, &event.Agent, &event.SessionID, &event.Kind, &event.OccurredAt, &event.Tool, &uninterrupted); err != nil {
			return err
		}
		if workCredential.MatchString(event.SessionID) {
			event.SessionID = ""
		}
		if !portableID(event.Tool) || workCredential.MatchString(event.Tool) || (event.Kind != "tool_failure" && event.Kind != "permission_denied") {
			event.Tool = ""
		}
		if event.Kind == "tool_failure" && uninterrupted && event.Tool != "" {
			if len(failures[event.Tool]) == 0 {
				order = append(order, event.Tool)
			}
			failures[event.Tool] = append(failures[event.Tool], event.ID)
		}
		a.Events = append(a.Events, event)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	for _, name := range order {
		ids := failures[name]
		if len(ids) >= 2 {
			a.Warnings = append(a.Warnings, activityWarning{
				Tool: name, Count: len(ids), EventIDs: ids,
				Message: fmt.Sprintf("%s failed %d times in the last %d project events. Check the evidence before retrying.", name, len(ids), len(a.Events)),
			})
		}
	}
	return nil
}
