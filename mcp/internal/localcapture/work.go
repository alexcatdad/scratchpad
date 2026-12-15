package localcapture

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/alexcatdad/scratchpad/mcp/internal/secretguard"
)

// Work edits are versioned server mutations. Persist the original body and
// request ID so even an ambiguous response can only replay the same revision.
// Older collectors ignore this independent outbox.
type queuedWork struct {
	Receipt  Receipt
	Route    string
	Digest   string
	Body     json.RawMessage
	Result   json.RawMessage
	Failure  string
	Attempts int
}

func (s *Store) workRoute(c ServiceConfiguration) string {
	return s.digest("work\x00" + canonicalURL(c.ServerURL) + "\x00" + c.CredentialFingerprint)
}

func (s *Store) workStatus(status *ServiceStatus) error {
	c, err := s.configuration()
	if err != nil {
		return err
	}
	configured := validServiceConfiguration(c)
	status.Configured = &configured
	return s.db.QueryRow(`SELECT COUNT(*) FILTER(WHERE state='pending' AND route=?1),
 COUNT(*) FILTER(WHERE state='pending' AND route<>?1),
 COUNT(*) FILTER(WHERE state='rejected') FROM work_outbox`, s.workRoute(c)).Scan(&status.PendingWork, &status.HeldWork, &status.RejectedWork)
}

func (s *Store) lookupWork(id string) (queuedWork, error) {
	var blob []byte
	err := s.db.QueryRow("SELECT envelope FROM work_outbox WHERE receipt=?", id).Scan(&blob)
	if errors.Is(err, sql.ErrNoRows) {
		return queuedWork{}, ErrReceiptNotFoundSentinel
	}
	if err != nil {
		return queuedWork{}, ErrStorageFailedSentinel
	}
	return s.openWork(id, blob)
}

func (s *Store) openWork(id string, blob []byte) (queuedWork, error) {
	plain, err := decrypt(s.aead, id, blob)
	if err != nil {
		return queuedWork{}, ErrKeyUnavailableSentinel
	}
	defer clear(plain)
	var q queuedWork
	if json.Unmarshal(plain, &q) != nil || q.Receipt.ReceiptID != id {
		return queuedWork{}, ErrStorageFailedSentinel
	}
	return q, nil
}

// Work bodies are encrypted, so check project scope after decryption. Keep
// even a full page of maximum-size edits comfortably below the IPC limit.
func (s *Store) listWork(ctx context.Context, req ListReceiptsRequest) (ListReceiptsResponse, error) {
	out := ListReceiptsResponse{Receipts: []Receipt{}}
	c, err := s.configuration()
	if err != nil {
		return out, err
	}
	if !validServiceConfiguration(c) {
		return out, ErrNotConfiguredSentinel
	}
	limit := req.Limit
	if limit <= 0 || limit > 10 {
		limit = 10
	}
	route := s.workRoute(c)
	rows, err := s.db.QueryContext(ctx, `SELECT receipt, envelope FROM work_outbox
		WHERE route=? AND state IN ('pending','rejected') AND receipt>?
		ORDER BY receipt`, route, req.Cursor)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var blob []byte
		if rows.Scan(&id, &blob) != nil {
			return out, ErrStorageFailedSentinel
		}
		q, err := s.openWork(id, blob)
		if err != nil {
			return out, err
		}
		var edit struct {
			ProjectID string `json:"projectId"`
		}
		if q.Route != route || json.Unmarshal(q.Body, &edit) != nil {
			return out, ErrStorageFailedSentinel
		}
		if edit.ProjectID != req.WorkProjectID {
			continue
		}
		if len(out.Receipts) == limit {
			out.NextCursor = out.Receipts[limit-1].ReceiptID
			break
		}
		q.Receipt.WorkDraft, q.Receipt.WorkAttempts = q.Body, q.Attempts
		out.Receipts = append(out.Receipts, q.Receipt)
	}
	return out, rows.Err()
}

func (s *Store) saveWork(q queuedWork, next int64, insert bool) error {
	plain, err := json.Marshal(q)
	if err != nil {
		return ErrStorageFailedSentinel
	}
	defer clear(plain)
	blob, err := encrypt(s.aead, q.Receipt.ReceiptID, plain)
	if err != nil {
		return err
	}
	if insert {
		_, err = s.db.Exec("INSERT INTO work_outbox(receipt,route,state,next_ns,envelope) VALUES(?,?,?,?,?) ON CONFLICT(receipt) DO NOTHING", q.Receipt.ReceiptID, q.Route, q.Receipt.State, next, blob)
	} else {
		var result sql.Result
		result, err = s.db.Exec("UPDATE work_outbox SET state=?,next_ns=?,envelope=? WHERE receipt=? AND route=?", q.Receipt.State, next, blob, q.Receipt.ReceiptID, q.Route)
		if err == nil {
			if n, e := result.RowsAffected(); e != nil || n != 1 {
				return ErrStorageFailedSentinel
			}
		}
	}
	if err != nil {
		return ErrStorageFailedSentinel
	}
	return nil
}

func (r *Runtime) acceptWork(body json.RawMessage) (string, error) {
	var edit struct {
		ProjectID       string `json:"projectId"`
		RequestID       string `json:"requestId"`
		ID              string `json:"id"`
		ExpectedVersion *int   `json:"expectedVersion"`
		Title           string `json:"title"`
	}
	var scan secretguard.Scan
	if len(body) > 64<<10 || json.Unmarshal(body, &edit) != nil || strings.TrimSpace(edit.ProjectID) == "" || strings.TrimSpace(edit.RequestID) == "" ||
		(edit.ID == "" && (edit.ExpectedVersion != nil || strings.TrimSpace(edit.Title) == "")) ||
		(edit.ID != "" && (edit.ExpectedVersion == nil || *edit.ExpectedVersion < 1)) {
		return "", ErrConflictSentinel
	}
	if _, err := scan.JSON(body); err != nil || len(scan.Findings()) != 0 {
		return "", ErrConflictSentinel
	}
	r.intakeMu.Lock()
	defer r.intakeMu.Unlock()
	r.mu.Lock()
	stopped, quiescing, available := r.stopped, r.quiescing, r.storageAvailable
	r.mu.Unlock()
	switch {
	case stopped:
		return "", ErrServiceStoppedSentinel
	case quiescing:
		return "", ErrServiceQuiescingSentinel
	case !available:
		return "", ErrStorageFailedSentinel
	}
	r.configMu.RLock()
	defer r.configMu.RUnlock()
	c, err := r.store.configuration()
	if err != nil {
		return "", err
	}
	if !validServiceConfiguration(c) {
		return "", ErrNotConfiguredSentinel
	}
	route := r.store.workRoute(c)
	key, _ := json.Marshal([]string{route, edit.ProjectID, edit.RequestID})
	id := "work_" + r.store.digest(string(key))
	q := queuedWork{Receipt: Receipt{ReceiptID: id, State: ReceiptPending, AcceptedAt: time.Now().UTC().Format(time.RFC3339Nano)}, Route: route, Body: body, Digest: r.store.digest(string(body))}
	// Only a deliberate, identical resubmission can reopen an auth rejection.
	// Intake is serialized and the worker never processes rejected rows.
	previous, err := r.store.lookupWork(id)
	if err == nil && previous.Route == route && previous.Digest == q.Digest &&
		previous.Receipt.State == ReceiptRejected && (previous.Receipt.DeliveryCode == DeliveryAuthentication || previous.Receipt.DeliveryCode == DeliveryCredentialChanged) {
		q.Receipt.AcceptedAt = previous.Receipt.AcceptedAt
		return id, r.store.saveWork(q, 0, false)
	}
	if err != nil && !errors.Is(err, ErrReceiptNotFoundSentinel) {
		return "", err
	}
	return id, r.store.saveWork(q, 0, true)
}

func (r *Runtime) saveWork(ctx context.Context, body json.RawMessage) (OnlineResponse, error) {
	if _, ok := r.adapter.(OnlineAdapter); !ok {
		return OnlineResponse{}, ErrUnknownOperationSentinel
	}
	// Match the server's object-key order independence while preserving exact
	// numbers, empty fields and the expected version on every replay.
	var fields map[string]json.RawMessage
	if len(body) > 64<<10 || json.Unmarshal(body, &fields) != nil {
		return OnlineResponse{ErrorCode: "VALIDATION_FAILED"}, nil
	}
	body, err := json.Marshal(fields)
	if err != nil {
		return OnlineResponse{}, ErrConflictSentinel
	}
	digest := r.store.digest(string(body))
	id, err := r.acceptWork(body)
	if err != nil {
		r.markStorageFailure(err)
		return OnlineResponse{}, err
	}
	select {
	case r.wake <- struct{}{}:
	default:
	}
	timer := time.NewTimer(FastConfirmWait)
	defer timer.Stop()
	poll := time.NewTicker(20 * time.Millisecond)
	defer poll.Stop()
	for {
		q, err := r.store.lookupWork(id)
		if err != nil {
			r.markStorageFailure(err)
			return OnlineResponse{}, err
		}
		if q.Digest != digest {
			return OnlineResponse{ErrorCode: "CONFLICT"}, nil
		}
		if q.Failure != "" {
			return OnlineResponse{ErrorCode: q.Failure}, nil
		}
		if q.Receipt.State == ReceiptPending && q.Attempts == 0 {
			select {
			case <-poll.C:
				continue
			case <-timer.C:
			case <-ctx.Done():
			}
		}
		out := map[string]json.RawMessage{}
		if q.Receipt.State == ReceiptDelivered {
			if json.Unmarshal(q.Result, &out) != nil || out == nil {
				return OnlineResponse{}, ErrStorageFailedSentinel
			}
			out["outcome"], _ = json.Marshal(OutcomeDelivered)
		} else {
			out["outcome"], _ = json.Marshal(OutcomeSavedPending)
		}
		out["receipt"], err = json.Marshal(q.Receipt)
		if err != nil {
			return OnlineResponse{}, ErrStorageFailedSentinel
		}
		data, err := json.Marshal(out)
		return OnlineResponse{Body: data}, err
	}
}

// Only the serialized worker sends edits. The configuration barrier prevents a
// rebind during delivery, and the route check excludes other accounts' rows.
func (r *Runtime) deliverWork(ctx context.Context) error {
	adapter, ok := r.adapter.(OnlineAdapter)
	if !ok || !r.workMu.TryLock() {
		return nil
	}
	defer r.workMu.Unlock()
	r.mu.Lock()
	blocked := r.stopped || r.paused || r.quiescing || !r.storageAvailable
	r.mu.Unlock()
	if blocked {
		return nil
	}
	c, err := r.store.configuration()
	if err != nil || !validServiceConfiguration(c) {
		return err
	}
	route := r.store.workRoute(c)
	var id string
	err = r.store.db.QueryRow("SELECT receipt FROM work_outbox WHERE route=? AND state='pending' AND next_ns<=? ORDER BY rowid LIMIT 1", route, time.Now().UnixNano()).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return ErrStorageFailedSentinel
	}
	q, err := r.store.lookupWork(id)
	if err != nil {
		return err
	}
	if q.Route != route || q.Receipt.State != ReceiptPending || len(q.Body) == 0 {
		return ErrStorageFailedSentinel
	}
	deliver, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	response, sendErr := adapter.OnlineRequest(deliver, Binding{ServerURL: c.ServerURL, CredentialFingerprint: c.CredentialFingerprint, PublicKeyPath: c.PublicKeyPath, SigningKeyPath: c.SigningKeyPath, SSHAgentSocket: c.SSHAgentSocket}, OnlineRequest{Method: "POST", Path: "/work", Body: q.Body})
	now := time.Now().UTC()
	next := now.Add(ReceiptRetention)
	q.Attempts++
	q.Receipt.NextAttemptAt = ""
	q.Receipt.DeliveryCode = ""
	code := response.ErrorCode
	if sendErr != nil {
		failure, _ := classifyFailure(sendErr, DeliveryConnectivity, true)
		switch failure {
		case DeliveryConnectivity:
			code = "UNAVAILABLE"
		case DeliveryAuthentication:
			code = "AUTH_INVALID"
		case DeliveryProjectAmbiguous:
			code = "PROJECT_IDENTITY_REQUIRED"
		default:
			code = strings.ToUpper(string(failure))
		}
	}
	switch code {
	case "UNAVAILABLE", "DATABASE_NOT_READY", "RATE_LIMITED", "SERVICE_UNAVAILABLE":
		next = now.Add(min(r.timeRetryMax, r.retryMin<<min(q.Attempts-1, 10)))
		q.Receipt.NextAttemptAt = next.Format(time.RFC3339Nano)
		q.Receipt.DeliveryCode = DeliveryConnectivity
	case "":
		var revision struct {
			ID        string `json:"id"`
			ProjectID string `json:"projectId"`
			Version   int    `json:"version"`
			UpdatedAt string `json:"updatedAt"`
		}
		var original struct {
			ID              string `json:"id"`
			ProjectID       string `json:"projectId"`
			ExpectedVersion int    `json:"expectedVersion"`
		}
		if json.Unmarshal(response.Body, &revision) != nil || json.Unmarshal(q.Body, &original) != nil || revision.ID == "" || revision.ProjectID != original.ProjectID || revision.Version != original.ExpectedVersion+1 || (original.ID != "" && revision.ID != original.ID) {
			q.Receipt.State, q.Receipt.DeliveryCode, q.Failure = ReceiptRejected, DeliveryServerIncompatible, "SERVER_INCOMPATIBLE"
			break
		}
		q.Receipt.State = ReceiptDelivered
		q.Receipt.WorkID, q.Receipt.WorkVersion = revision.ID, revision.Version
		q.Receipt.CentralProjectID, q.Receipt.ServerRecordedAt = revision.ProjectID, revision.UpdatedAt
		q.Result = response.Body
	default:
		q.Receipt.State, q.Receipt.DeliveryCode, q.Failure = ReceiptRejected, DeliveryServerRejected, code
		switch code {
		case "CONFLICT":
			q.Receipt.DeliveryCode = DeliveryConflict
		case "AUTH_REQUIRED", "AUTH_INVALID", "AUTH_CHALLENGE_EXPIRED", "AUTH_CHALLENGE_USED":
			q.Receipt.DeliveryCode = DeliveryAuthentication
		case "CREDENTIAL_CHANGED":
			q.Receipt.DeliveryCode = DeliveryCredentialChanged
		case "PROJECT_IDENTITY_REQUIRED":
			q.Receipt.DeliveryCode = DeliveryProjectAmbiguous
		case "SERVER_INCOMPATIBLE":
			q.Receipt.DeliveryCode = DeliveryServerIncompatible
		}
	}
	if q.Receipt.State == ReceiptDelivered || recoverableDeliveryCode(q.Receipt.DeliveryCode) {
		r.noteConnection(q.Receipt.DeliveryCode, sendErr)
	}
	if q.Receipt.State == ReceiptDelivered {
		q.Body = nil
	}
	return r.store.saveWork(q, next.UnixNano(), false)
}
