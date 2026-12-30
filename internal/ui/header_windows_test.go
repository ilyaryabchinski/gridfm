package ui

import (
	"slices"
	"testing"
)

func TestCrumbSegmentsWindows(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		path string
		want []string
	}{
		{`C:\`, []string{"C:"}},
		{`D:\work\repo`, []string{"D:", "work", "repo"}},
		{`C:\Users\me\code`, []string{"~", "code"}},
		{`C:\Users\me`, []string{"~"}},
		{`C:\Users\melissa`, []string{"C:", "Users", "melissa"}},
		{`\\server\share\docs`, []string{`\\server\share`, "docs"}},
	} {
		if got := crumbSegments(tt.path, `C:\Users\me`); !slices.Equal(got, tt.want) {
			t.Errorf("crumbSegments(%q) = %q, want %q", tt.path, got, tt.want)
		}
	}
}
