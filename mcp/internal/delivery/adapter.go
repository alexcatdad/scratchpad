// Package delivery adapts Scratchpad's existing SSH-authenticated MCP client
// to the durable local capture service without coupling the service to MCP.
package delivery

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
	"sync"
	"syscall"

	"github.com/alexcatdad/scratchpad/mcp/internal/localcapture"
	"github.com/alexcatdad/scratchpad/mcp/internal/scratchpad"
)

type Adapter struct {
	onlineMu      sync.Mutex
	onlineBinding localcapture.Binding
	onlineClient  *scratchpad.Client
}

func supportsCaptureTimestamp(values []string) bool {
	for _, value := range values {
		if value == localcapture.CapabilityClientSavedAtV1 {
			return true
		}
	}
	return false
}

func (a *Adapter) authenticatedClient(ctx context.Context, binding localcapture.Binding) (*scratchpad.Client, string, []string, error) {
	client, err := a.client(binding)
	if err != nil {
		return nil, "", nil, err
	}
	credentialID, capabilities, err := client.AuthenticateIdentity(ctx)
	if err != nil {
		return nil, "", nil, classify(err)
	}
	if !supportsCaptureTimestamp(capabilities) {
		return nil, "", nil, localcaptureFailure(localcapture.DeliveryServerIncompatible, false)
	}
	if binding.CredentialID != "" && binding.CredentialID != credentialID {
		return nil, "", nil, localcaptureFailure(localcapture.DeliveryCredentialChanged, false)
	}
	return client, credentialID, capabilities, nil
}

func NewAdapter() *Adapter { return &Adapter{} }

func publicKeyFingerprint(path string) (string, error) {
	data, err := os.ReadFile(path) //nolint:gosec // the service's own credential file path from its configuration
	if err != nil {
		return "", localcaptureFailure(localcapture.DeliveryAuthentication, false)
	}
	fields := strings.Fields(string(data))
	if len(fields) < 2 {
		return "", localcaptureFailure(localcapture.DeliveryAuthentication, false)
	}
	blob, err := base64.StdEncoding.DecodeString(fields[1])
	if err != nil {
		return "", localcaptureFailure(localcapture.DeliveryAuthentication, false)
	}
	digest := sha256.Sum256(blob)
	return "SHA256:" + base64.RawStdEncoding.EncodeToString(digest[:]), nil
}

func (a *Adapter) client(binding localcapture.Binding) (*scratchpad.Client, error) {
	fingerprint, err := publicKeyFingerprint(binding.PublicKeyPath)
	if err != nil || fingerprint != binding.CredentialFingerprint {
		return nil, localcaptureFailure(localcapture.DeliveryCredentialChanged, false)
	}
	client, err := scratchpad.NewClient(scratchpad.Config{
		URL: binding.ServerURL, PublicKeyPath: binding.PublicKeyPath,
		SigningKeyPath: binding.SigningKeyPath,
		SSHAgentSocket: binding.SSHAgentSocket,
	})
	if err != nil {
		return nil, localcaptureFailure(localcapture.DeliveryServerIncompatible, false)
	}
	return client, nil
}

func (a *Adapter) Authenticate(ctx context.Context, binding localcapture.Binding) (localcapture.AuthenticatedIdentity, error) {
	client, credentialID, capabilities, err := a.authenticatedClient(ctx, binding)
	if err != nil {
		return localcapture.AuthenticatedIdentity{}, err
	}
	identity := localcapture.AuthenticatedIdentity{ServerURL: binding.ServerURL, CredentialID: credentialID, CaptureCapabilities: capabilities}
	// The server build is informational: an older server without /about, or a
	// failed read, leaves it empty without affecting authentication.
	if build, aboutErr := client.About(ctx); aboutErr == nil {
		identity.ServerVersion, identity.ServerCommit = build.Version, build.Commit
	}
	return identity, nil
}

func (a *Adapter) VerifyConnection(ctx context.Context, binding localcapture.Binding) (localcapture.AuthenticatedIdentity, error) {
	client, credentialID, capabilities, err := a.authenticatedClient(ctx, binding)
	if err != nil {
		return localcapture.AuthenticatedIdentity{}, err
	}
	if _, err = client.ListCentralProjects(ctx); err != nil {
		return localcapture.AuthenticatedIdentity{}, classify(err)
	}
	return localcapture.AuthenticatedIdentity{ServerURL: binding.ServerURL, CredentialID: credentialID, CaptureCapabilities: capabilities}, nil
}

func (a *Adapter) ResolveProject(ctx context.Context, binding localcapture.Binding, credentialID string, gitContext json.RawMessage) (string, error) {
	client, current, _, err := a.authenticatedClient(ctx, binding)
	if err != nil {
		return "", err
	}
	if current != credentialID {
		return "", localcaptureFailure(localcapture.DeliveryCredentialChanged, false)
	}
	project, err := client.ResolveGitProject(ctx, gitContext)
	if err != nil {
		return "", classify(err)
	}
	id, _ := project["id"].(string)
	if id == "" {
		return "", localcaptureFailure(localcapture.DeliveryProjectAmbiguous, false)
	}
	return id, nil
}

func (a *Adapter) ListProjects(ctx context.Context, binding localcapture.Binding) ([]localcapture.Project, error) {
	client, _, _, err := a.authenticatedClient(ctx, binding)
	if err != nil {
		return nil, err
	}
	projects, err := client.ListCentralProjects(ctx)
	if err != nil {
		return nil, classify(err)
	}
	result := make([]localcapture.Project, 0, len(projects))
	for _, project := range projects {
		id, _ := project["id"].(string)
		name, _ := project["name"].(string)
		if id != "" {
			result = append(result, localcapture.Project{ID: id, Name: name})
		}
	}
	return result, nil
}

func (a *Adapter) Deliver(ctx context.Context, item localcapture.DeliveryItem) (localcapture.DeliveryResult, error) {
	client, current, _, err := a.authenticatedClient(ctx, item.Binding)
	if err != nil {
		return localcapture.DeliveryResult{}, err
	}
	if current != item.CredentialID {
		return localcapture.DeliveryResult{}, localcaptureFailure(localcapture.DeliveryCredentialChanged, false)
	}
	client.Config.WorkingDirectory = item.Scope.WorkingDirectory
	client.Config.Mirror = item.Mirror.Enabled
	client.Config.MirrorPath = item.Mirror.Path
	var payload any
	decoder := json.NewDecoder(strings.NewReader(string(item.Record.Payload)))
	decoder.UseNumber()
	if err = decoder.Decode(&payload); err != nil {
		return localcapture.DeliveryResult{}, localcaptureFailure(localcapture.DeliveryServerIncompatible, false)
	}
	record := map[string]any{
		"type": item.Record.Type, "title": item.Record.Title,
		"authority": item.Record.Authority, "confidence": item.Record.Confidence,
		"payload": payload,
	}
	if item.Record.ConfidenceReason != "" {
		record["confidenceReason"] = item.Record.ConfidenceReason
	}
	if item.Record.HappenedAt != "" {
		record["happenedAt"] = item.Record.HappenedAt
	}
	result, err := client.CaptureCentral(ctx, item.Scope.ProjectID, record, item.GitContext, item.RequestID, item.ClientSavedAt)
	if err != nil {
		if strings.Contains(err.Error(), "did not preserve clientSavedAt") {
			return localcapture.DeliveryResult{}, localcaptureFailure(localcapture.DeliveryServerIncompatible, false)
		}
		return localcapture.DeliveryResult{}, classify(err)
	}
	recordID, _ := result.Record["id"].(string)
	projectID, _ := result.Project["id"].(string)
	recordedAt, _ := result.Record["recordedAt"].(string)
	centralRecord, _ := json.Marshal(result.Record)
	centralProject, _ := json.Marshal(result.Project)
	mirror, _ := json.Marshal(result.Mirror)
	return localcapture.DeliveryResult{
		RecordID: recordID, ProjectID: projectID, ServerRecordedAt: recordedAt,
		CentralRecord: centralRecord, CentralProject: centralProject, Mirror: mirror,
	}, nil
}

func classify(err error) error {
	failure := &localcapture.DeliveryFailure{Code: localcapture.DeliveryConnectivity, Retryable: true}
	failure.Kind, failure.Message = failureCause(err)
	var signing *scratchpad.LocalSigningError
	if errors.As(err, &signing) {
		failure.Code = localcapture.DeliveryAuthentication
		return failure
	}
	var api *scratchpad.APIError
	if !errors.As(err, &api) {
		return failure
	}
	switch api.Code {
	case "SERVER_INCOMPATIBLE":
		failure.Code, failure.Retryable = localcapture.DeliveryServerIncompatible, false
	case "AUTH_REQUIRED", "AUTH_INVALID", "AUTH_CHALLENGE_EXPIRED", "AUTH_CHALLENGE_USED":
		failure.Code = localcapture.DeliveryAuthentication
	case "PROJECT_IDENTITY_REQUIRED":
		failure.Code, failure.Retryable = localcapture.DeliveryProjectAmbiguous, false
	case "CONFLICT":
		failure.Code, failure.Retryable = localcapture.DeliveryConflict, false
	case "VALIDATION_FAILED", "VALIDATION_ERROR", "PROJECT_NOT_FOUND", "RECORD_TYPE_DISABLED", "FORBIDDEN":
		failure.Code, failure.Retryable = localcapture.DeliveryServerRejected, false
	}
	return failure
}

// failureCause names the concrete cause of err for diagnosis. The message is
// fixed text plus at most a numeric HTTP status or an allowlisted server code,
// so it never carries the server address, upstream text or credentials.
func failureCause(err error) (localcapture.FailureKind, string) {
	var signing *scratchpad.LocalSigningError
	var dns *net.DNSError
	var certVerify *tls.CertificateVerificationError
	var unknownAuthority x509.UnknownAuthorityError
	var hostname x509.HostnameError
	var invalidCert x509.CertificateInvalidError
	var recordHeader tls.RecordHeaderError
	var alert tls.AlertError
	var netErr net.Error
	var opErr *net.OpError
	var status *scratchpad.HTTPStatusError
	var api *scratchpad.APIError
	switch {
	case errors.As(err, &signing):
		return localcapture.FailureSigning, "local SSH key or agent could not sign; check the selected key and agent socket"
	case errors.As(err, &dns):
		return localcapture.FailureDNS, "server name lookup failed"
	case errors.As(err, &certVerify), errors.As(err, &unknownAuthority), errors.As(err, &hostname),
		errors.As(err, &invalidCert), errors.As(err, &recordHeader), errors.As(err, &alert):
		return localcapture.FailureTLS, "TLS handshake or certificate check failed"
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &netErr) && netErr.Timeout():
		return localcapture.FailureTimeout, "request timed out"
	case errors.Is(err, syscall.ECONNREFUSED):
		return localcapture.FailureRefused, "connection refused"
	case errors.As(err, &opErr):
		return localcapture.FailureNetwork, "network error"
	case errors.As(err, &status):
		return localcapture.FailureHTTP, fmt.Sprintf("server returned HTTP %d", status.Status)
	case errors.As(err, &api):
		switch api.Code {
		case "AUTH_REQUIRED", "AUTH_INVALID", "AUTH_CHALLENGE_EXPIRED", "AUTH_CHALLENGE_USED":
			return localcapture.FailureAuth, "server rejected authentication (" + api.Code + ")"
		case "VALIDATION_FAILED", "VALIDATION_ERROR", "PROJECT_NOT_FOUND", "RECORD_TYPE_DISABLED", "FORBIDDEN":
			return localcapture.FailureRejected, "server rejected the capture (" + api.Code + ")"
		case "CONFLICT":
			return localcapture.FailureConflict, "server reported a conflict (CONFLICT)"
		case "SERVER_INCOMPATIBLE":
			return localcapture.FailureIncompatible, "server is incompatible"
		case "PROJECT_IDENTITY_REQUIRED":
			return localcapture.FailureProject, "project could not be resolved"
		}
		if api.Status != 0 {
			return localcapture.FailureHTTP, fmt.Sprintf("server returned HTTP %d", api.Status)
		}
	}
	return localcapture.FailureOther, "request failed"
}

func localcaptureFailure(code localcapture.DeliveryCode, retryable bool) error {
	return &localcapture.DeliveryFailure{Code: code, Retryable: retryable}
}

var _ localcapture.DeliveryAdapter = (*Adapter)(nil)

// onlineRequestClient retains only the current binding's in-memory HTTP session.
// Capture delivery and explicit health checks continue to obtain fresh SSH proofs.
func (a *Adapter) onlineRequestClient(ctx context.Context, binding localcapture.Binding) (*scratchpad.Client, error) {
	fingerprint, err := publicKeyFingerprint(binding.PublicKeyPath)
	if err != nil || fingerprint != binding.CredentialFingerprint {
		return nil, localcaptureFailure(localcapture.DeliveryCredentialChanged, false)
	}
	a.onlineMu.Lock()
	defer a.onlineMu.Unlock()
	if a.onlineClient != nil && a.onlineBinding == binding {
		return a.onlineClient, nil
	}
	client, _, _, err := a.authenticatedClient(ctx, binding)
	if err != nil {
		return nil, err
	}
	a.onlineBinding, a.onlineClient = binding, client
	return client, nil
}

func (a *Adapter) OnlineRequest(ctx context.Context, binding localcapture.Binding, req localcapture.OnlineRequest) (localcapture.OnlineResponse, error) {
	if !localcapture.ValidOnlineRequest(req) {
		return localcapture.OnlineResponse{}, localcapture.ErrConflictSentinel
	}
	client, err := a.onlineRequestClient(ctx, binding)
	if err != nil {
		return localcapture.OnlineResponse{}, err
	}
	body, err := client.RequestCentral(ctx, req)
	if err != nil {
		var api *scratchpad.APIError
		if errors.As(err, &api) {
			if api.Code == "AUTH_INVALID" || api.Code == "AUTH_REQUIRED" {
				a.onlineMu.Lock()
				if a.onlineClient == client {
					a.onlineClient = nil
				}
				a.onlineMu.Unlock()
			}
			return localcapture.OnlineResponse{ErrorCode: api.Code}, nil
		}
		return localcapture.OnlineResponse{}, classify(err)
	}
	if len(body) > localcapture.MaxFrameBytes-1024 {
		return localcapture.OnlineResponse{ErrorCode: "RESPONSE_TOO_LARGE"}, nil
	}
	return localcapture.OnlineResponse{Body: body}, nil
}

var _ localcapture.AgentEventAdapter = (*Adapter)(nil)

// DeliverAgentEvents sends one batch over the cached session used for online
// requests. Agent events are high-volume evidence, so they do not obtain a
// fresh SSH proof per delivery as captures do.
func (a *Adapter) DeliverAgentEvents(ctx context.Context, binding localcapture.Binding, events []json.RawMessage) error {
	client, err := a.onlineRequestClient(ctx, binding)
	if err != nil {
		return err
	}
	err = client.AgentEventsCentral(ctx, events)
	var api *scratchpad.APIError
	if errors.As(err, &api) && (api.Code == "AUTH_INVALID" || api.Code == "AUTH_REQUIRED") {
		a.onlineMu.Lock()
		if a.onlineClient == client {
			a.onlineClient = nil
		}
		a.onlineMu.Unlock()
	}
	return err
}
