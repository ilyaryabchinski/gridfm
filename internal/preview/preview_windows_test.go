package preview

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

func setAttributes(t *testing.T, path string, attrs uint32) {
	t.Helper()

	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := windows.SetFileAttributes(name, attrs); err != nil {
		t.Fatal(err)
	}
}

// TestInspectDoesNotDownloadCloudFiles uses the offline attribute, which
// cloud providers set on files whose content is elsewhere.
func TestInspectDoesNotDownloadCloudFiles(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "remote.txt")
	if err := os.WriteFile(path, []byte("content\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	info, err := Inspect(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.CloudOnly || len(info.Preview) != 1 || info.Preview[0] != "content" {
		t.Errorf("local file: cloud = %v, preview = %q", info.CloudOnly, info.Preview)
	}

	setAttributes(t, path, windows.FILE_ATTRIBUTE_OFFLINE)
	info, err = Inspect(path)
	if err != nil {
		t.Fatal(err)
	}
	if !info.CloudOnly || info.Preview != nil {
		t.Errorf("cloud file: cloud = %v, preview = %q", info.CloudOnly, info.Preview)
	}
}

func TestInspectJunctionShowsTarget(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if out, err := exec.CommandContext(t.Context(), "cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
		t.Fatalf("mklink: %v: %s", err, out)
	}

	info, err := Inspect(link)
	if err != nil {
		t.Fatal(err)
	}
	if !info.Symlink || filepath.Base(info.LinkTarget) != "target" || info.TargetMissing {
		t.Errorf("junction = %+v", info)
	}
}
