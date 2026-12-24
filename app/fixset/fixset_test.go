package fixset

import (
	"encoding/json"
	"testing"
)

func TestFix_RoundTripsJSON(t *testing.T) {
	in := Fix{
		BugID: "bug-1", Repo: "glimmer", Path: "display/alert.go",
		Component: "glimmer/display/alert", Rule: "r1",
		Summary: "one line", Patch: "diff", SHA: "abc123", Scene: "alert-open",
		Files: []File{{Path: "display/alert.go", BaseHash: "h", Content: "package display\n"}},
	}
	data, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	var out Fix
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	if out.BugID != in.BugID || out.SHA != in.SHA || out.Scene != in.Scene ||
		len(out.Files) != 1 || out.Files[0].Content != in.Files[0].Content {
		t.Fatalf("round trip lost fields: %+v", out)
	}
}
