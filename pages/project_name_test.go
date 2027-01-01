package pages

import (
	"os"
	"path/filepath"
	"testing"
)

// TestFilesTreeShowsTheProjectsName: in the browser a project's folder is a
// generated id, and the Files tree once showed it. The top folder carries the
// garnish.json name, for the launch project and for any other, and the
// folder's name only when the project has none.
func TestFilesTreeShowsTheProjectsName(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "51b8d104d9de")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	labels := func() []string {
		return []string{projectExplorerRoots(dir, dir, nil)[0].Label, projectExplorerRoots(dir, "", nil)[0].Label}
	}
	for _, got := range labels() {
		if got != "51b8d104d9de" {
			t.Errorf("label with no garnish.json = %q, want the folder's name", got)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, projectMarkerName), []byte(`{"version":1,"name":"garnish"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, got := range labels() {
		if got != "garnish" {
			t.Errorf("label = %q, want the project's name", got)
		}
	}
}
