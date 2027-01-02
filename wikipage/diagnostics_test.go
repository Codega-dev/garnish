package wikipage

import (
	"testing"

	"example.com/garnish/app/wikifs"
)

// The editor marks these at the word as they are typed. From the server as well,
// each would be in the list twice.
func TestHostDiagnostics_LeavesOutWhatTheEditorFinds(t *testing.T) {
	got := hostDiagnostics([]wikifs.Finding{
		{Code: "hidden_html", Severity: "warning", Message: "a tag"},
		{Code: "unknown_icon", Severity: "error", Message: "an icon", Anchor: wikifs.Anchor{Kind: "image", Target: "icon:x"}},
		{Code: "stray_backslash", Severity: "warning", Message: "a backslash"},
	})
	if len(got) != 1 || got[0].Message != "an icon" || got[0].Anchor.Target != "icon:x" {
		t.Errorf("the editor gets %+v, want the icon only", got)
	}
}
