package operations

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// copiedAttributes are the attributes that describe the entry itself.
// Others, such as compression or cloud state, belong to the volume.
const copiedAttributes = windows.FILE_ATTRIBUTE_READONLY |
	windows.FILE_ATTRIBUTE_HIDDEN |
	windows.FILE_ATTRIBUTE_SYSTEM |
	windows.FILE_ATTRIBUTE_ARCHIVE |
	windows.FILE_ATTRIBUTE_NOT_CONTENT_INDEXED

var (
	kernel32            = windows.NewLazySystemDLL("kernel32.dll")
	procFindFirstStream = kernel32.NewProc("FindFirstStreamW")
	procFindNextStream  = kernel32.NewProc("FindNextStreamW")
)

// copyMetadata carries over what a plain byte copy loses: alternate data
// streams, including the Zone.Identifier mark on downloaded files, and
// file attributes.
func copyMetadata(src, dst string) error {
	info, err := os.Lstat(src)
	if err != nil {
		return fmt.Errorf("lstat %q: %w", src, err)
	}
	if info.Mode()&fs.ModeSymlink != 0 {
		return nil // stream and attribute calls would reach through the link
	}

	srcAttrs, err := attributes(src)
	if err != nil {
		return err
	}
	dstAttrs, err := attributes(dst)
	if err != nil {
		return err
	}

	// A read-only destination refuses new streams; the final attributes
	// restore the flag.
	if dstAttrs&windows.FILE_ATTRIBUTE_READONLY != 0 {
		dstAttrs &^= windows.FILE_ATTRIBUTE_READONLY
		if err := setAttributes(dst, dstAttrs); err != nil {
			return err
		}
	}
	if err := copyStreams(src, dst); err != nil {
		return err
	}

	return setAttributes(dst, dstAttrs&^copiedAttributes|srcAttrs&copiedAttributes)
}

func attributes(path string) (uint32, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, fmt.Errorf("attributes %q: %w", path, err)
	}
	attrs, err := windows.GetFileAttributes(name)
	if err != nil {
		return 0, fmt.Errorf("attributes %q: %w", path, err)
	}

	return attrs, nil
}

func setAttributes(path string, attrs uint32) error {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return fmt.Errorf("set attributes %q: %w", path, err)
	}
	if err := windows.SetFileAttributes(name, attrs); err != nil {
		return fmt.Errorf("set attributes %q: %w", path, err)
	}

	return nil
}

func copyStreams(src, dst string) error {
	streams, err := alternateStreams(src)
	if err != nil {
		return fmt.Errorf("list streams %q: %w", src, err)
	}
	if len(streams) == 0 || !supportsStreams(dst) {
		return nil
	}
	for _, stream := range streams {
		if err := copyStream(src+stream, dst+stream); err != nil {
			return fmt.Errorf("copy stream %q: %w", src+stream, err)
		}
	}

	return nil
}

func copyStream(src, dst string) error {
	in, err := os.Open(src) //nolint:gosec // derived from a user-selected entry
	if err != nil {
		return err
	}
	defer in.Close() //nolint:errcheck // read-only handle

	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o666) //nolint:gosec // see above
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)

	return errors.Join(copyErr, out.Close())
}

// streamData mirrors WIN32_FIND_STREAM_DATA.
type streamData struct {
	size int64
	name [windows.MAX_PATH + 36]uint16
}

// alternateStreams lists the named data streams of path as ":name"
// suffixes. Volumes without stream support have none.
func alternateStreams(path string) ([]string, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}

	var data streamData
	r, _, callErr := procFindFirstStream.Call(uintptr(unsafe.Pointer(name)), 0, uintptr(unsafe.Pointer(&data)), 0)
	find := windows.Handle(r)
	if find == windows.InvalidHandle {
		if errors.Is(callErr, windows.ERROR_HANDLE_EOF) ||
			errors.Is(callErr, windows.ERROR_INVALID_PARAMETER) ||
			errors.Is(callErr, windows.ERROR_NOT_SUPPORTED) ||
			errors.Is(callErr, windows.ERROR_INVALID_FUNCTION) {
			return nil, nil
		}

		return nil, callErr
	}
	defer windows.FindClose(find) //nolint:errcheck // search handle

	var streams []string
	for {
		// Names read ":stream:$DATA"; the unnamed content is "::$DATA".
		full := windows.UTF16ToString(data.name[:])
		if stream, ok := strings.CutSuffix(full, ":$DATA"); ok && stream != ":" {
			streams = append(streams, stream)
		}

		ok, _, nextErr := procFindNextStream.Call(uintptr(find), uintptr(unsafe.Pointer(&data)))
		if ok == 0 {
			if errors.Is(nextErr, windows.ERROR_HANDLE_EOF) {
				return streams, nil
			}

			return nil, nextErr
		}
	}
}

// supportsStreams reports whether the volume holding path can store
// alternate streams; FAT volumes cannot.
func supportsStreams(path string) bool {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return false
	}
	root := make([]uint16, windows.MAX_LONG_PATH)
	if err := windows.GetVolumePathName(name, &root[0], uint32(len(root))); err != nil { //nolint:gosec // constant size
		return false
	}
	var flags uint32
	if err := windows.GetVolumeInformation(&root[0], nil, 0, nil, nil, &flags, nil, 0); err != nil {
		return false
	}

	return flags&windows.FILE_NAMED_STREAMS != 0
}
