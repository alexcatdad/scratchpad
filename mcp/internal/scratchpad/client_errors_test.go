package scratchpad

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRawKeepsHTTPStatusOfFailures(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/plain" {
			http.Error(w, "bad gateway", http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"code":"AUTH_INVALID","message":"synthetic"}}`))
	}))
	defer api.Close()
	client, err := NewClient(Config{URL: api.URL, WorkingDirectory: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}

	err = client.raw(context.Background(), "GET", "/plain", nil, "", "", nil)
	var status *HTTPStatusError
	if !errors.As(err, &status) || status.Status != http.StatusBadGateway || err.Error() != "scratchpad HTTP 502" {
		t.Fatalf("plain failure = %#v", err)
	}

	err = client.raw(context.Background(), "GET", "/enveloped", nil, "", "", nil)
	var api401 *APIError
	if !errors.As(err, &api401) || api401.Code != "AUTH_INVALID" || api401.Status != http.StatusUnauthorized {
		t.Fatalf("enveloped failure = %#v", err)
	}
}

func TestLocalSigningErrorKeepsText(t *testing.T) {
	inner := errors.New("sign challenge (unlock your SSH agent/key): exit status 255")
	err := error(&LocalSigningError{Err: inner})
	if err.Error() != inner.Error() || !errors.Is(err, inner) {
		t.Fatalf("LocalSigningError changed the error: %v", err)
	}
}
