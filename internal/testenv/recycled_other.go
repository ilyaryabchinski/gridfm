//go:build !windows

package testenv

import "testing"

// PurgeRecycled does nothing: only Windows tests reach a real trash that
// needs cleaning up.
func PurgeRecycled(_ *testing.T, _ string) {}
