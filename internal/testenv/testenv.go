// Package testenv holds test helpers for behavior that differs between
// platforms.
package testenv

import (
	"errors"
	"os"
	"runtime"
	"syscall"
	"testing"
)

// errPrivilegeNotHeld is ERROR_PRIVILEGE_NOT_HELD, which Windows returns
// for symlink creation without Developer Mode or elevation.
const errPrivilegeNotHeld = syscall.Errno(1314)

// Symlink creates a symlink, skipping the test when Windows denies the
// privilege.
func Symlink(t *testing.T, target, link string) {
	t.Helper()

	err := os.Symlink(target, link)
	if runtime.GOOS == "windows" && errors.Is(err, errPrivilegeNotHeld) {
		t.Skip("creating symlinks needs Developer Mode or an elevated shell")
	}
	if err != nil {
		t.Fatal(err)
	}
}

// SetHome points the user's home directory at dir for the test.
func SetHome(t *testing.T, dir string) {
	t.Helper()

	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
}

// IsolateUserDirs points the config and data locations at a temporary
// directory for a whole test binary, so no test writes to the real ones.
// Call it from TestMain and run the returned cleanup last.
func IsolateUserDirs() (func(), error) {
	dir, err := os.MkdirTemp("", "gridfm-test-")
	if err != nil {
		return nil, err
	}
	for _, key := range []string{"XDG_CONFIG_HOME", "XDG_DATA_HOME"} {
		if err := os.Setenv(key, dir); err != nil {
			return nil, err
		}
	}

	return func() { _ = os.RemoveAll(dir) }, nil
}
