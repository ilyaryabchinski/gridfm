//go:build unix

package operations_test

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"gridfm/internal/operations"
)

// TestCopyRejectsSpecialFiles pins that special entries are rejected
// before any open: copying a named pipe with no writer used to block
// forever in os.Open, unreachable by cancellation, stalling the serial
// queue behind it.
func TestCopyRejectsSpecialFiles(t *testing.T) {
	t.Parallel()

	srcDir := t.TempDir()
	dstDir := t.TempDir()
	fifo := filepath.Join(srcDir, "pipe")
	if err := syscall.Mkfifo(fifo, 0o644); err != nil {
		t.Fatal(err)
	}

	mgr := operations.NewManager()
	enqueueErr := mgr.Enqueue(operations.Operation{
		ID:    "copy-fifo",
		Kind:  operations.OpCopy,
		Items: []operations.Item{{Source: fifo, Target: filepath.Join(dstDir, "pipe")}},
	})
	if enqueueErr != nil {
		t.Fatal(enqueueErr)
	}

	result := syncMgr(t, mgr, "copy-fifo")
	if result.Failed != 1 {
		t.Fatalf("result = %+v, want 1 failed", result)
	}
	if _, err := os.Lstat(filepath.Join(dstDir, "pipe")); !os.IsNotExist(err) {
		t.Errorf("no destination should exist for a rejected special file: %v", err)
	}
}
