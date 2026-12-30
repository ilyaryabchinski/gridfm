package operations

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"

	"gridfm/internal/testenv"
)

func write(t *testing.T, path, content string) {
	t.Helper()

	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	return string(data)
}

// junction creates a directory junction, which needs no privilege.
func junction(t *testing.T, target, link string) {
	t.Helper()

	if out, err := exec.CommandContext(t.Context(), "cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
		t.Fatalf("mklink: %v: %s", err, out)
	}
}

func TestRecycleKeepsFileRestorable(t *testing.T) {
	t.Parallel()

	src := filepath.Join(t.TempDir(), "gridfm recycle ünïcode.txt")
	write(t, src, "restorable")
	t.Cleanup(func() { testenv.PurgeRecycled(t, src) })

	dest, err := recycle(src)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(src); !os.IsNotExist(err) {
		t.Errorf("source should be gone, got %v", err)
	}
	if got := read(t, dest); got != "restorable" {
		t.Errorf("recycled content = %q", got)
	}
	// The record Explorer restores from must name the original location.
	if found := testenv.FindRecycled(t, src); found != dest {
		t.Errorf("recycle record points at %q, want %q", found, dest)
	}
}

func TestRecycleDirectory(t *testing.T) {
	t.Parallel()

	src := filepath.Join(t.TempDir(), "gridfm-recycle-dir")
	if err := os.MkdirAll(filepath.Join(src, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(src, "sub", "inner.txt"), "inner")
	t.Cleanup(func() { testenv.PurgeRecycled(t, src) })

	dest, err := recycle(src)
	if err != nil {
		t.Fatal(err)
	}
	if got := read(t, filepath.Join(dest, "sub", "inner.txt")); got != "inner" {
		t.Errorf("recycled content = %q", got)
	}
}

func TestRecycleJunctionLeavesTargetAlone(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	target := filepath.Join(root, "target")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(target, "keep.txt"), "keep")
	link := filepath.Join(root, "link")
	junction(t, target, link)
	t.Cleanup(func() { testenv.PurgeRecycled(t, link) })

	if _, err := recycle(link); err != nil {
		t.Fatal(err)
	}
	if got := read(t, filepath.Join(target, "keep.txt")); got != "keep" {
		t.Errorf("junction target content = %q", got)
	}
	if _, err := os.Lstat(link); !os.IsNotExist(err) {
		t.Errorf("junction should be gone, got %v", err)
	}
}

func TestRecycleFailureKeepsSource(t *testing.T) {
	t.Parallel()

	src := filepath.Join(t.TempDir(), "locked.txt")
	write(t, src, "in use")
	testenv.MakeUnreadable(t, src)
	t.Cleanup(func() { testenv.PurgeRecycled(t, src) })

	if _, err := recycle(src); err == nil {
		t.Error("recycling a file in use must report an error")
	}
	if _, err := os.Lstat(src); err != nil {
		t.Errorf("source must survive: %v", err)
	}
	if _, err := recycle(filepath.Join(t.TempDir(), "ghost")); err == nil {
		t.Error("recycling a missing path must report an error")
	}
}

// TestRecycleRefusesPermanentDelete pins the veto itself: without the
// recycle flag the shell is about to delete for good.
func TestRecycleRefusesPermanentDelete(t *testing.T) {
	t.Parallel()

	sink := &recycleSink{}
	if hr := sinkPreDelete(sink, 0, 0); hr != hrAbort || !sink.refused {
		t.Errorf("permanent delete: hr = %#x, refused = %v", hr, sink.refused)
	}
	sink = &recycleSink{}
	if hr := sinkPreDelete(sink, tsfDeleteRecycleIfPossible, 0); hr != hrOK || sink.refused {
		t.Errorf("recycling delete: hr = %#x, refused = %v", hr, sink.refused)
	}
}

// TestRecycleKeepsNetworkFile runs the veto against the real shell: a
// network path has no Recycle Bin, so the shell would delete for good.
func TestRecycleKeepsNetworkFile(t *testing.T) {
	t.Parallel()

	local := filepath.Join(t.TempDir(), "share.txt")
	write(t, local, "keep")
	unc := `\\localhost\` + strings.Replace(local, ":", "$", 1)
	if _, err := os.Stat(unc); err != nil {
		t.Skipf("the local admin share is unavailable: %v", err)
	}

	if _, err := recycle(unc); !errors.Is(err, errNotRecyclable) {
		t.Errorf("recycle = %v, want errNotRecyclable", err)
	}
	if got := read(t, local); got != "keep" {
		t.Errorf("source content = %q", got)
	}
}

func TestCopyKeepsStreamsAndAttributes(t *testing.T) {
	t.Parallel()

	const mark = "[ZoneTransfer]\r\nZoneId=3\r\n"
	dir := t.TempDir()
	src := filepath.Join(dir, "download.txt")
	write(t, src, "content")
	write(t, src+":Zone.Identifier", mark)
	want := uint32(windows.FILE_ATTRIBUTE_HIDDEN | windows.FILE_ATTRIBUTE_READONLY)
	if err := setAttributes(src, want); err != nil {
		t.Fatal(err)
	}

	dst := filepath.Join(dir, "copy.txt")
	if err := copyEntry(context.Background(), src, dst, nil, nil); err != nil {
		t.Fatal(err)
	}
	if got := read(t, dst); got != "content" {
		t.Errorf("content = %q", got)
	}
	if got := read(t, dst+":Zone.Identifier"); got != mark {
		t.Errorf("download mark = %q", got)
	}
	attrs, err := attributes(dst)
	if err != nil {
		t.Fatal(err)
	}
	if attrs&want != want {
		t.Errorf("attributes = %#x, want %#x set", attrs, want)
	}
}

func TestRemoveAllDoesNotEnterJunctions(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	target := filepath.Join(root, "target")
	tree := filepath.Join(root, "tree")
	for _, dir := range []string{target, tree} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write(t, filepath.Join(target, "keep.txt"), "keep")
	junction(t, target, filepath.Join(tree, "link"))

	if err := removeAll(context.Background(), tree); err != nil {
		t.Fatal(err)
	}
	if got := read(t, filepath.Join(target, "keep.txt")); got != "keep" {
		t.Errorf("junction target content = %q", got)
	}
}

func TestValidateNameRejectsReinterpretedNames(t *testing.T) {
	t.Parallel()

	for _, name := range []string{
		"foo:bar", "a?b", "a*b", "a|b", `a"b`, "a<b", "tab\tname",
		"trailing.", "trailing ", "CON", "nul", "Com1.txt", "lpt9", "NUL .txt", "COM¹",
	} {
		op := Operation{ID: "create", Kind: OpCreateFile, Items: []Item{{Target: filepath.Join(`C:\d`, name)}}}
		if err := validateOperation(op); !errors.Is(err, ErrInvalidName) {
			t.Errorf("create %q = %v, want ErrInvalidName", name, err)
		}
	}
	for _, name := range []string{"notes.txt", ".gitignore", "console", "COM10", "com", "a b.c", "ünï"} {
		if err := validateName(name); err != nil {
			t.Errorf("validateName(%q) = %v", name, err)
		}
	}
}

// TestMoveBetweenVolumes runs against a second real volume, since the
// error a cross-volume rename returns is the thing under test.
func TestMoveBetweenVolumes(t *testing.T) {
	t.Parallel()

	base := os.Getenv("GRIDFM_TEST_OTHER_VOLUME")
	srcDir := t.TempDir()
	if base == "" || filepath.VolumeName(base) == filepath.VolumeName(srcDir) {
		t.Skip("set GRIDFM_TEST_OTHER_VOLUME to a directory on another drive")
	}
	dstDir, err := os.MkdirTemp(base, "gridfm-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dstDir) })

	file := filepath.Join(srcDir, "a.txt")
	write(t, file, "file")
	tree := filepath.Join(srcDir, "tree")
	if err := os.Mkdir(tree, 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(tree, "b.txt"), "nested")

	for _, src := range []string{file, tree} {
		if err := moveEntry(context.Background(), src, filepath.Join(dstDir, filepath.Base(src)), nil, nil); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Lstat(src); !os.IsNotExist(err) {
			t.Errorf("%s should be gone, got %v", src, err)
		}
	}
	if got := read(t, filepath.Join(dstDir, "a.txt")); got != "file" {
		t.Errorf("moved file = %q", got)
	}
	if got := read(t, filepath.Join(dstDir, "tree", "b.txt")); got != "nested" {
		t.Errorf("moved tree = %q", got)
	}
}
