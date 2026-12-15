package main

import (
	"bytes"
	"context"
	"net"
	"os"
	"path/filepath"
	"testing"
)

func TestServerOrigin(t *testing.T) {
	for raw, want := range map[string]string{
		"https://memory.example.com":   "https://memory.example.com",
		"https://memory.example.com/":  "https://memory.example.com",
		" http://localhost:3000 ":      "http://localhost:3000", //nolint:gocritic // the surrounding whitespace is the input under test
		"https://memory.example.com/x": "",
		"http://memory.example.com":    "",
		"https://u:p@memory.example":   "",
		"https://memory.example.com?q": "",
	} {
		got, err := serverOrigin(raw)
		if want == "" && err == nil || want != "" && got != want {
			t.Errorf("serverOrigin(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}
}

func TestParsePublicKeyMatchesSSHKeygenFingerprint(t *testing.T) {
	// Synthetic key; the fingerprint is ssh-keygen -lf output for it.
	key, ok := parsePublicKey("ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIPbwKrAbNCha8jtQRbH/kNjbGYDULmDb22vBQyA7QFjc synthetic", "test", "")
	if !ok || key.publicKey != "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIPbwKrAbNCha8jtQRbH/kNjbGYDULmDb22vBQyA7QFjc" ||
		key.fingerprint != "SHA256:BWiHFCV+rCVKT44JFq8CVGHaISQq6y8llWar2Ig2ARk" {
		t.Fatalf("parsePublicKey = %+v, %v", key, ok)
	}
	if _, ok := parsePublicKey("not a key", "test", ""); ok {
		t.Fatal("accepted invalid key")
	}
}

func TestConnectRejectsBadArgumentsBeforeTouchingKeys(t *testing.T) {
	for _, args := range [][]string{{}, {"--server", "http://memory.example.com"}, {"--server", "https://memory.example.com", "extra"}} {
		var out, errOut bytes.Buffer
		if code := run(context.Background(), append([]string{"connect"}, args...), nil, &out, &errOut, nil); code != 2 || out.Len() != 0 {
			t.Errorf("connect %v = %d, stdout %q", args, code, out.String())
		}
	}
}

func TestExplicitAgentSocketNeverFallsBack(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "sp-agent-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	t.Setenv("HOME", dir)
	for _, name := range []string{"preferred", "inherited"} {
		socket, err := net.Listen("unix", filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = socket.Close() })
	}
	t.Setenv("SSH_AUTH_SOCK", filepath.Join(dir, "inherited"))
	preferred := filepath.Join(dir, "preferred")
	if got := agentSockets(preferred); len(got) != 1 || got[0] != preferred {
		t.Fatal("explicit agent socket was not pinned")
	}
	for _, path := range []string{dir, filepath.Join(dir, "missing")} {
		if got := agentSockets(path); len(got) != 0 {
			t.Fatal("invalid agent socket fell back to another agent")
		}
	}
}
