// Package scratchpad implements Scratchpad's local MCP integration.
package scratchpad

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/alexcatdad/scratchpad/mcp/internal/localcapture"
	"golang.org/x/net/idna"
)

type Config struct {
	URL, PublicKeyPath, SigningKeyPath, WorkingDirectory, MirrorPath, ServiceSocketPath string
	SSHAgentSocket                                                                      string
	Mirror                                                                              bool
}
type Client struct {
	Config              Config
	HTTP                *http.Client
	OnlineService       localcapture.OnlineService
	CaptureService      localcapture.Service
	mu                  sync.Mutex
	token               string
	expires             time.Time
	credentialID        string
	captureCapabilities []string
}
type APIError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Details any    `json:"details,omitempty"`
	// Status is the HTTP status of the response that carried the error, or 0.
	Status int `json:"-"`
}

func (e *APIError) Error() string { return e.Code + ": " + e.Message }

// HTTPStatusError is a non-2xx response without a Scratchpad error envelope.
type HTTPStatusError struct{ Status int }

func (e *HTTPStatusError) Error() string { return fmt.Sprintf("scratchpad HTTP %d", e.Status) }

// LocalSigningError marks a failure to read the enrolled public key or to sign
// the challenge locally, so it is not reported as a network failure.
type LocalSigningError struct{ Err error }

func (e *LocalSigningError) Error() string { return e.Err.Error() }
func (e *LocalSigningError) Unwrap() error { return e.Err }

// macOS rotates its default socket on login. Only replace a vanished launchd
// socket with another macOS default. Custom agent paths stay pinned.
func signingSocket(saved, inherited string) string {
	const pattern = "/var/run/com.apple.launchd.?*/Listeners"
	oldDefault, _ := filepath.Match(pattern, saved)
	currentDefault, _ := filepath.Match(pattern, inherited)
	if oldDefault && currentDefault && saved != inherited {
		if _, err := os.Stat(saved); errors.Is(err, os.ErrNotExist) {
			return inherited
		}
	}
	return saved
}

func NewClient(c Config) (*Client, error) {
	if c.SSHAgentSocket != "" && (!filepath.IsAbs(c.SSHAgentSocket) || len(c.SSHAgentSocket) > 4096 || strings.ContainsAny(c.SSHAgentSocket, "\x00\r\n")) {
		return nil, errors.New("SSH agent socket must be an absolute path")
	}
	u, err := url.Parse(c.URL)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, errors.New("SCRATCHPAD_URL must be an absolute HTTP(S) URL")
	}
	if u.Scheme == "http" && u.Hostname() != "localhost" && u.Hostname() != "127.0.0.1" && u.Hostname() != "::1" {
		return nil, errors.New("remote Scratchpad connections require HTTPS")
	}
	if c.WorkingDirectory == "" {
		c.WorkingDirectory, err = os.Getwd()
		if err != nil {
			return nil, err
		}
	}
	// Resolve the SSH-agent signing reference once for authentication and capture.
	if c.SigningKeyPath == "" {
		c.SigningKeyPath = c.PublicKeyPath
	}
	if c.MirrorPath == "" {
		c.MirrorPath = "scratchpad/decisions.jsonl"
	}
	return &Client{Config: c, HTTP: &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}
func (c *Client) raw(ctx context.Context, method, path string, body any, key, token string, out any) error {
	return c.rawWithHTTP(ctx, c.HTTP, method, path, body, key, token, out)
}

func (c *Client) rawWithHTTP(ctx context.Context, httpClient *http.Client, method, path string, body any, key, token string, out any) error {
	var data []byte
	var err error
	if body != nil {
		data, err = json.Marshal(body)
		if err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(c.Config.URL, "/")+"/api/v1"+path, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	res, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	data, err = io.ReadAll(io.LimitReader(res.Body, 16<<20))
	if err != nil {
		return err
	}
	workEdit := method == http.MethodPost && path == "/work"
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		if workEdit && (res.StatusCode >= 500 || res.StatusCode == http.StatusRequestTimeout || res.StatusCode == http.StatusTooManyRequests) {
			return &APIError{Code: "SERVICE_UNAVAILABLE", Message: "Work delivery is temporarily unavailable."}
		}
		var envelope struct {
			Error APIError `json:"error"`
		}
		if json.Unmarshal(data, &envelope) == nil && envelope.Error.Code != "" {
			envelope.Error.Status = res.StatusCode
			return &envelope.Error
		}
		if workEdit {
			return &APIError{Code: "SERVER_INCOMPATIBLE", Message: "Server did not accept the work edit."}
		}
		return &HTTPStatusError{Status: res.StatusCode}
	}
	if workEdit && !json.Valid(data) {
		return &APIError{Code: "SERVER_INCOMPATIBLE", Message: "Invalid work revision response."}
	}
	if out != nil && len(data) > 0 {
		decoder := json.NewDecoder(bytes.NewReader(data))
		decoder.UseNumber()
		if err := decoder.Decode(out); err != nil {
			return err
		}
		if err := decoder.Decode(new(any)); err != io.EOF {
			return errors.New("scratchpad returned more than one JSON value")
		}
		return nil
	}
	return nil
}
func (c *Client) authenticate(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.token != "" && time.Now().Before(c.expires.Add(-time.Minute)) {
		return c.token, nil
	}
	pub, err := os.ReadFile(c.Config.PublicKeyPath)
	if err != nil {
		return "", &LocalSigningError{fmt.Errorf("read enrolled public key: %w", err)}
	}
	var challenge struct {
		ChallengeID string `json:"challengeId"`
		Nonce       string `json:"nonce"`
		Namespace   string `json:"namespace"`
		Version     int    `json:"version"`
		Recipient   string `json:"recipient"`
		Purpose     string `json:"purpose"`
		ExpiresAt   string `json:"expiresAt"`
	}
	if err = c.raw(ctx, "POST", "/auth/mcp/challenge", map[string]string{"publicKey": strings.TrimSpace(string(pub))}, "", "", &challenge); err != nil {
		return "", err
	}
	configured, err := url.Parse(c.Config.URL)
	if err != nil {
		return "", errors.New("invalid local recipient configuration")
	}
	hostname := configured.Hostname()
	if address, err := netip.ParseAddr(hostname); err == nil {
		hostname = address.String()
		if address.Is4In6() {
			// WHATWG serializes mapped IPv6 tails as hex, not dotted IPv4.
			pieces := address.As16()
			hostname = fmt.Sprintf("::ffff:%x:%x", uint16(pieces[12])<<8|uint16(pieces[13]), uint16(pieces[14])<<8|uint16(pieces[15]))
		}
	} else if strings.IndexFunc(hostname, func(r rune) bool { return r > 127 }) >= 0 {
		hostname, err = idna.Lookup.ToASCII(hostname)
		if err != nil {
			return "", errors.New("invalid local recipient hostname")
		}
	} else {
		// WHATWG permits ASCII internal names such as scratch_pad; DNS IDNA
		// label validation is stricter. Reject forbidden host code points instead.
		if strings.IndexFunc(hostname, func(r rune) bool {
			return r <= 32 || r == 127 || strings.ContainsRune("#%/:<>?@[\\]^|", r)
		}) >= 0 {
			return "", errors.New("invalid local recipient hostname")
		}
		hostname = strings.ToLower(hostname)
	}
	port := configured.Port()
	if port != "" {
		value, err := strconv.ParseUint(port, 10, 16)
		if err != nil {
			return "", errors.New("invalid local recipient port")
		}
		port = strconv.FormatUint(value, 10)
	}
	if (configured.Scheme == "https" && port == "443") || (configured.Scheme == "http" && port == "80") {
		port = ""
	}
	host := hostname
	if port != "" {
		host = net.JoinHostPort(hostname, port)
	} else if strings.Contains(hostname, ":") {
		host = "[" + hostname + "]"
	}
	recipient := strings.ToLower(configured.Scheme) + "://" + host
	expiry, expiryErr := time.Parse(time.RFC3339Nano, challenge.ExpiresAt)
	if challenge.Version != 2 || challenge.Namespace != "scratchpad-auth-v2" || challenge.Purpose != "ssh_login" || challenge.Recipient != recipient || challenge.ChallengeID == "" || challenge.Nonce == "" || expiryErr != nil || !expiry.After(time.Now()) {
		return "", errors.New("invalid signing challenge")
	}
	publicFields := strings.Fields(string(pub))
	if len(publicFields) < 2 {
		return "", &LocalSigningError{errors.New("invalid local public key")}
	}
	proof, err := json.Marshal([]any{"scratchpad-ssh-proof", 2, recipient, "ssh_login", challenge.ChallengeID, challenge.Nonce, strings.Join(publicFields[:2], " "), challenge.ExpiresAt})
	if err != nil {
		return "", errors.New("invalid signing proof")
	}
	signCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(signCtx, "ssh-keygen", "-Y", "sign", "-f", c.Config.SigningKeyPath, "-n", "scratchpad-auth-v2") //nolint:gosec // fixed ssh-keygen sign invocation; the key path is owner configuration
	cmd.WaitDelay = time.Second
	if c.Config.SSHAgentSocket != "" {
		cmd.Env = append(cmd.Environ(), "SSH_AUTH_SOCK="+signingSocket(c.Config.SSHAgentSocket, os.Getenv("SSH_AUTH_SOCK")))
	}
	cmd.Stdin = bytes.NewReader(proof)
	signature, err := cmd.Output()
	if err != nil {
		if signCtx.Err() != nil {
			err = signCtx.Err()
		}
		return "", &LocalSigningError{fmt.Errorf("SSH signing failed, check the selected key and SSH agent socket: %w", err)}
	}
	var session struct {
		Token               string    `json:"accessToken"`
		Expires             time.Time `json:"expiresAt"`
		CredentialID        string    `json:"credentialId"`
		CaptureCapabilities []string  `json:"captureCapabilities"`
	}
	if err = c.raw(ctx, "POST", "/auth/mcp/verify", map[string]string{"challengeId": challenge.ChallengeID, "publicKey": strings.TrimSpace(string(pub)), "signature": string(signature)}, "", "", &session); err != nil {
		return "", err
	}
	if session.Token == "" || !session.Expires.After(time.Now()) {
		return "", errors.New("invalid session response")
	}
	c.token = session.Token
	c.expires = session.Expires
	c.credentialID = session.CredentialID
	c.captureCapabilities = session.CaptureCapabilities
	return c.token, nil
}

// AuthenticateIdentity performs a fresh SSH proof and returns the server's
// credential ID for durable retry binding. It deliberately does not reuse the
// ordinary MCP process token cache.
func (c *Client) AuthenticateIdentity(ctx context.Context) (string, []string, error) {
	c.mu.Lock()
	c.token = ""
	c.credentialID = ""
	c.captureCapabilities = nil
	c.mu.Unlock()
	if _, err := c.authenticate(ctx); err != nil {
		return "", nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.credentialID == "" {
		return "", nil, &APIError{Code: "SERVER_INCOMPATIBLE", Message: "Scratchpad server did not confirm the authenticated credential identity."}
	}
	return c.credentialID, append([]string(nil), c.captureCapabilities...), nil
}
func (c *Client) request(ctx context.Context, method, path string, body any, key string, out any) error {
	return c.requestWithHTTP(ctx, c.HTTP, method, path, body, key, out)
}

// Evidence's provider wait is bounded by the API's configured request deadline.
// Preserve caller cancellation, transport limits and redirect policy without
// shortening that deadline to the default client timeout used by other calls.
func (c *Client) requestEvidence(ctx context.Context, body any, out any) error {
	httpClient := *c.HTTP
	httpClient.Timeout = 0
	return c.requestWithHTTP(ctx, &httpClient, "POST", "/rag/retrieve", body, "", out)
}

func (c *Client) requestWithHTTP(ctx context.Context, httpClient *http.Client, method, path string, body any, key string, out any) error {
	if c.OnlineService != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return err
		}
		response, err := c.OnlineService.OnlineRequest(ctx, localcapture.OnlineRequest{Method: method, Path: path, Body: encoded})
		if err != nil {
			return fmt.Errorf("local Scratchpad service: %w", err)
		}
		if response.ErrorCode != "" {
			return &APIError{Code: response.ErrorCode, Message: "Server rejected the operation."}
		}
		if out == nil {
			return nil
		}
		decoder := json.NewDecoder(bytes.NewReader(response.Body))
		decoder.UseNumber()
		return decoder.Decode(out)
	}
	token, err := c.authenticate(ctx)
	if err != nil {
		return err
	}
	err = c.rawWithHTTP(ctx, httpClient, method, path, body, key, token, out)
	var apiErr *APIError
	if errors.As(err, &apiErr) && (apiErr.Code == "AUTH_REQUIRED" || apiErr.Code == "AUTH_INVALID") {
		c.mu.Lock()
		if c.token == token {
			c.token = ""
		}
		c.mu.Unlock()
	}
	return err
}
