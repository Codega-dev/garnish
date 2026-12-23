package pages

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// TestProjectManifestEntryExists pins that the repository's own garnish.json
// names an entry page that exists on disk, so opening garnish as a project
// does not fall back to a deleted page.
func TestProjectManifestEntryExists(t *testing.T) {
	root := ".."
	raw, err := os.ReadFile(filepath.Join(root, projectMarkerName))
	if err != nil {
		t.Fatalf("read %s: %v", projectMarkerName, err)
	}
	var marker projectMarker
	if err := json.Unmarshal(raw, &marker); err != nil {
		t.Fatalf("parse %s: %v", projectMarkerName, err)
	}
	if marker.Entry == "" {
		t.Fatalf("%s has no entry", projectMarkerName)
	}
	path := filepath.Join(root, filepath.FromSlash(marker.Entry))
	if st, err := os.Stat(path); err != nil || st.IsDir() {
		t.Fatalf("%s entry %q does not name a file: %v", projectMarkerName, marker.Entry, err)
	}
}
