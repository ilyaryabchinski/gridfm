package testenv

import (
	"testing"

	"golang.org/x/sys/windows"
)

// MakeUnreadable makes opening path fail until the test ends. Windows has
// no unreadable mode bits, so an exclusive handle stands in for them.
func MakeUnreadable(t *testing.T, path string) {
	t.Helper()

	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	handle, err := windows.CreateFile(name, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = windows.CloseHandle(handle) })
}
