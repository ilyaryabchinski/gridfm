package open_test

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"gridfm/internal/open"
)

func TestTargetForTextLikeFiles(t *testing.T) {
	t.Parallel()

	editorCases := []string{
		"/d/main.go", "/d/notes.md", "/d/README", "/d/Makefile",
		"/d/Dockerfile", "/d/data.json", "/d/script.sh", "/d/.gitignore",
	}
	for _, path := range editorCases {
		if got := open.TargetFor(path); got != open.TargetEditor {
			t.Errorf("TargetFor(%q) = %v, want editor", path, got)
		}
	}

	desktopCases := []string{"/d/logo.png", "/d/song.mp3", "/d/archive.zip", "/d/blob"}
	for _, path := range desktopCases {
		if got := open.TargetFor(path); got != open.TargetDesktop {
			t.Errorf("TargetFor(%q) = %v, want desktop", path, got)
		}
	}
}

func TestEditorCommandPrefersVisual(t *testing.T) {
	t.Setenv("VISUAL", "code --wait")
	t.Setenv("EDITOR", "vim")

	program, args, ok := open.EditorCommand()
	if !ok || program != "code" || len(args) != 1 || args[0] != "--wait" {
		t.Errorf("EditorCommand() = %q, %v, %v; want code [--wait], true", program, args, ok)
	}
}

func TestEditorCommandFallsBackToEditor(t *testing.T) {
	t.Setenv("VISUAL", "")
	t.Setenv("EDITOR", "nvim")

	program, _, ok := open.EditorCommand()
	if !ok || program != "nvim" {
		t.Errorf("EditorCommand() = %q, %v; want nvim, true", program, ok)
	}
}

func TestEditorCommandKeepsQuotedPathsWhole(t *testing.T) {
	t.Setenv("VISUAL", "")
	dir := filepath.Join(t.TempDir(), "Program Files")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	program := filepath.Join(dir, "O'Brien.exe")
	if err := os.WriteFile(program, nil, 0o755); err != nil {
		t.Fatal(err)
	}

	for value, wantArgs := range map[string][]string{
		program:                         {},
		`"` + program + `"`:             {},
		`"` + program + `" -n '' "a b"`: {"-n", "", "a b"},
	} {
		t.Setenv("EDITOR", value)
		got, args, ok := open.EditorCommand()
		if !ok || got != program || !slices.Equal(args, wantArgs) {
			t.Errorf("EDITOR=%s: %q, %q, %v", value, got, args, ok)
		}
	}
}

func TestEditorCommandWithoutConfiguration(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows always has Notepad")
	}
	t.Setenv("VISUAL", "")
	t.Setenv("EDITOR", "   ")

	_, _, ok := open.EditorCommand()
	if ok {
		t.Error("EditorCommand should report missing configuration")
	}
}
