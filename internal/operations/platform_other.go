//go:build !windows

package operations

import "syscall"

// errCrossDevice is the errno a rename returns when the target lives on a
// different filesystem than the source.
var errCrossDevice = syscall.EXDEV // fixed platform errno

// validateName accepts every name: the kernel itself refuses the few it
// cannot store.
func validateName(string) error { return nil }
