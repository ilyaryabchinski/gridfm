// Package open classifies files for opening and builds the corresponding
// commands: text files go to the user's editor, everything else to the
// desktop opener. Paths are always passed as arguments, never interpolated
// into shell strings.
package open

import (
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

// Target is the handler chosen for a file.
type Target int

const (
	// TargetEditor opens the file in $VISUAL or $EDITOR.
	TargetEditor Target = iota
	// TargetDesktop hands the file to the platform desktop opener.
	TargetDesktop
)

// editorExts are text-like extensions opened in the editor. Scripts belong
// here even where the desktop would run them: opening must never execute.
//
//nolint:gochecknoglobals // static lookup table, never mutated
var editorExts = map[string]bool{
	".bash": true, ".bat": true, ".cmd": true, ".c": true, ".cc": true, ".conf": true, ".cpp": true,
	".css": true, ".csv": true, ".env": true, ".go": true, ".h": true,
	".hpp": true, ".hs": true, ".html": true, ".ini": true, ".java": true,
	".js": true, ".json": true, ".log": true, ".lua": true, ".md": true,
	".php": true, ".ps1": true, ".psm1": true, ".py": true, ".rb": true, ".reg": true, ".rs": true, ".scss": true,
	".sh": true, ".sql": true, ".svg": true, ".toml": true, ".ts": true,
	".txt": true, ".vbs": true, ".xml": true, ".yaml": true, ".yml": true, ".zsh": true,
}

// editorNames are extension-less text files opened in the editor.
//
//nolint:gochecknoglobals // static lookup table, never mutated
var editorNames = map[string]bool{
	"dockerfile": true, "gitignore": true, "license": true, "makefile": true,
	"readme": true,
}

// TargetFor classifies a path. Anything text-like goes to the editor; the
// rest goes to the desktop opener.
func TargetFor(path string) Target {
	base := strings.ToLower(filepath.Base(path))
	// Dotfiles such as .gitignore match their extension-less name.
	if editorNames[strings.TrimPrefix(base, ".")] {
		return TargetEditor
	}
	if editorExts[strings.ToLower(filepath.Ext(path))] {
		return TargetEditor
	}

	return TargetDesktop
}

// EditorCommand returns the editor command from $VISUAL, then $EDITOR, then
// the platform default. The bool is false when there is none.
func EditorCommand() (string, []string, bool) {
	for _, key := range []string{"VISUAL", "EDITOR"} {
		value := strings.TrimSpace(execEnv(key))
		if value != "" {
			fields := splitCommand(value)

			return fields[0], fields[1:], true
		}
	}

	return defaultEditor, nil, defaultEditor != ""
}

// splitCommand splits an editor setting into program and arguments. Quotes
// group words, and a value naming an existing file is taken whole, so
// "C:\Program Files\..." works with or without them.
func splitCommand(value string) []string {
	if info, err := os.Stat(value); err == nil && !info.IsDir() {
		return []string{value}
	}

	var (
		fields  []string
		field   strings.Builder
		started bool
		quote   rune
	)
	for _, r := range value {
		switch {
		case quote != 0 && r == quote:
			quote = 0
		case quote != 0:
			field.WriteRune(r)
		case r == '"', r == '\'' && !started: // an inner apostrophe is part of a name
			quote = r
			started = true
		case unicode.IsSpace(r):
			if started {
				fields = append(fields, field.String())
				field.Reset()
				started = false
			}
		default:
			field.WriteRune(r)
			started = true
		}
	}
	if started {
		fields = append(fields, field.String())
	}

	return fields
}
