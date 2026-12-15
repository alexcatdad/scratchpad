package localcapture

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

type workAdapter struct {
	*testAdapter
	post func(Binding, OnlineRequest) (OnlineResponse, error)
}

func (a *workAdapter) OnlineRequest(_ context.Context, b Binding, req OnlineRequest) (OnlineResponse, error) {
	return a.post(b, req)
}

func workRuntime(t *testing.T, path string, keys *testKeys, post func(Binding, OnlineRequest) (OnlineResponse, error)) *Runtime {
	t.Helper()
	a := &testAdapter{identity: testIdentity()}
	r, _ := testDeferredRuntime(t, path, keys, a)
	r.adapter = &workAdapter{a, post}
	return r
}

func TestOfflineWorkSurvivesRestartAndRespectsBinding(t *testing.T) {
	ctx := context.Background()
	keys := &testKeys{}
	path := filepath.Join(t.TempDir(), "queue.sqlite")
	req := OnlineRequest{Method: "POST", Path: "/work", Body: json.RawMessage(`{"blocker":"","expectedVersion":2,"id":"w1","progress":"Synthetic local progress","projectId":"p","requestId":"req"}`)}
	offline := workRuntime(t, path, keys, func(_ Binding, _ OnlineRequest) (OnlineResponse, error) {
		return OnlineResponse{}, &DeliveryFailure{Code: DeliveryConnectivity, Retryable: true}
	})
	if err := offline.PauseDelivery(ctx); err != nil {
		t.Fatal(err)
	}
	short, cancel := context.WithTimeout(ctx, 10*time.Millisecond)
	defer cancel()
	response, err := offline.OnlineRequest(short, req)
	if err != nil {
		t.Fatal(err)
	}
	var saved struct {
		Outcome Outcome `json:"outcome"`
		Receipt Receipt `json:"receipt"`
	}
	if json.Unmarshal(response.Body, &saved) != nil || saved.Outcome != OutcomeSavedPending || saved.Receipt.State != ReceiptPending || saved.Receipt.WorkID != "" || saved.Receipt.ReceiptID == "" {
		t.Fatalf("unconfirmed work returned %s", response.Body)
	}
	if err := offline.ResumeDelivery(ctx); err != nil {
		t.Fatal(err)
	}
	if err := offline.deliverWork(ctx); err != nil {
		t.Fatal(err)
	}
	receipt, err := offline.LookupReceipt(ctx, saved.Receipt.ReceiptID)
	if err != nil || receipt.DeliveryCode != DeliveryConnectivity || receipt.NextAttemptAt == "" {
		t.Fatalf("receipt=%#v err=%v", receipt, err)
	}
	offline.Close()
	raw, err := os.ReadFile(path)
	if err != nil || strings.Contains(string(raw), "Synthetic local progress") {
		t.Fatalf("encrypted queue: %v", err)
	}
	calls := 0
	online := workRuntime(t, path, keys, func(b Binding, sent OnlineRequest) (OnlineResponse, error) {
		calls++
		if b.CredentialFingerprint != "SHA256:synthetic" || b.ServerURL != "https://scratchpad.invalid" || sent.Path != "/work" || sent.Method != "POST" || string(sent.Body) != string(req.Body) {
			t.Fatalf("unexpected binding=%#v edit=%+v", b, sent)
		}
		return OnlineResponse{Body: json.RawMessage(`{"id":"w1","projectId":"p","version":3,"updatedAt":"2026-10-10T00:00:00Z"}`)}, nil
	})
	config, err := online.GetConfiguration(ctx)
	if err != nil {
		t.Fatal(err)
	}
	changed := config
	changed.CredentialFingerprint = "SHA256:other"
	if err := online.SetConfiguration(ctx, changed); err != nil {
		t.Fatal(err)
	}
	time.Sleep(25 * time.Millisecond)
	if err := online.deliverWork(ctx); err != nil || calls != 0 {
		t.Fatalf("delivered after rebind: %v", err)
	}
	status, err := online.Status(ctx)
	if err != nil || status.HeldWork != 1 || status.PendingWork != 0 {
		t.Fatalf("status=%#v err=%v", status, err)
	}
	if err := online.SetConfiguration(ctx, config); err != nil {
		t.Fatal(err)
	}
	if err := online.deliverWork(ctx); err != nil || calls != 1 {
		t.Fatalf("delivery count %d err=%v", calls, err)
	}
	receipt, err = online.LookupReceipt(ctx, saved.Receipt.ReceiptID)
	if err != nil || receipt.WorkID != "w1" || receipt.WorkVersion != 3 || receipt.State != ReceiptDelivered {
		t.Fatalf("delivered=%#v err=%v", receipt, err)
	}
	req.Body = json.RawMessage(`{"projectId":"p","requestId":"req","id":"w1","expectedVersion":2,"progress":"Synthetic local progress","blocker":""}`)
	replay, err := online.OnlineRequest(ctx, req)
	if err != nil || json.Unmarshal(replay.Body, &saved) != nil || saved.Outcome != OutcomeDelivered || !strings.Contains(string(replay.Body), `"version":3`) {
		t.Fatalf("replay=%s err=%v", replay.Body, err)
	}
	req.Body = json.RawMessage(strings.Replace(string(req.Body), "Synthetic local progress", "changed", 1))
	if conflict, err := online.OnlineRequest(ctx, req); err != nil || conflict.ErrorCode != "CONFLICT" {
		t.Fatalf("id reused for different content: %#v %v", conflict, err)
	}
	if err := online.deliverWork(ctx); err != nil || calls != 1 {
		t.Fatalf("duplicate delivery count=%d err=%v", calls, err)
	}
}

func TestWorkConflictsAreTerminalAndSecretsNeverQueued(t *testing.T) {
	ctx := context.Background()
	calls := 0
	r := workRuntime(t, filepath.Join(t.TempDir(), "queue.sqlite"), &testKeys{}, func(_ Binding, _ OnlineRequest) (OnlineResponse, error) {
		calls++
		return OnlineResponse{ErrorCode: "CONFLICT"}, nil
	})
	for _, body := range []string{
		`{"projectId":"p","requestId":"x","id":"w1","title":"missing version"}`,
		`{"projectId":"p","requestId":"x","title":"` + syntheticToken + `"}`,
		`{"projectId":"p","requestId":"x","expectedVersion":1,"title":"bad create"}`,
	} {
		if _, err := r.acceptWork(json.RawMessage(body)); !errors.Is(err, ErrConflictSentinel) {
			t.Fatalf("invalid intake: %v", err)
		}
	}
	req := OnlineRequest{Method: "POST", Path: "/work", Body: json.RawMessage(`{"expectedVersion":1,"id":"w1","projectId":"p","requestId":"req","title":"Versioned"}`)}
	id, err := r.acceptWork(req.Body)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := r.deliverWork(ctx); err != nil {
			t.Fatal(err)
		}
	}
	status, err := r.Status(ctx)
	if err != nil || status.PendingWork != 0 || status.RejectedWork != 1 || calls != 1 {
		t.Fatalf("calls=%d status=%#v err=%v", calls, status, err)
	}
	receipt, err := r.LookupReceipt(ctx, id)
	if err != nil || receipt.State != ReceiptRejected || receipt.DeliveryCode != DeliveryConflict {
		t.Fatalf("conflict=%#v err=%v", receipt, err)
	}
	if out, err := r.OnlineRequest(ctx, req); err != nil || out.ErrorCode != "CONFLICT" {
		t.Fatalf("replay of conflict: %#v %v", out, err)
	}
}

func TestWorkOutboxAuthRecovery(t *testing.T) {
	ctx := t.Context()
	calls := 0
	r := workRuntime(t, filepath.Join(t.TempDir(), "queue.sqlite"), &testKeys{}, func(_ Binding, sent OnlineRequest) (OnlineResponse, error) {
		calls++
		if calls == 1 {
			return OnlineResponse{ErrorCode: "AUTH_REQUIRED"}, nil
		}
		if !strings.Contains(string(sent.Body), "synthetic draft") {
			t.Fatal("original draft changed")
		}
		return OnlineResponse{Body: json.RawMessage(`{"id":"task","projectId":"p","version":1}`)}, nil
	})
	body := json.RawMessage(`{"projectId":"p","requestId":"req","title":"synthetic draft"}`)
	id, err := r.acceptWork(body)
	if err != nil || r.deliverWork(ctx) != nil {
		t.Fatal("initial delivery failed", err)
	}
	list := ListReceiptsRequest{WorkProjectID: "p", Limit: 1}
	page, err := r.ListReceipts(ctx, list)
	if err != nil || len(page.Receipts) != 1 || string(page.Receipts[0].WorkDraft) != string(body) ||
		page.Receipts[0].DeliveryCode != DeliveryAuthentication || page.Receipts[0].WorkAttempts != 1 {
		t.Fatal("missing recovery details", page, err)
	}
	c, err := r.GetConfiguration(ctx)
	if err != nil {
		t.Fatal(err)
	}
	other := c
	other.CredentialFingerprint = "SHA256:other"
	if err := r.SetConfiguration(ctx, other); err != nil {
		t.Fatal(err)
	}
	if hidden, err := r.ListReceipts(ctx, list); err != nil || len(hidden.Receipts) != 0 {
		t.Fatal("other credential could list drafts", err)
	}
	if _, err := r.LookupReceipt(ctx, id); !errors.Is(err, ErrReceiptNotFoundSentinel) {
		t.Fatal("receipt crossed credentials", err)
	}
	if err := r.SetConfiguration(ctx, c); err != nil {
		t.Fatal(err)
	}
	changed := json.RawMessage(strings.Replace(string(body), "draft", "change", 1))
	if out, err := r.OnlineRequest(ctx, OnlineRequest{Method: "POST", Path: "/work", Body: changed}); err != nil || out.ErrorCode != "CONFLICT" {
		t.Fatal("changed edit replaced rejected draft", err)
	}
	if err := r.deliverWork(ctx); err != nil || calls != 1 {
		t.Fatal("unexpected retry", err)
	}
	if replay, err := r.acceptWork(page.Receipts[0].WorkDraft); err != nil || replay != id {
		t.Fatal("retry changed receipt", err)
	}
	if err := r.deliverWork(ctx); err != nil || calls != 2 {
		t.Fatal("retry not sent", err)
	}
	if receipt, err := r.LookupReceipt(ctx, id); err != nil || receipt.State != ReceiptDelivered {
		t.Fatal("retry not confirmed", err)
	}
	if delivered, err := r.ListReceipts(ctx, list); err != nil || len(delivered.Receipts) != 0 {
		t.Fatal("delivered draft remained in outbox", err)
	}
}

func TestWorkOutboxPagesOnlyRequestedProject(t *testing.T) {
	r := workRuntime(t, filepath.Join(t.TempDir(), "queue.sqlite"), &testKeys{}, nil)
	for i, p := range []string{"p", "other", "p"} {
		_, err := r.acceptWork(json.RawMessage(`{"projectId":"` + p + `","requestId":"` + strconv.Itoa(i) + `","title":"synthetic draft"}`))
		if err != nil {
			t.Fatal(err)
		}
	}
	list := ListReceiptsRequest{WorkProjectID: "p", Limit: 1}
	for i := range 2 {
		page, err := r.ListReceipts(t.Context(), list)
		if err != nil || len(page.Receipts) != 1 || strings.Contains(string(page.Receipts[0].WorkDraft), "other") ||
			page.Receipts[0].ReceiptID == list.Cursor || (page.NextCursor != "") != (i == 0) {
			t.Fatal("invalid outbox page", page, err)
		}
		list.Cursor = page.NextCursor
	}
}

func TestWorkAdapterFailuresPreserveClassification(t *testing.T) {
	for failure, code := range map[DeliveryCode]string{
		DeliveryAuthentication:     "AUTH_INVALID",
		DeliveryCredentialChanged:  "CREDENTIAL_CHANGED",
		DeliveryServerIncompatible: "SERVER_INCOMPATIBLE",
		DeliveryConflict:           "CONFLICT",
		DeliveryServerRejected:     "SERVER_REJECTED",
		DeliveryProjectAmbiguous:   "PROJECT_IDENTITY_REQUIRED",
	} {
		t.Run(string(failure), func(t *testing.T) {
			r := workRuntime(t, filepath.Join(t.TempDir(), "queue.sqlite"), &testKeys{}, func(Binding, OnlineRequest) (OnlineResponse, error) {
				return OnlineResponse{}, &DeliveryFailure{Code: failure}
			})
			body := json.RawMessage(`{"projectId":"p","requestId":"req","title":"synthetic"}`)
			id, err := r.acceptWork(body)
			if err != nil || r.deliverWork(t.Context()) != nil {
				t.Fatal("delivery failed", err)
			}
			edit, err := r.store.lookupWork(id)
			if err != nil || edit.Failure != code || edit.Receipt.State != ReceiptRejected || edit.Receipt.DeliveryCode != failure || edit.Receipt.NextAttemptAt != "" {
				t.Fatal("wrong delivery failure", edit, err)
			}
			if _, err := r.acceptWork(body); err != nil {
				t.Fatal(err)
			}
			receipt, err := r.LookupReceipt(t.Context(), id)
			if err != nil || (receipt.State == ReceiptPending) != (failure == DeliveryAuthentication || failure == DeliveryCredentialChanged) {
				t.Fatal("unexpected replay outcome", receipt, err)
			}
		})
	}
}

func TestWorkRateLimitBackoff(t *testing.T) {
	calls := 0
	r := workRuntime(t, filepath.Join(t.TempDir(), "queue.sqlite"), &testKeys{}, func(Binding, OnlineRequest) (OnlineResponse, error) {
		calls++
		code := "RATE_LIMITED"
		if calls > 1 {
			code = "SERVICE_UNAVAILABLE"
		}
		return OnlineResponse{ErrorCode: code}, nil
	})
	r.retryMin, r.timeRetryMax = time.Minute, 2*time.Minute
	id, err := r.acceptWork(json.RawMessage(`{"projectId":"p","requestId":"req","title":"synthetic"}`))
	if err != nil {
		t.Fatal(err)
	}
	for i, delay := range []time.Duration{time.Minute, 2 * time.Minute, 2 * time.Minute} {
		if _, err := r.store.db.Exec("UPDATE work_outbox SET next_ns=0 WHERE receipt=?", id); err != nil {
			t.Fatal(err)
		}
		before := time.Now()
		for range 2 {
			if err := r.deliverWork(t.Context()); err != nil {
				t.Fatal(err)
			}
		}
		receipt, err := r.LookupReceipt(t.Context(), id)
		if err != nil || calls != i+1 || receipt.State != ReceiptPending || receipt.DeliveryCode != DeliveryConnectivity {
			t.Fatal("unexpected delivery", calls, receipt, err)
		}
		next, err := time.Parse(time.RFC3339Nano, receipt.NextAttemptAt)
		if err != nil || next.Before(before.Add(delay)) || next.After(time.Now().Add(delay)) {
			t.Fatal("wrong backoff", receipt, err)
		}
	}
}
