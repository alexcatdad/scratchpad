package httpapi

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Owner is the assignment. Agent and session describe who submitted this
// revision, separate from the authenticated identity supplied by apiActor.
type workRevision struct {
	ParentID              string `json:"parentId,omitempty"`
	SubtaskCount          int    `json:"subtaskCount,omitempty"`
	CompletedSubtaskCount int    `json:"completedSubtaskCount,omitempty"`
	ID                    string `json:"id"`
	ProjectID             string `json:"projectId"`
	Version               int    `json:"version"`
	Title                 string `json:"title"`
	Status                string `json:"status"`
	Owner                 string `json:"owner"`
	Progress              string `json:"progress"`
	Blocker               string `json:"blocker"`
	NextAction            string `json:"nextAction"`
	Verification          string `json:"verification"`
	Branch                string `json:"branch"`
	Agent                 string `json:"agent"`
	SessionID             string `json:"sessionId"`
	Actor                 struct {
		Kind        string `json:"kind"`
		Fingerprint string `json:"credentialFingerprint"`
	} `json:"actor"`
	CreatedAt       string   `json:"createdAt"`
	UpdatedAt       string   `json:"updatedAt"`
	TruncatedFields []string `json:"truncatedFields,omitempty"`
	seq             int64
	requestHash     string
}

const workFields = `seq,request_hash,id,project_id,version,title,status,owner,progress,blocker,next_action,verification,
 branch,agent,session_id,actor_kind,credential_fingerprint,created_at,updated_at`
const readWork = "SELECT " + workFields + `, COALESCE((SELECT data->>'parentId' FROM entities WHERE kind='work_parent' AND id=w.id),'') FROM work_revisions w`

func (v *workRevision) scan(row interface{ Scan(...any) error }, extra ...any) error {
	fields := []any{&v.seq, &v.requestHash, &v.ID, &v.ProjectID, &v.Version, &v.Title, &v.Status, &v.Owner,
		&v.Progress, &v.Blocker, &v.NextAction, &v.Verification, &v.Branch, &v.Agent, &v.SessionID,
		&v.Actor.Kind, &v.Actor.Fingerprint, &v.CreatedAt, &v.UpdatedAt, &v.ParentID}
	return row.Scan(append(fields, extra...)...)
}

func workStatus(value string) bool {
	return value == "todo" || value == "active" || value == "blocked" || value == "done"
}

func invalidWork() error {
	return &protocolError{"VALIDATION_FAILED", "Invalid work request.", 400}
}

// Reject common credential formats before
// any work revision is committed. A free-form secret can still elude detection.
var workCredential = regexp.MustCompile(`(?i)-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----` +
	`|\b(?:gh[pousr]_|github_pat_|sk-|[sr]k_(?:live|test)_|xox[abeprs]-|tskey-[a-z]+-|npm_|AIza)[a-z0-9_-]{16,}` +
	`|\b(?:AKIA|ASIA)[A-Z0-9]{16}\b|\beyJ[\w-]{8,}\.[\w-]{8,}\.[\w-]{8,}` +
	`|\b(?:bearer|basic)\s+[a-z0-9./_+=-]{16,}|[a-z][a-z0-9+.-]*://[^\s/:@]*:[^\s/@]+@` +
	`|(?:password|passwd|secret|token|api[_-]?key|access[_-]?key|private[_-]?key)["']?\s*[:=]\s*["']?[^\s"',;:]{8,}`)

func (s *SSH) SaveWork() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		actor, err := apiActor(ctx, s.Store.DB, r, s.Origin)
		if err != nil {
			s.fail(w, err)
			return
		}
		if actor["kind"] != "agent" {
			Error(w, 403, "AUTH_INVALID", "Only agents can change work.")
			return
		}
		var body map[string]any
		data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
		if err != nil || DecodeJSONNumbers(data, &body) != nil || !portableID(body["projectId"]) || !portableID(body["requestId"]) {
			s.fail(w, invalidWork())
			return
		}
		for _, raw := range body {
			if value, ok := raw.(string); ok && workCredential.MatchString(value) {
				Error(w, 400, "VALIDATION_FAILED", "Remove credential-like values before saving work.")
				return
			}
		}
		var item workRevision
		err = s.Store.Write(ctx, func(conn *sql.Conn) error {
			actor, err := apiActor(ctx, conn, r, s.Origin)
			if err != nil {
				return err
			}
			return item.save(ctx, conn, r, body, actor)
		})
		if err != nil {
			s.fail(w, err)
			return
		}
		JSON(w, http.StatusOK, item)
	}
}

func (v *workRevision) save(ctx context.Context, conn *sql.Conn, r *http.Request, body, actor map[string]any) error {
	projectID, requestID := stringValue(body, "projectId"), stringValue(body, "requestId")
	if _, err := projectEntity(ctx, conn, projectID); err != nil {
		return err
	}
	// Check the original response before the version precondition. A delayed
	// replay still returns the exact revision it wrote after a handoff.
	payload, err := json.Marshal([]any{body, actor, r.Header.Get("If-Match")})
	if err != nil {
		return invalidWork()
	}
	digest := sha256.Sum256(payload)
	hash := hex.EncodeToString(digest[:])
	err = v.scan(conn.QueryRowContext(ctx, readWork+` WHERE project_id=$1 AND request_id=$2`, projectID, requestID))
	if err == nil {
		if v.requestHash != hash {
			return &protocolError{"CONFLICT", "The request identity has already been used.", 409}
		}
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	now := timestamp(time.Now())
	if parent, child := body["parentId"]; child {
		if _, editing := body["id"]; editing || !portableID(parent) {
			return invalidWork()
		}
		// Links are immutable. Only an existing root in the same project can be a parent.
		var root bool
		if err = conn.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM work_revisions w
 WHERE w.project_id=$1 AND w.id=$2 AND w.version=1
 AND NOT EXISTS(SELECT 1 FROM entities WHERE kind='work_parent' AND id=w.id))`, projectID, parent).Scan(&root); err != nil {
			return err
		}
		if !root {
			return invalidWork()
		}
		v.ParentID = parent.(string)
	}
	if id, editing := body["id"]; editing {
		if !portableID(id) {
			return invalidWork()
		}
		expected, err := expectedVersion(body, r)
		if err != nil {
			return err
		}
		err = v.scan(conn.QueryRowContext(ctx, readWork+` WHERE project_id=$1 AND id=$2 ORDER BY version DESC LIMIT 1`, projectID, id))
		if errors.Is(err, sql.ErrNoRows) {
			return &protocolError{"WORK_NOT_FOUND", "Work item not found.", 404}
		}
		if err != nil {
			return err
		}
		if expected != float64(v.Version) {
			return &versionConflict{v.Version}
		}
		v.Agent, v.SessionID = "", ""
	} else {
		if _, ok := body["expectedVersion"]; ok || r.Header.Get("If-Match") != "" {
			return invalidWork()
		}
		v.ID, err = entityID("work")
		if err != nil {
			return err
		}
		v.ProjectID, v.Status, v.CreatedAt = projectID, "todo", now
	}
	if err = v.apply(body); err != nil {
		return err
	}
	v.Version++
	v.UpdatedAt = now
	v.Actor.Kind = stringValue(actor, "kind")
	v.Actor.Fingerprint = stringValue(actor, "credentialFingerprint")
	// Keep even a full page of items within the private collector frame.
	if data, err := json.Marshal(v); err != nil || len(data) > 32<<10 {
		return invalidWork()
	}
	_, err = conn.ExecContext(ctx, `INSERT INTO work_revisions(
 id,project_id,version,title,status,owner,progress,blocker,next_action,verification,branch,agent,session_id,
 actor_kind,credential_fingerprint,created_at,updated_at,request_id,request_hash)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19)`,
		v.ID, v.ProjectID, v.Version, v.Title, v.Status, v.Owner, v.Progress, v.Blocker, v.NextAction, v.Verification,
		v.Branch, v.Agent, v.SessionID, v.Actor.Kind, v.Actor.Fingerprint, v.CreatedAt, v.UpdatedAt, requestID, hash)
	if err == nil && v.Version == 1 && v.ParentID != "" {
		return insert(ctx, conn, "work_parent", v.ID, map[string]any{"parentId": v.ParentID, "projectId": v.ProjectID})
	}
	return err
}

func (v *workRevision) apply(body map[string]any) error {
	fields := map[string]*string{
		"title": &v.Title, "status": &v.Status, "owner": &v.Owner,
		"progress": &v.Progress, "blocker": &v.Blocker, "nextAction": &v.NextAction, "verification": &v.Verification,
		"branch": &v.Branch, "agent": &v.Agent, "sessionId": &v.SessionID,
	}
	changed := false
	for key, raw := range body {
		switch key {
		case "projectId", "requestId", "id", "parentId", "expectedVersion":
			continue
		}
		field := fields[key]
		value, ok := raw.(string)
		if field == nil || !ok || strings.ContainsRune(value, 0) || len(value) > 8192 {
			return invalidWork()
		}
		*field = strings.TrimSpace(value)
		if key != "agent" && key != "sessionId" {
			changed = true
		}
	}
	if !changed || v.Title == "" || !workStatus(v.Status) || len(v.Title) > 512 || len(v.Owner) > 256 || len(v.Branch) > 512 || len(v.Agent) > 128 || len(v.SessionID) > 512 {
		return invalidWork()
	}
	return nil
}

func (v *workRevision) compact() {
	for _, field := range []struct {
		name  string
		value *string
	}{
		{"title", &v.Title}, {"owner", &v.Owner}, {"branch", &v.Branch}, {"progress", &v.Progress},
		{"blocker", &v.Blocker}, {"nextAction", &v.NextAction}, {"verification", &v.Verification},
	} {
		if text, cut := compactText(*field.value, 120); cut {
			*field.value = text
			v.TruncatedFields = append(v.TruncatedFields, field.name)
		}
	}
}

// Snapshot pagination keeps both the item and its original position if a
// concurrent handoff appends a revision after the first page was read.
type workCursor struct {
	Snapshot int64
	Before   int64
	Scope    [32]byte
}

func workPage(q url.Values) (workCursor, int, error) {
	for name, values := range q {
		if len(values) != 1 || values[0] == "" {
			return workCursor{}, 0, invalidWork()
		}
		switch name {
		case "id", "projectId", "parentId":
			if !portableID(values[0]) {
				return workCursor{}, 0, invalidWork()
			}
		case "status":
			if values[0] != "open" && !workStatus(values[0]) {
				return workCursor{}, 0, invalidWork()
			}
		case "history", "compact", "roots":
			if values[0] != "true" && values[0] != "false" {
				return workCursor{}, 0, invalidWork()
			}
		case "cursor", "limit":
		default:
			return workCursor{}, 0, invalidWork()
		}
	}
	if q.Get("roots") == "true" && (q.Has("parentId") || q.Get("history") == "true") {
		return workCursor{}, 0, invalidWork()
	}
	limit := 50
	if q.Has("limit") {
		n, err := strconv.Atoi(q.Get("limit"))
		if err != nil || n < 1 || n > 100 {
			return workCursor{}, 0, invalidWork()
		}
		limit = n
	}
	raw := q.Get("cursor")
	q.Del("limit")
	q.Del("cursor")
	scope := sha256.Sum256([]byte(q.Encode()))
	cursor := workCursor{Scope: scope}
	if raw != "" {
		data, err := base64.RawURLEncoding.DecodeString(raw)
		cursor = workCursor{}
		if err != nil || json.Unmarshal(data, &cursor) != nil || cursor.Scope != scope || cursor.Before < 1 || cursor.Snapshot < cursor.Before {
			return workCursor{}, 0, invalidWork()
		}
	}
	return cursor, limit, nil
}

func (s *SSH) WorkList() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		if _, err := apiActor(ctx, s.Store.DB, r, s.Origin); err != nil {
			s.fail(w, err)
			return
		}
		query, err := url.ParseQuery(r.URL.RawQuery)
		cursor, limit, pageErr := workPage(query)
		if err != nil || pageErr != nil {
			s.fail(w, invalidWork())
			return
		}
		if cursor.Snapshot == 0 {
			// The newest matching row is not a safe bound. A newer nonmatching
			// status may have already superseded an older matching revision.
			err = s.Store.DB.QueryRowContext(ctx, `SELECT COALESCE(MAX(seq),0) FROM work_revisions`).Scan(&cursor.Snapshot)
			if err != nil {
				s.fail(w, err)
				return
			}
		}
		// Eliminate superseded versions before filtering by status, otherwise
		// a completed task would reappear in its last active state.
		rows, err := s.Store.DB.QueryContext(ctx, `WITH links AS (
 SELECT id AS child_id, data->>'parentId' AS parent_id FROM entities WHERE kind='work_parent'
 ), totals AS (
 SELECT parent_id AS root_id, COUNT(*) AS total, SUM(CASE WHEN c.status='done' THEN 1 ELSE 0 END) AS completed
 FROM links JOIN work_revisions c ON c.id=child_id
 WHERE ($1='' OR c.project_id=$1) AND c.seq<=$6 AND $5<>'true'
 AND NOT EXISTS(SELECT 1 FROM work_revisions n WHERE n.id=c.id AND n.version>c.version AND n.seq<=$6)
 GROUP BY parent_id
 )
 SELECT `+workFields+`, COALESCE(parent_id,''),COALESCE(total,0),COALESCE(completed,0)
 FROM work_revisions w LEFT JOIN links ON child_id=w.id LEFT JOIN totals ON root_id=w.id
 WHERE ($8='' OR parent_id=$8) AND ($9<>'true' OR child_id IS NULL)
 AND ($1='' OR project_id=$1) AND ($2='' OR id=$2)
 AND ($3='' OR status=$3 OR ($3='open' AND (status<>'done' OR ($9='true' AND total>completed))))
 AND (CAST($4 AS BIGINT)=0 OR seq<$4) AND seq<=$6
 AND ($5='true' OR NOT EXISTS (
   SELECT 1 FROM work_revisions n WHERE n.id=w.id AND n.version>w.version AND n.seq<=$6))
 ORDER BY seq DESC LIMIT $7`, query.Get("projectId"), query.Get("id"), query.Get("status"), cursor.Before, query.Get("history"), cursor.Snapshot, limit+1, query.Get("parentId"), query.Get("roots"))
		if err != nil {
			s.fail(w, err)
			return
		}
		defer rows.Close()
		items := []workRevision{}
		result := map[string]any{}
		for rows.Next() {
			if len(items) == limit {
				data, _ := json.Marshal(cursor)
				result["nextCursor"] = base64.RawURLEncoding.EncodeToString(data)
				break
			}
			var item workRevision
			if err = item.scan(rows, &item.SubtaskCount, &item.CompletedSubtaskCount); err != nil {
				s.fail(w, err)
				return
			}
			cursor.Before = item.seq
			if query.Get("compact") == "true" {
				item.compact()
			}
			items = append(items, item)
		}
		if err = rows.Err(); err != nil {
			s.fail(w, err)
			return
		}
		result["items"] = items
		JSON(w, 200, result)
	}
}
