package localcapture

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLogFileRotatesAtCapWithPrivateModes(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Scratchpad")
	path := filepath.Join(dir, "service.log")
	w, err := OpenLogFile(path, 64)
	if err != nil {
		t.Fatal(err)
	}
	line := strings.Repeat("x", 39) + "\n"
	for i := 0; i < 3; i++ {
		if _, err = w.Write([]byte(line)); err != nil {
			t.Fatal(err)
		}
	}
	if err = w.Close(); err != nil {
		t.Fatal(err)
	}
	current, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if current.Size() > 64 || current.Mode().Perm() != 0600 {
		t.Fatalf("current log size %d mode %v", current.Size(), current.Mode().Perm())
	}
	if _, err = os.Stat(path + ".1"); err != nil {
		t.Fatalf("rotated log missing: %v", err)
	}
	info, err := os.Stat(dir)
	if err != nil || info.Mode().Perm() != 0700 {
		t.Fatalf("log directory mode %v, %v", info.Mode().Perm(), err)
	}

	// Reopening counts the existing size, so a restart cannot exceed the cap.
	w, err = OpenLogFile(path, 64)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = w.Write([]byte(line)); err != nil {
		t.Fatal(err)
	}
	_ = w.Close()
	if current, err = os.Stat(path); err != nil || current.Size() > 64 {
		t.Fatalf("log exceeded cap after reopen: %v", err)
	}
}

func TestLogFileRefusesSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	if err := os.WriteFile(target, nil, 0600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "service.log")
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
	if w, err := OpenLogFile(path, 1<<20); err == nil {
		_ = w.Close()
		t.Fatal("opened a symlinked log path")
	}
}

func TestLogFileStaysCappedWhenRotationFails(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "service.log")
	// A non-empty directory at path.1 makes every rename fail.
	if err := os.MkdirAll(filepath.Join(path+".1", "blocker"), 0700); err != nil {
		t.Fatal(err)
	}
	w, err := OpenLogFile(path, 64)
	if err != nil {
		t.Fatal(err)
	}
	line := strings.Repeat("x", 39) + "\n"
	for i := 0; i < 5; i++ {
		if _, err = w.Write([]byte(line)); err != nil {
			t.Fatal(err)
		}
	}
	_ = w.Close()
	if current, err := os.Stat(path); err != nil || current.Size() > 64 {
		t.Fatalf("log exceeded cap when rotation failed: %v", err)
	}
}

func TestLogFileKeepsExistingDirectoryMode(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0755); err != nil { //nolint:gosec // test fixture: a shared-readable log directory
		t.Fatal(err)
	}
	w, err := OpenLogFile(filepath.Join(dir, "service.log"), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	_ = w.Close()
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0755 {
		t.Fatalf("log directory mode changed to %v", info.Mode().Perm())
	}
}
