package localcapture

import (
	"io"
	"os"
	"path/filepath"
	"sync"
	"syscall"
)

// logFile is a private append-only log that keeps at most one previous
// generation (path.1), so the service log never exceeds about 2×maxBytes.
type logFile struct {
	mu       sync.Mutex
	path     string
	maxBytes int64
	size     int64
	file     *os.File
}

// OpenLogFile opens path for appending, refusing a symlink at path or a
// symlinked or foreign parent directory, and rotates it to path.1 whenever a
// write would exceed maxBytes. A missing directory is created 0700; an existing
// one keeps its permissions.
func OpenLogFile(path string, maxBytes int64) (io.WriteCloser, error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	if fi, err := os.Lstat(dir); err != nil || !fi.IsDir() || !ownedByCurrentUser(fi) {
		return nil, ErrStorageFailedSentinel
	}
	l := &logFile{path: path, maxBytes: maxBytes}
	if err := l.open(0); err != nil {
		return nil, err
	}
	return l, nil
}

func (l *logFile) open(flags int) error {
	file, err := os.OpenFile(l.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY|syscall.O_NOFOLLOW|flags, 0600)
	if err != nil {
		return err
	}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return err
	}
	l.file, l.size = file, info.Size()
	return nil
}

func (l *logFile) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file == nil {
		return 0, os.ErrClosed
	}
	if l.size > 0 && l.size+int64(len(p)) > l.maxBytes {
		_ = l.file.Close()
		l.file = nil
		// A failed rename truncates the current file instead, so logging stays
		// available without exceeding the cap.
		flags := 0
		if os.Rename(l.path, l.path+".1") != nil {
			flags = os.O_TRUNC
		}
		if err := l.open(flags); err != nil {
			return 0, err
		}
	}
	n, err := l.file.Write(p)
	l.size += int64(n)
	return n, err
}

func (l *logFile) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file == nil {
		return nil
	}
	err := l.file.Close()
	l.file = nil
	return err
}
