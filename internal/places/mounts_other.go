//go:build !linux && !darwin && !windows

package places

func Mounts() []Place { return nil }
