package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"github.com/alexcatdad/scratchpad/mcp/internal/localcapture"
)

// Only the installed bundle owns the default socket. Never start a different
// collector for custom endpoints, development builds or test fixtures.
func activationBundle(executable, socket string) string {
	if socket != "" && socket != localcapture.DefaultSocketPath() {
		return ""
	}
	bundle := filepath.Dir(filepath.Dir(filepath.Dir(executable)))
	if filepath.Ext(bundle) != ".app" || executable != filepath.Join(bundle, "Contents", "Helpers", "scratchpad") {
		return ""
	}
	return bundle
}

func activateService(ctx context.Context) error {
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	executable, err = filepath.EvalSymlinks(executable)
	if err != nil {
		return err
	}
	bundle := activationBundle(executable, os.Getenv("SCRATCHPAD_SERVICE_SOCKET"))
	if runtime.GOOS != "darwin" || bundle == "" {
		return errors.New("capture service is not running; check the service socket or choose Start Capture Service in Scratchpad")
	}
	database, err := localcapture.DefaultDatabasePath()
	if err != nil {
		return err
	}
	return requestActivation(ctx, bundle, database, func(cmd *exec.Cmd) error { return cmd.Run() })
}

func requestActivation(ctx context.Context, bundle, database string, run func(*exec.Cmd) error) error {
	if localcapture.ManuallyStopped(database) {
		return errors.New("collection is stopped; choose Start Capture Service in Scratchpad")
	}
	// No -k: a concurrent caller's collector must keep running. When the
	// login item is not registered, let LaunchServices run the bundle's
	// headless entry point. Neither path passes --explicit-start.
	target := fmt.Sprintf("gui/%d/com.alexcatdad.scratchpad.service", os.Getuid())
	kick := exec.CommandContext(ctx, "/bin/launchctl", "kickstart", target) //nolint:gosec // fixed service name and numeric UID of this process
	if err := run(kick); err == nil {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, "/usr/bin/open", "-g", "-j", "-n", bundle, "--args", "--activate-service") //nolint:gosec // absolute path of this command's enclosing app
	if err := run(cmd); err != nil {
		return fmt.Errorf("macOS could not activate the capture service; open Scratchpad to check its status: %w", err)
	}
	return nil
}

func serviceStatus(ctx context.Context, probe func(context.Context) (localcapture.ServiceStatus, error), activate func(context.Context) error) (localcapture.ServiceStatus, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	status, err := probe(ctx)
	if !errors.Is(err, localcapture.ErrServiceStoppedSentinel) {
		return status, err
	}
	if err := activate(ctx); err != nil {
		return status, err
	}
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return status, fmt.Errorf("capture service did not become ready; if collection was stopped, choose Start Capture Service in Scratchpad: %w", ctx.Err())
		case <-ticker.C:
			status, err = probe(ctx)
			if !errors.Is(err, localcapture.ErrServiceStoppedSentinel) {
				return status, err
			}
		}
	}
}
