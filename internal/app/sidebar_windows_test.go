package app

import (
	"testing"

	"gridfm/internal/ui"
)

func TestDisambiguateByDrive(t *testing.T) {
	t.Parallel()

	items := []ui.SidebarItem{
		{Label: "data", Path: `D:\data`, Section: "bookmarks"},
		{Label: "data", Path: `C:\Users\me\data`, Section: "recents"},
	}
	disambiguate(items)
	if items[0].Label != "D: data" || items[1].Label != "C: data" {
		t.Errorf("labels = %q, %q", items[0].Label, items[1].Label)
	}
}
