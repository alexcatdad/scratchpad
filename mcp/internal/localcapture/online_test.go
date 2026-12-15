package localcapture

import (
	"context"
	"path/filepath"
	"testing"
)

type rejectedOnlineAdapter struct{ *testAdapter }

func (a *rejectedOnlineAdapter) OnlineRequest(context.Context, Binding, OnlineRequest) (OnlineResponse, error) {
	return OnlineResponse{ErrorCode: "AUTH_INVALID"}, nil
}

func TestOnlineRevocationUpdatesStatus(t *testing.T) {
	adapter := &testAdapter{identity: testIdentity()}
	r, _ := testDeferredRuntime(t, filepath.Join(t.TempDir(), "queue.sqlite"), &testKeys{}, adapter)
	r.adapter = &rejectedOnlineAdapter{adapter}
	ctx := context.Background()
	out, err := r.OnlineRequest(ctx, OnlineRequest{Method: "GET", Path: "/projects"})
	if err != nil || out.ErrorCode != "AUTH_INVALID" {
		t.Fatalf("online=%#v err=%v", out, err)
	}
	status, err := r.Status(ctx)
	if err != nil || status.Connection.State != ConnectionAuthentication {
		t.Fatalf("connection=%#v err=%v", status.Connection, err)
	}
}

func TestOnlineRequestAllowlist(t *testing.T) {
	for _, path := range []string{"/records?projectId=p", "/records/r", "/projects/p/context?version=2", "/ai/jobs", "/suggestions"} {
		if !ValidOnlineRequest(OnlineRequest{Method: "GET", Path: path}) {
			t.Errorf("rejected %s", path)
		}
	}
	for _, path := range []string{"/projects/resolve", "/projects/resolve-explicit", "/rag/retrieve", "/search/semantic", "/ai/jobs", "/summaries/export"} {
		if !ValidOnlineRequest(OnlineRequest{Method: "POST", Path: path}) {
			t.Errorf("rejected %s", path)
		}
	}
	for _, r := range []OnlineRequest{{Method: "POST", Path: "/records"}, {Method: "GET", Path: "https://evil.test/records"}, {Method: "GET", Path: "//evil.test/records"}, {Method: "POST", Path: "/auth/mcp/challenge"}, {Method: "DELETE", Path: "/records/r"}, {Method: "GET", Path: "/records/%2e%2e"}, {Method: "GET", Path: "/records/r%2fmirror"}, {Method: "POST", Path: "/ai/jobs?redirect=x"}} {
		if ValidOnlineRequest(r) {
			t.Errorf("accepted bypass %+v", r)
		}
	}
}
