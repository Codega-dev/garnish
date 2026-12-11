//go:build shots

package main

import (
	"time"

	"github.com/ricochet2200/glimmer/files"
)

// demoFileEntries is the deterministic in-memory tree the file-dialog shot
// renders. It replaces the demo seeding the deleted pages.FileDialog
// wrapper owned, so shots stay stable with no filesystem. Places, Filters,
// and Title stay authored on the dialog; only an empty InitialDir defaults
// to /demo here.
func demoFileEntries() []files.FileEntry {
	morning := time.Date(2026, time.March, 4, 9, 30, 0, 0, time.UTC)
	afternoon := time.Date(2026, time.March, 4, 15, 4, 0, 0, time.UTC)
	return []files.FileEntry{
		{Path: "/demo/cmd", Name: "cmd", IsDir: true, Modified: morning},
		{Path: "/demo/pages", Name: "pages", IsDir: true, Modified: morning},
		{Path: "/demo/widgets", Name: "widgets", IsDir: true, Modified: morning},
		{Path: "/demo/designer.glimmer.go", Name: "designer.glimmer.go", Size: 9012, Modified: afternoon},
		{Path: "/demo/go.mod", Name: "go.mod", Size: 1234, Modified: afternoon},
		{Path: "/demo/README.md", Name: "README.md", Size: 5678, Modified: afternoon},
	}
}

// newDemoFileDialog builds an OpenFileDialog seeded for the file-dialog shot:
// a fixed in-memory ReadDir rooted at /demo, with Title, Places and Filters
// authored on the dialog before Populate so the DesignMode preview renders
// the sidebar and the filter dropdown, and the fsnotify watcher released.
func newDemoFileDialog() *files.OpenFileDialog {
	d := files.NewOpenFileDialog("file-dialog")
	d.Title = "Open file"
	d.Places = []files.Place{
		{Label: "Home", Path: "/demo"},
		{Label: "Projects", Path: "/demo/cmd"},
		{Label: "Widgets", Path: "/demo/widgets"},
	}
	d.Filters = []files.FileFilter{
		{Label: "Go files", Patterns: []string{"*.go"}},
		{Label: "All files", Patterns: []string{"*"}},
	}
	d.ReadDir = func(string) ([]files.FileEntry, error) { return demoFileEntries(), nil }
	if d.InitialDir == "" {
		d.InitialDir = "/demo"
	}
	d.Navigate(d.InitialDir)
	d.Populate()
	d.Close()
	return d
}
