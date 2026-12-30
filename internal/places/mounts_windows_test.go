package places

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestMountsListTheDriveInUse(t *testing.T) {
	t.Parallel()

	letter := filepath.VolumeName(t.TempDir())
	drives := Mounts()
	if !slices.ContainsFunc(drives, func(p Place) bool {
		return strings.EqualFold(p.Path, letter+`\`) && strings.HasPrefix(p.Label, p.Path[:2])
	}) {
		t.Errorf("Mounts() = %+v, want %s", drives, letter)
	}
}
