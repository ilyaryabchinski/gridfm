//go:build !windows

package testenv

import (
	"os"
	"testing"
)

// MakeUnreadable makes opening path fail until the test ends, skipping
// the test for root, which ignores permissions.
func MakeUnreadable(t *testing.T, path string) {
	t.Helper()

	if os.Geteuid() == 0 {
		t.Skip("root bypasses file permissions, so an unreadable file cannot be simulated")
	}
	if err := os.Chmod(path, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(path, 0o644) }) //nolint:gosec // restores a throwaway fixture
}
