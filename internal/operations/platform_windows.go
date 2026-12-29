package operations

import (
	"fmt"
	"strings"

	"golang.org/x/sys/windows"
)

// errCrossDevice is what a rename returns when the target lives on a
// different volume. The syscall package's EXDEV is a placeholder on
// Windows that no system call returns.
var errCrossDevice = windows.ERROR_NOT_SAME_DEVICE

// validateName rejects names Windows would reinterpret instead of
// refusing: a colon addresses a hidden stream, trailing dots and spaces
// are stripped, and device names never reach the disk.
func validateName(name string) error {
	for _, r := range name {
		if r < ' ' || strings.ContainsRune(`<>:"/\|?*`, r) {
			return fmt.Errorf("%w: %q contains %q", ErrInvalidName, name, r)
		}
	}
	if strings.HasSuffix(name, ".") || strings.HasSuffix(name, " ") {
		return fmt.Errorf("%w: %q ends with a dot or space", ErrInvalidName, name)
	}
	if isDeviceName(name) {
		return fmt.Errorf("%w: %q is reserved by Windows", ErrInvalidName, name)
	}

	return nil
}

// isDeviceName matches DOS device names, which stay reserved when an
// extension follows.
func isDeviceName(name string) bool {
	stem, _, _ := strings.Cut(name, ".")
	stem = strings.ToUpper(strings.TrimRight(stem, " "))
	switch stem {
	case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$":
		return true
	}
	for _, prefix := range []string{"COM", "LPT"} {
		if digit, ok := strings.CutPrefix(stem, prefix); ok {
			switch digit {
			case "1", "2", "3", "4", "5", "6", "7", "8", "9", "¹", "²", "³":
				return true
			}
		}
	}

	return false
}
