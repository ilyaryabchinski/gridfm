package browser_test

import (
	"os/exec"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"

	"gridfm/internal/browser"
)

func TestReadDirReadsWindowsAttributes(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "plain.txt"), "x")
	for name, attrs := range map[string]uint32{
		"hidden.txt": windows.FILE_ATTRIBUTE_HIDDEN,
		"cloud.png":  windows.FILE_ATTRIBUTE_OFFLINE,
	} {
		path := filepath.Join(dir, name)
		mustWrite(t, path, "x")
		ptr, err := windows.UTF16PtrFromString(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := windows.SetFileAttributes(ptr, attrs); err != nil {
			t.Fatal(err)
		}
	}
	mustMkdir(t, filepath.Join(dir, "target"))
	link := filepath.Join(dir, "link")
	if out, err := exec.CommandContext(t.Context(), "cmd", "/c", "mklink", "/J", link,
		filepath.Join(dir, "target")).CombinedOutput(); err != nil {
		t.Fatalf("mklink: %v: %s", err, out)
	}

	entries, err := browser.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Hidden != (e.Name == "hidden.txt") || e.CloudOnly != (e.Name == "cloud.png") ||
			e.Symlink != (e.Name == "link") {
			t.Errorf("%s: hidden = %v, cloud = %v, link = %v", e.Name, e.Hidden, e.CloudOnly, e.Symlink)
		}
	}
	if got := len(browser.FilterEntries(entries, false, "")); got != len(entries)-1 {
		t.Errorf("%d of %d entries visible, want one hidden", got, len(entries))
	}
}
