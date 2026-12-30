package testenv

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"

	"golang.org/x/sys/windows"
)

// FindRecycled returns the Recycle Bin file holding what used to be at
// path, empty when there is none.
func FindRecycled(t *testing.T, path string) string {
	t.Helper()

	path = filepath.Join(longPath(t, filepath.Dir(path)), filepath.Base(path))
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(filepath.VolumeName(path)+`\`, "$Recycle.Bin", user.User.Sid.String())

	var want bytes.Buffer
	if writeErr := binary.Write(&want, binary.LittleEndian, utf16.Encode([]rune(path+"\x00"))); writeErr != nil {
		t.Fatal(writeErr)
	}

	// Every $Rxxxxxx entry has a $Ixxxxxx record ending in its old path.
	records, err := filepath.Glob(filepath.Join(bin, "$I*"))
	if err != nil {
		t.Fatal(err)
	}
	for _, record := range records {
		data, readErr := os.ReadFile(record) //nolint:gosec // the user's own recycle records
		if readErr == nil && bytes.HasSuffix(data, want.Bytes()) {
			return filepath.Join(bin, "$R"+strings.TrimPrefix(filepath.Base(record), "$I"))
		}
	}

	return ""
}

// longPath expands 8.3 names such as RUNNER~1, which temp directories may
// contain but recycle records never do.
func longPath(t *testing.T, dir string) string {
	t.Helper()

	name, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]uint16, windows.MAX_LONG_PATH)
	n, err := windows.GetLongPathName(name, &buf[0], uint32(len(buf)))
	if err != nil {
		t.Fatal(err)
	}

	return windows.UTF16ToString(buf[:n])
}

// PurgeRecycled removes a test fixture from the Recycle Bin again.
func PurgeRecycled(t *testing.T, path string) {
	t.Helper()

	if entry := FindRecycled(t, path); entry != "" {
		_ = os.RemoveAll(entry)
		_ = os.Remove(filepath.Join(filepath.Dir(entry), "$I"+strings.TrimPrefix(filepath.Base(entry), "$R")))
	}
}
