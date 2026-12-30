//go:build !windows

package open

import (
	"context"
	"fmt"
	"os/exec"
	"runtime"
)

// defaultEditor is empty: without $VISUAL or $EDITOR there is no editor
// that can be assumed to exist.
const defaultEditor = ""

// DesktopCommand returns the system opener for this platform.
func DesktopCommand() string {
	if runtime.GOOS == "darwin" {
		return "/usr/bin/open"
	}

	return "xdg-open"
}

// Desktop opens path with the desktop opener and waits for it, so failures
// after it started are reported too.
func Desktop(ctx context.Context, path string) error {
	program := DesktopCommand()
	//nolint:gosec // the platform opener is fixed; the path is an argument, never a shell string
	cmd := exec.CommandContext(ctx, program, path)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start %s: %w", program, err)
	}
	if err := cmd.Wait(); err != nil {
		return fmt.Errorf("%s: %w", program, err)
	}

	return nil
}

// EditorProcess builds the process that edits path.
func EditorProcess(ctx context.Context, program string, args []string, path string) (*exec.Cmd, error) {
	all := append(append([]string{}, args...), path)

	//nolint:gosec // program and arguments come from trusted env config; no shell involved
	return exec.CommandContext(ctx, program, all...), nil
}
