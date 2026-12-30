package open_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gridfm/internal/open"
)

// TestBatchEditorDoesNotRunFileNames runs a real batch file: cmd.exe
// splits an unquoted "a&mkdir pwned" into two commands.
func TestBatchEditorDoesNotRunFileNames(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), "with space")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	editor := filepath.Join(dir, "editor.cmd")
	if err := os.WriteFile(editor, []byte("@echo [%1] [%2]\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"plain.txt", "a&mkdir pwned", "c^d.txt", "(e) f.txt"} {
		path := filepath.Join(dir, name)
		cmd, err := open.EditorProcess(t.Context(), editor, []string{"--wait"}, path)
		if err != nil {
			t.Fatal(err)
		}
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Errorf("%s: %v: %s", name, err, out)
		}
		if want := `["--wait"] ["` + path + `"]`; strings.TrimSpace(string(out)) != want {
			t.Errorf("%s: editor saw %q, want %q", name, out, want)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "pwned")); err == nil {
		t.Error("a file name was executed")
	}

	if _, err := open.EditorProcess(t.Context(), editor, nil, `C:\%PATH%.txt`); err == nil {
		t.Error("a path cmd.exe would expand must be rejected")
	}
}

func TestEditorDefaultsToNotepad(t *testing.T) {
	t.Setenv("VISUAL", "")
	t.Setenv("EDITOR", "")

	program, _, ok := open.EditorCommand()
	if !ok || program != "notepad.exe" {
		t.Errorf("EditorCommand() = %q, %v", program, ok)
	}
}

func TestScriptsOpenInEditorInsteadOfRunning(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"a.bat", "a.CMD", "a.ps1", "a.vbs", "a.reg", "a.js"} {
		if open.TargetFor(`C:\d\`+name) != open.TargetEditor {
			t.Errorf("%s would run on enter", name)
		}
	}
}

// TestDesktopLaunches uses a batch file as the document, because its
// handler exists on every machine and leaves a trace.
func TestDesktopLaunches(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	script := filepath.Join(dir, "document.cmd")
	if err := os.WriteFile(script, []byte("@mkdir opened\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := open.Desktop(t.Context(), script); err != nil {
		t.Fatal(err)
	}
	for range 200 {
		if _, err := os.Stat(filepath.Join(dir, "opened")); err == nil {
			time.Sleep(500 * time.Millisecond) // let the console leave dir before cleanup

			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Error("the document never opened")
}

func TestDesktopReportsMissingFile(t *testing.T) {
	t.Parallel()

	if err := open.Desktop(t.Context(), filepath.Join(t.TempDir(), "ghost.png")); err == nil {
		t.Error("opening a missing file must fail")
	}
}
