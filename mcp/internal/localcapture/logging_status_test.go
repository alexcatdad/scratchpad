package localcapture

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// upstreamFailure wraps a classified failure in text that must never reach
// the log or status, like the server host and an upstream message.
func upstreamFailure(code DeliveryCode, kind FailureKind, message string, retryable bool) error {
	return fmt.Errorf("UPSTREAM-SECRET https://scratchpad.invalid: %w", &DeliveryFailure{Code: code, Retryable: retryable, Kind: kind, Message: message})
}

func TestConnectionLoggingAndStickyLastError(t *testing.T) {
	var authErr error
	var deliverErr error
	adapter := &testAdapter{identity: testIdentity()}
	adapter.authenticate = func(context.Context, Binding) (AuthenticatedIdentity, error) {
		if authErr != nil {
			return AuthenticatedIdentity{}, authErr
		}
		return testIdentity(), nil
	}
	adapter.deliver = func(context.Context, DeliveryItem) (DeliveryResult, error) {
		if deliverErr != nil {
			return DeliveryResult{}, deliverErr
		}
		return successResult(), nil
	}
	store, err := OpenStore(filepath.Join(t.TempDir(), "queue.sqlite"), &testKeys{})
	if err != nil {
		t.Fatal(err)
	}
	logs := &lockedBuffer{}
	r, err := NewRuntime(context.Background(), ServiceOptions{Store: store, Adapter: adapter, DeferWorker: true, RetryMin: 10 * time.Millisecond, RetryMax: 20 * time.Millisecond, Logger: slog.New(slog.NewTextHandler(logs, nil))})
	if err != nil {
		_ = store.Close()
		t.Fatal(err)
	}
	t.Cleanup(r.Close)
	config := ServiceConfiguration{ServerURL: "https://scratchpad.invalid", CredentialFingerprint: "SHA256:synthetic", PublicKeyPath: "/tmp/synthetic.pub", SigningKeyPath: "/tmp/synthetic.key"}
	if err = r.SetConfiguration(context.Background(), config); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	changes := func() int { return strings.Count(logs.String(), `msg="connection changed"`) }
	lastError := func() *FailureSummary {
		status, statusErr := r.Status(ctx)
		if statusErr != nil {
			t.Fatal(statusErr)
		}
		return status.LastError
	}

	authErr = upstreamFailure(DeliveryConnectivity, FailureDNS, "server name lookup failed", true)
	for i := 0; i < 3; i++ {
		r.probeConnection(ctx)
	}
	if changes() != 1 {
		t.Fatalf("repeated DNS failures logged %d transitions:\n%s", changes(), logs)
	}
	if got := lastError(); got == nil || got.Kind != FailureDNS || got.Message != "server name lookup failed" || got.At == "" {
		t.Fatalf("lastError after DNS failure = %#v", got)
	}

	authErr = upstreamFailure(DeliveryConnectivity, FailureTimeout, "request timed out", true)
	r.probeConnection(ctx)
	r.probeConnection(ctx)
	if changes() != 2 {
		t.Fatalf("a change of kind was not logged once:\n%s", logs)
	}

	authErr = nil
	r.probeConnection(ctx)
	r.probeConnection(ctx)
	r.probeConnection(ctx)
	if changes() != 3 || !strings.Contains(logs.String(), "to=connected") {
		t.Fatalf("recovery was not logged exactly once:\n%s", logs)
	}
	if got := lastError(); got == nil || got.Kind != FailureTimeout {
		t.Fatalf("lastError was not sticky after recovery: %#v", got)
	}

	// A capture-level failure that keeps the connection connected is not a
	// connection transition.
	r.noteConnection(DeliveryProjectAmbiguous, nil)
	r.probeConnection(ctx)
	if changes() != 3 || strings.Contains(logs.String(), "from=connected to=connected") {
		t.Fatalf("a capture-level failure was logged as a connection change:\n%s", logs)
	}

	request := testRequest("logging-delivery", "SYNTHETIC-TITLE")
	shortCtx, cancel := context.WithTimeout(ctx, 5*time.Millisecond)
	accepted, err := r.Capture(shortCtx, request)
	cancel()
	if err != nil {
		t.Fatal(err)
	}
	deliverErr = upstreamFailure(DeliveryServerRejected, FailureRejected, "server rejected the capture (VALIDATION_FAILED)", false)
	if progressed, processErr := r.processOne(ctx); processErr != nil || !progressed {
		t.Fatalf("delivery was not attempted: progressed=%v err=%v", progressed, processErr)
	}
	text := logs.String()
	for _, want := range []string{`msg="capture delivery failed"`, "receipt=" + accepted.Receipt.ReceiptID, "attempt=1", "kind=rejected", "retry=false", "state=rejected"} {
		if !strings.Contains(text, want) {
			t.Fatalf("delivery failure log lacks %q:\n%s", want, text)
		}
	}
	// A rejected capture is not a connection drop, and the next successful
	// observation is not a recovery.
	r.probeConnection(ctx)
	if changes() != 3 {
		t.Fatalf("a rejected capture was logged as a connection change:\n%s", logs)
	}

	status, err := r.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(status)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"UPSTREAM-SECRET", "scratchpad.invalid", "SYNTHETIC_CAPTURE_SECRET", "SYNTHETIC-TITLE", "/tmp/synthetic"} {
		if strings.Contains(text, secret) || strings.Contains(string(encoded), secret) {
			t.Fatalf("%q leaked into the log or status:\nlog: %s\nstatus: %s", secret, text, encoded)
		}
	}
	if !strings.Contains(string(encoded), `"lastError":{"kind":"rejected"`) {
		t.Fatalf("status lacks lastError: %s", encoded)
	}

	// A failed project resolution is a remote failure too.
	adapter.resolveProject = func(context.Context, Binding, string, json.RawMessage) (string, error) {
		return "", upstreamFailure(DeliveryConnectivity, FailureTimeout, "request timed out", true)
	}
	unresolved := testRequest("logging-resolve", "SYNTHETIC-TITLE")
	unresolved.Scope.ProjectID = ""
	unresolved.GitContext = json.RawMessage(`{"remote":"synthetic"}`)
	shortCtx, cancel = context.WithTimeout(ctx, 5*time.Millisecond)
	_, err = r.Capture(shortCtx, unresolved)
	cancel()
	if err != nil {
		t.Fatal(err)
	}
	if progressed, processErr := r.processOne(ctx); processErr != nil || !progressed {
		t.Fatalf("resolution was not attempted: progressed=%v err=%v", progressed, processErr)
	}
	if status, err = r.Status(ctx); err != nil || status.LastError == nil || status.LastError.Kind != FailureTimeout || status.Connection.State != ConnectionConnectivity {
		t.Fatalf("resolution failure not reflected in status: %#v, %v", status, err)
	}

	changed := config
	changed.SigningKeyPath = "/tmp/other.key"
	if err = r.SetConfiguration(ctx, changed); err != nil {
		t.Fatal(err)
	}
	if got := lastError(); got != nil {
		t.Fatalf("lastError survived reconfiguration: %#v", got)
	}
}

func TestDeliveredCaptureIsLogged(t *testing.T) {
	store, err := OpenStore(filepath.Join(t.TempDir(), "queue.sqlite"), &testKeys{})
	if err != nil {
		t.Fatal(err)
	}
	logs := &lockedBuffer{}
	r, err := NewRuntime(context.Background(), ServiceOptions{Store: store, Adapter: &testAdapter{identity: testIdentity()}, DeferWorker: true, Logger: slog.New(slog.NewTextHandler(logs, nil))})
	if err != nil {
		_ = store.Close()
		t.Fatal(err)
	}
	t.Cleanup(r.Close)
	if err = r.SetConfiguration(context.Background(), ServiceConfiguration{ServerURL: "https://scratchpad.invalid", CredentialFingerprint: "SHA256:synthetic", PublicKeyPath: "/tmp/synthetic.pub", SigningKeyPath: "/tmp/synthetic.key"}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Millisecond)
	accepted, err := r.Capture(ctx, testRequest("logging-success", "SYNTHETIC-TITLE"))
	cancel()
	if err != nil {
		t.Fatal(err)
	}
	if progressed, processErr := r.processOne(context.Background()); processErr != nil || !progressed {
		t.Fatalf("delivery was not attempted: progressed=%v err=%v", progressed, processErr)
	}
	text := logs.String()
	if !strings.Contains(text, `msg="capture delivered" receipt=`+accepted.Receipt.ReceiptID+" attempts=1") || strings.Contains(text, "SYNTHETIC") {
		t.Fatalf("unexpected delivery log:\n%s", text)
	}
}
