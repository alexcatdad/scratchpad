package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/alexcatdad/scratchpad/mcp/internal/localcapture"
	"github.com/alexcatdad/scratchpad/mcp/internal/scratchpad"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// offlineSession hosts the real tool registry with a client whose service
// socket does not exist, so listing works and calls fail like a stopped service.
func offlineSession(t *testing.T) sessionFactory {
	t.Helper()
	return func(ctx context.Context) (*mcp.ClientSession, error) {
		c, err := scratchpad.NewLocalClient(filepath.Join(t.TempDir(), "missing.sock"))
		if err != nil {
			return nil, err
		}
		return connect(ctx, scratchpad.NewServerWithVersion(c, "test"))
	}
}

func runCLI(t *testing.T, open sessionFactory, stdin string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code = run(context.Background(), args, strings.NewReader(stdin), &out, &errOut, open)
	return code, out.String(), errOut.String()
}

// Every tool the MCP server registers is reachable from the CLI, because the
// CLI lists and calls the same in-process registry.
func TestEveryMCPToolIsACommand(t *testing.T) {
	ctx := context.Background()
	session, err := offlineSession(t)(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	listed, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(listed.Tools) < 20 {
		t.Fatalf("expected the full Scratchpad registry, got %d tools", len(listed.Tools))
	}
	code, stdout, stderr := runCLI(t, offlineSession(t), "", "tools")
	if code != 0 {
		t.Fatalf("tools exited %d: %s", code, stderr)
	}
	for _, name := range []string{"list-work", "save-work", "brief"} {
		if !strings.Contains(stdout, name+" ") {
			t.Errorf("missing work command %s", name)
		}
	}
	for _, tool := range listed.Tools {
		command := strings.ReplaceAll(tool.Name, "_", "-")
		if !strings.Contains(stdout, command+" ") {
			t.Errorf("tool %s missing from `scratchpad tools`", command)
		}
		code, schema, _ := runCLI(t, offlineSession(t), "", "tools", command)
		if code != 0 || !strings.Contains(schema, `"input"`) {
			t.Errorf("`scratchpad tools %s` did not describe the tool", command)
		}
	}
}

func TestCallFailsClosedWhenTheServiceIsMissing(t *testing.T) {
	code, _, stderr := runCLI(t, offlineSession(t), "", "search-memory", "-f", "query=x")
	if code != 1 || !strings.Contains(stderr, "search_memory") {
		t.Fatalf("expected a failed call, got %d %q", code, stderr)
	}
	code, _, stderr = runCLI(t, offlineSession(t), "", "no-such-tool")
	if code != 1 || stderr == "" {
		t.Fatalf("expected an unknown-tool error, got %d %q", code, stderr)
	}
}

func TestHelpVersionAndBadArguments(t *testing.T) {
	if code, out, _ := runCLI(t, offlineSession(t), "", "--help"); code != 0 || !strings.Contains(out, "Usage:") {
		t.Fatalf("help: %d %q", code, out)
	}
	if code, out, _ := runCLI(t, offlineSession(t), "", "--version"); code != 0 || !strings.HasPrefix(out, "scratchpad ") {
		t.Fatalf("version: %d %q", code, out)
	}
	if code, _, stderr := runCLI(t, offlineSession(t), "", "search-memory", "--bogus"); code != 2 || !strings.Contains(stderr, "unknown argument") {
		t.Fatalf("bad argument: %d %q", code, stderr)
	}
	if code, _, _ := runCLI(t, offlineSession(t), "", "tools", "nope"); code != 1 {
		t.Fatalf("unknown tool schema should fail, got %d", code)
	}
	failing := func(context.Context) (*mcp.ClientSession, error) { return nil, errors.New("service down") }
	if code, _, stderr := runCLI(t, failing, "", "search-memory"); code != 1 || !strings.Contains(stderr, "service down") {
		t.Fatalf("session error: %d %q", code, stderr)
	}
}

func TestParseFields(t *testing.T) {
	input := filepath.Join(t.TempDir(), "in.json")
	if err := os.WriteFile(input, []byte(`{"title":"From file","tags":["a"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	fields, text, err := parseFields([]string{
		"--input", input, "-f", "summary=a=b", "-F", "limit=3", "-F", "note=plain text", "--text",
	}, strings.NewReader(""))
	if err != nil {
		t.Fatal(err)
	}
	if !text || fields["title"] != "From file" || fields["summary"] != "a=b" || fields["limit"] != float64(3) ||
		fields["note"] != "plain text" || len(fields["tags"].([]any)) != 1 {
		t.Fatalf("unexpected fields %#v text=%v", fields, text)
	}
	fields, _, err = parseFields([]string{"--input", "-"}, strings.NewReader(`{"query":"stdin"}`))
	if err != nil || fields["query"] != "stdin" {
		t.Fatalf("stdin input: %#v %v", fields, err)
	}
	for _, bad := range [][]string{{"-f"}, {"-f", "novalue"}, {"--input", "-"}, {"--input"}, {"--input", "/nonexistent"}} {
		if _, _, err := parseFields(bad, strings.NewReader("not json")); err == nil {
			t.Errorf("expected an error for %v", bad)
		}
	}
	if toolName("record-decision") != "record_decision" {
		t.Fatal("dashes should map to underscores")
	}
}

type fakeStatus struct{ err error }

func (f fakeStatus) Status(context.Context) (localcapture.ServiceStatus, error) {
	return localcapture.ServiceStatus{Lifecycle: "running"}, f.err
}

func (f fakeStatus) GetConfiguration(context.Context) (localcapture.ServiceConfiguration, error) {
	return localcapture.ServiceConfiguration{ServerURL: "https://memory.example.test"}, nil
}

func (f fakeStatus) StatusWithEvents(ctx context.Context) (localcapture.ServiceStatus, error) {
	return f.Status(ctx)
}

func TestRequireServiceReportsUnavailableCollector(t *testing.T) {
	ctx := context.Background()
	if err := requireService(ctx, fakeStatus{}); err != nil {
		t.Fatal(err)
	}
	err := requireService(ctx, fakeStatus{err: localcapture.ErrServiceStoppedSentinel})
	if err == nil || !strings.Contains(err.Error(), "Start Capture Service") {
		t.Fatalf("stopped service should point at the app, got %v", err)
	}
	if err := requireService(ctx, fakeStatus{err: errors.New("boom")}); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("other errors should be wrapped, got %v", err)
	}
	var out, errOut bytes.Buffer
	if code := printStatus(ctx, fakeStatus{}, &out, &errOut); code != 0 || !strings.Contains(out.String(), "running") || !strings.Contains(out.String(), "memory.example.test") {
		t.Fatalf("status: %d %q", code, out.String())
	}
	if code := printStatus(ctx, fakeStatus{err: errors.New("down")}, &out, &errOut); code != 1 {
		t.Fatalf("status error should exit 1, got %d", code)
	}
}

func TestActivationConfinedToBundledCLIAndDefaultSocket(t *testing.T) {
	const command = "/Applications/Scratchpad.app/Contents/Helpers/scratchpad"
	if activationBundle(command, "") != "/Applications/Scratchpad.app" ||
		activationBundle(command, "/tmp/test.sock") != "" || activationBundle("/tmp/scratchpad", "") != "" {
		t.Fatal("unexpected activation eligibility")
	}
}

func TestActivationWaitsForReadyService(t *testing.T) {
	calls, starts := 0, 0
	probe := func(context.Context) (localcapture.ServiceStatus, error) {
		calls++
		if calls < 3 {
			return localcapture.ServiceStatus{}, localcapture.ErrServiceStoppedSentinel
		}
		return localcapture.ServiceStatus{Lifecycle: localcapture.LifecyclePaused}, nil
	}
	start := func(context.Context) error { starts++; return nil }
	status, err := serviceStatus(t.Context(), probe, start)
	if err != nil || starts != 1 || status.Lifecycle != localcapture.LifecyclePaused {
		t.Fatalf("startup: status=%v err=%v starts=%d", status.Lifecycle, err, starts)
	}
	failed := fakeStatus{err: localcapture.ErrStorageFailedSentinel}
	if _, err := serviceStatus(t.Context(), failed.Status, start); !errors.Is(err, failed.err) || starts != 1 {
		t.Fatalf("must not activate on storage failure: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	stopped := fakeStatus{err: localcapture.ErrServiceStoppedSentinel}
	_, err = serviceStatus(ctx, stopped.Status, func(context.Context) error { cancel(); return nil })
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("startup ignored cancellation: %v", err)
	}
}

func TestActivationNeverForcesRestartOrClearsManualStop(t *testing.T) {
	const bundle = "/Applications/Scratchpad Test.app"
	database := filepath.Join(t.TempDir(), "synthetic.sqlite")
	for _, registered := range []bool{true, false} {
		var commands [][]string
		err := requestActivation(t.Context(), bundle, database, func(cmd *exec.Cmd) error {
			commands = append(commands, cmd.Args)
			if !registered && len(commands) == 1 {
				return errors.New("login agent not registered")
			}
			return nil
		})
		if err != nil || len(commands) != 1 && registered || len(commands) != 2 && !registered {
			t.Fatalf("registered=%t commands=%v err=%v", registered, commands, err)
		}
		target := fmt.Sprintf("gui/%d/com.alexcatdad.scratchpad.service", os.Getuid())
		if !slices.Equal(commands[0], []string{"/bin/launchctl", "kickstart", target}) {
			t.Fatalf("unexpected launchd request: %v", commands)
		}
		if !registered && !slices.Equal(commands[1], []string{"/usr/bin/open", "-g", "-j", "-n", bundle, "--args", "--activate-service"}) {
			t.Fatalf("unexpected LaunchServices fallback: %v", commands)
		}
	}
}

func TestQueueRejectsIncompleteActions(t *testing.T) {
	for _, args := range [][]string{{"discard", "id"}, {"discard", "id", "--yes"}, {"assign", "id"}, {"unknown"}} {
		var out, diagnostics bytes.Buffer
		if code := run(t.Context(), append([]string{"queue"}, args...), nil, &out, &diagnostics, nil); code != 2 || out.Len() != 0 {
			t.Fatalf("%v returned %d", args, code)
		}
	}
}
