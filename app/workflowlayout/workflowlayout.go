// Package workflowlayout persists the Workflow page's spatial layout: where the
// user dragged each page card, the viewport (pan/zoom), and whether the
// connection arrows are shown. It is the file-format owner — glimmer's Graph
// exposes the position/viewport primitives but deliberately holds no
// persistence format (see the no-leaky-abstractions rule).
//
// The layout is app-global, not per-project: the Workflow map's nodes are
// garnish's own pages, keyed by page name. It persists as one small JSON file
// under the user's config dir, mirroring app/appsettings.
//
// **invariant:** Load never fails — a missing, unreadable, or partial file
// yields a zero-value Layout with a non-nil Nodes map, so callers can index it
// without a nil check.
package workflowlayout

import (
	"encoding/json"
	"os"
	"path/filepath"

	"example.com/garnish/app/userconfig"
)

// Pt is a world-space point (graph coordinates, independent of pan/zoom).
type Pt struct {
	X int `json:"x"`
	Y int `json:"y"`
}

// Layout is the persisted Workflow canvas state.
//
// ShowConnections is a pointer so a never-written file (nil) can default to
// "shown" while still letting the user persist an explicit "hidden".
type Layout struct {
	Nodes           map[string]Pt `json:"nodes"`                     // page name -> world pos
	ShowConnections *bool         `json:"showConnections,omitempty"` // nil => default (shown)
	Pan             Pt            `json:"pan"`
	Zoom            float64       `json:"zoom"`
}

// ConnectionsShown reports the effective arrow-visibility, treating an
// unwritten flag as shown.
func (l Layout) ConnectionsShown() bool {
	return l.ShowConnections == nil || *l.ShowConnections
}

// Load reads the layout file, returning a usable zero-value Layout (empty
// Nodes map) for a missing or corrupt file.
func Load() Layout {
	l := Layout{Nodes: map[string]Pt{}}
	data, err := os.ReadFile(Path())
	if err != nil {
		return l
	}
	var stored Layout
	if err := json.Unmarshal(data, &stored); err != nil {
		return l
	}
	if stored.Nodes == nil {
		stored.Nodes = map[string]Pt{}
	}
	return stored
}

// Save writes l to the layout file, creating the parent directory.
func Save(l Layout) error {
	data, err := json.MarshalIndent(l, "", "  ")
	if err != nil {
		return err
	}
	p := Path()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return os.WriteFile(p, data, 0o644)
}

// Path is the layout file location:
// <user-config-dir>/garnish/workflow-layout.json. A platform with no
// resolvable config dir falls back to the working dir. Under `go test` it is a
// temp file unless the test redirected the config dir (see userconfig.Path).
func Path() string {
	return userconfig.Path("workflow-layout.json", "garnish-workflow-layout.json")
}
