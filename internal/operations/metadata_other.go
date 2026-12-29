//go:build !darwin && !windows

package operations

func copyMetadata(_, _ string) error { return nil }
