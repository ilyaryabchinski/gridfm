package open

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
)

// defaultEditor is used when neither $VISUAL nor $EDITOR is set, which is
// the normal state of a Windows account.
const defaultEditor = "notepad.exe"

// errBatchPercent rejects a path that a batch file would alter: cmd.exe
// expands %NAME% even inside quotes.
var errBatchPercent = errors.New("this editor is a batch file and cannot open a path containing %")

// Desktop opens path with its associated application, as Explorer does.
func Desktop(_ context.Context, path string) error {
	file, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return fmt.Errorf("open %q: %w", path, err)
	}
	dir, err := windows.UTF16PtrFromString(filepath.Dir(path))
	if err != nil {
		return fmt.Errorf("open %q: %w", path, err)
	}

	// Shell extensions expect COM, whose state belongs to the OS thread.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	const alreadyInitialized = syscall.Errno(1) // S_FALSE
	initErr := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED|windows.COINIT_DISABLE_OLE1DDE)
	if initErr == nil || errors.Is(initErr, alreadyInitialized) {
		defer windows.CoUninitialize()
	}

	if err := windows.ShellExecute(0, nil, file, nil, dir, windows.SW_SHOWNORMAL); err != nil {
		return fmt.Errorf("open %q: %w", path, err)
	}

	return nil
}

// EditorProcess builds the process that edits path. Editors such as VS
// Code install a batch file as their command, and cmd.exe would run parts
// of an unquoted file name like "a&b.txt", so those get every argument
// quoted.
func EditorProcess(ctx context.Context, program string, args []string, path string) (*exec.Cmd, error) {
	all := append(append([]string{}, args...), path)
	cmd := exec.CommandContext(ctx, program, all...) //nolint:gosec // trusted env configuration

	if ext := strings.ToLower(filepath.Ext(cmd.Path)); cmd.Err != nil || ext != ".bat" && ext != ".cmd" {
		return cmd, nil // a lookup failure surfaces when the command runs
	}

	quoted := []string{`"` + cmd.Path + `"`}
	for _, arg := range all {
		if strings.Contains(arg, "%") {
			return nil, errBatchPercent
		}
		quoted = append(quoted, `"`+strings.ReplaceAll(arg, `"`, "")+`"`)
	}

	system, err := windows.GetSystemDirectory()
	if err != nil {
		return nil, fmt.Errorf("locate cmd.exe: %w", err)
	}
	// With /s, cmd.exe strips exactly the outer pair of quotes.
	shell := exec.CommandContext(ctx, filepath.Join(system, "cmd.exe")) //nolint:gosec // fixed system binary
	shell.SysProcAttr = &syscall.SysProcAttr{
		CmdLine: `cmd.exe /d /v:off /s /c "` + strings.Join(quoted, " ") + `"`,
	}

	return shell, nil
}
