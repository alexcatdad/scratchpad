package delivery

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"syscall"
	"testing"

	"github.com/alexcatdad/scratchpad/mcp/internal/localcapture"
	"github.com/alexcatdad/scratchpad/mcp/internal/scratchpad"
)

func TestClassifyNamesConcreteCauseWithoutUpstreamText(t *testing.T) {
	cases := []struct {
		name    string
		err     error
		code    localcapture.DeliveryCode
		kind    localcapture.FailureKind
		message string
	}{
		{"dns", &url.Error{Op: "Post", URL: "https://scratchpad.invalid", Err: &net.DNSError{Err: "no such host", Name: "scratchpad.invalid", IsNotFound: true}}, localcapture.DeliveryConnectivity, localcapture.FailureDNS, "server name lookup failed"},
		{"timeout", fmt.Errorf("post: %w", context.DeadlineExceeded), localcapture.DeliveryConnectivity, localcapture.FailureTimeout, "request timed out"},
		{"tls", &url.Error{Op: "Post", URL: "https://scratchpad.invalid", Err: x509.UnknownAuthorityError{}}, localcapture.DeliveryConnectivity, localcapture.FailureTLS, "TLS handshake or certificate check failed"},
		{"refused", &net.OpError{Op: "dial", Net: "tcp", Err: os.NewSyscallError("connect", syscall.ECONNREFUSED)}, localcapture.DeliveryConnectivity, localcapture.FailureRefused, "connection refused"},
		{"network", &net.OpError{Op: "read", Net: "tcp", Err: errors.New("SECRET-TEXT reset")}, localcapture.DeliveryConnectivity, localcapture.FailureNetwork, "network error"},
		{"http", &scratchpad.HTTPStatusError{Status: 502}, localcapture.DeliveryConnectivity, localcapture.FailureHTTP, "server returned HTTP 502"},
		{"auth", &scratchpad.APIError{Code: "AUTH_INVALID", Message: "SECRET-TEXT", Status: 401}, localcapture.DeliveryAuthentication, localcapture.FailureAuth, "server rejected authentication (AUTH_INVALID)"},
		{"rejected", &scratchpad.APIError{Code: "VALIDATION_FAILED", Message: "SECRET-TEXT", Status: 422}, localcapture.DeliveryServerRejected, localcapture.FailureRejected, "server rejected the capture (VALIDATION_FAILED)"},
		{"conflict", &scratchpad.APIError{Code: "CONFLICT", Message: "SECRET-TEXT", Status: 409}, localcapture.DeliveryConflict, localcapture.FailureConflict, "server reported a conflict (CONFLICT)"},
		{"incompatible", &scratchpad.APIError{Code: "SERVER_INCOMPATIBLE"}, localcapture.DeliveryServerIncompatible, localcapture.FailureIncompatible, "server is incompatible"},
		{"unknown code", &scratchpad.APIError{Code: "weird code", Message: "SECRET-TEXT", Status: 503}, localcapture.DeliveryConnectivity, localcapture.FailureHTTP, "server returned HTTP 503"},
		{"signing", &scratchpad.LocalSigningError{Err: errors.New("sign challenge: SECRET-TEXT")}, localcapture.DeliveryAuthentication, localcapture.FailureSigning, "local SSH key or agent could not sign; check the selected key and agent socket"},
		{"other", errors.New("SECRET-TEXT"), localcapture.DeliveryConnectivity, localcapture.FailureOther, "request failed"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var failure *localcapture.DeliveryFailure
			if !errors.As(classify(tc.err), &failure) {
				t.Fatal("classify did not return a DeliveryFailure")
			}
			if failure.Code != tc.code || failure.Kind != tc.kind || failure.Message != tc.message {
				t.Fatalf("got %s/%s/%q, want %s/%s/%q", failure.Code, failure.Kind, failure.Message, tc.code, tc.kind, tc.message)
			}
			if strings.Contains(failure.Message, "SECRET-TEXT") || strings.Contains(failure.Message, "scratchpad.invalid") {
				t.Fatalf("message copied upstream text: %q", failure.Message)
			}
		})
	}
}

func TestClassifyRealTransportFailures(t *testing.T) {
	server := httptest.NewTLSServer(http.NotFoundHandler())
	defer server.Close()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closed := "http://" + listener.Addr().String()
	_ = listener.Close()
	for target, want := range map[string]localcapture.FailureKind{server.URL: localcapture.FailureTLS, closed: localcapture.FailureRefused} {
		res, getErr := (&http.Client{}).Get(target)
		if getErr == nil {
			_ = res.Body.Close()
			t.Fatalf("request to %s succeeded", target)
		}
		var failure *localcapture.DeliveryFailure
		if !errors.As(classify(getErr), &failure) || failure.Kind != want {
			t.Fatalf("%v classified as %#v, want %s", getErr, failure, want)
		}
	}
}
