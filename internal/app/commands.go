package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"gridfm/internal/browser"
	"gridfm/internal/open"
	"gridfm/internal/places"
	"gridfm/internal/preview"
	"gridfm/internal/watcher"

	tea "github.com/charmbracelet/bubbletea"
)

// loadDirectoryCmd reads a directory off the update loop and delivers the
// typed result, tagged with the request ID that produced it.
func loadDirectoryCmd(requestID uint64, path string) tea.Cmd {
	return func() tea.Msg {
		entries, err := browser.ReadDir(path)

		return DirectoryLoadedMsg{RequestID: requestID, Path: path, Entries: entries, Err: err}
	}
}

// openEntryCmd resolves an entry explicitly opened by the user. Symlinks
// are followed only here, per the filesystem rules: directories load, and
// file targets come back as a typed resolution for the file opener.
func openEntryCmd(requestID uint64, path string) tea.Cmd {
	return func() tea.Msg {
		info, err := os.Stat(path)
		if err != nil {
			return DirectoryLoadedMsg{
				RequestID: requestID,
				Path:      path,
				Err:       fmt.Errorf("stat %q: %w", path, err),
			}
		}
		if !info.IsDir() || runtime.GOOS == "darwin" && strings.EqualFold(filepath.Ext(path), ".app") {
			return EntryResolvedMsg{Path: path, RequestID: requestID}
		}

		entries, err := browser.ReadDir(path)

		return DirectoryLoadedMsg{RequestID: requestID, Path: path, Entries: entries, Err: err}
	}
}

// desktopOpenCmd runs the platform opener off the update loop, so failures
// surface as a typed message instead of vanishing. The open ID tags the
// completion for stale-result rejection.
func desktopOpenCmd(openID uint64, path string) tea.Cmd {
	return func() tea.Msg {
		return OpenFinishedMsg{Path: path, RequestID: openID, Err: open.Desktop(context.Background(), path)}
	}
}

// loadPlacesCmd discovers sidebar places. It reads the user's home area,
// standard folder names, mounted volumes, and the persisted bookmark and
// recent libraries.
func loadPlacesCmd() tea.Cmd {
	return func() tea.Msg {
		return PlacesLoadedMsg{
			Places:    places.List(),
			Bookmarks: places.LoadBookmarks(),
			Mounts:    places.Mounts(),
			Recents:   places.LoadRecents(),
			Home:      places.Home(),
		}
	}
}

// saveLibraryCmd persists one library file off the update loop and reports
// the outcome, since a lost bookmark write should not vanish silently.
func saveLibraryCmd(name string, paths []string) tea.Cmd {
	return func() tea.Msg {
		var err error
		switch name {
		case places.BookmarksName:
			err = places.SaveBookmarks(paths)
		case places.RecentsName:
			err = places.SaveRecents(paths)
		default:
			err = fmt.Errorf("unknown library %q", name)
		}

		return LibrarySavedMsg{Name: name, Err: err}
	}
}

// inspectCmd collects one entry's inspector metadata off the update loop.
// The request ID tags the result for stale rejection.
func inspectCmd(requestID uint64, path string) tea.Cmd {
	return func() tea.Msg {
		info, err := preview.Inspect(path)

		return InspectorLoadedMsg{RequestID: requestID, Path: path, Info: info, Err: err}
	}
}

// watchDirCmd points the watcher at a directory off the update loop.
func watchDirCmd(w *watcher.Watcher, path string) tea.Cmd {
	if w == nil {
		return nil
	}

	return func() tea.Msg {
		err := w.Watch(path)

		return WatchReadyMsg{Path: path, Err: err}
	}
}

// listenWatch subscribes to the watcher's event stream. Update re-arms it
// after every event so exactly one listener blocks at a time.
func listenWatch(w *watcher.Watcher) tea.Cmd {
	if w == nil {
		return nil
	}

	return func() tea.Msg {
		ev, ok := <-w.Events()
		if !ok {
			return nil
		}

		return DirChangedMsg{Path: ev.Path, Err: ev.Err}
	}
}
