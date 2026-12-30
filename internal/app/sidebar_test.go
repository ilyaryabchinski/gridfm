package app

import (
	"path/filepath"
	"testing"

	"gridfm/internal/ui"
)

func TestDisambiguateSameNames(t *testing.T) {
	t.Parallel()

	item := func(section, path string) ui.SidebarItem {
		path = filepath.FromSlash(path)

		return ui.SidebarItem{Label: filepath.Base(path), Path: path, Section: section}
	}
	items := []ui.SidebarItem{
		item("places", "/home/Downloads"),
		item("bookmarks", "/work/one/src"),
		item("bookmarks", "/work/unique"),
		item("recents", "/work/one/src"),
		item("recents", "/work/two/src"),
		item("recents", "/other/Downloads"),
	}
	disambiguate(items)

	want := []string{"Downloads", "one/src", "unique", "one/src", "two/src", "other/Downloads"}
	for i := range items {
		if items[i].Label != want[i] {
			t.Errorf("%s: label = %q, want %q", items[i].Path, items[i].Label, want[i])
		}
	}
}
