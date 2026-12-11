package widgets

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/files"
)

// TestCanvas_AcceptsFileDrops guards the explorer-drag contract: the canvas
// accepts both palette widget specs and file-explorer file payloads, so a
// .glimmer.go file can be dragged from the explorer to instantiate it.
func TestCanvas_AcceptsFileDrops(t *testing.T) {
	c := newTestCanvas(t)
	got := c.AcceptedTypes()
	want := map[string]bool{PaletteMime: false, FileDropMime: false}
	for _, typ := range got {
		if _, ok := want[typ]; ok {
			want[typ] = true
		}
	}
	for typ, seen := range want {
		if !seen {
			t.Errorf("AcceptedTypes = %v, want it to contain %q", got, typ)
		}
	}
	if FileDropMime != "application/x-glimmer-files" {
		t.Errorf("FileDropMime = %q, want the explorer's payload type", FileDropMime)
	}
}

// TestCanvas_ResolveFileDropType locks the file → widget-type mapping: a
// single .glimmer.go file whose receiver type the registry knows resolves;
// directories, non-glimmer files, multi-selects, and unknown types reject.
func TestCanvas_ResolveFileDropType(t *testing.T) {
	c := newTestCanvas(t)
	file := func(path string, isDir bool) []files.FileEntry {
		return []files.FileEntry{{Path: path, Name: path, IsDir: isDir}}
	}
	cases := []struct {
		name    string
		payload any
		want    string
		ok      bool
	}{
		{"palette string still resolves", "Button", "Button", true},
		{"palette unknown rejects", "DoesNotExistXyz", "", false},
		{"glimmer file resolves via receiver name", file("widgets/label.glimmer.go", false), "Label", true},
		{"directory rejects", file("widgets", true), "", false},
		{"non-glimmer rejects", file("widgets/notes.go", false), "", false},
		{"multi-select rejects", []files.FileEntry{{Path: "widgets/a.glimmer.go"}, {Path: "widgets/b.glimmer.go"}}, "", false},
		{"unknown receiver rejects", file("widgets/does_not_exist_xyz.glimmer.go", false), "", false},
		{"bare extension rejects", file(".glimmer.go", false), "", false},
	}
	for _, tc := range cases {
		got, ok := c.resolveDropType(tc.payload)
		if ok != tc.ok || got != tc.want {
			t.Errorf("%s: resolveDropType = (%q, %v), want (%q, %v)", tc.name, got, ok, tc.want, tc.ok)
		}
	}
}

// TestCanvas_FileDropInstantiates is the regression for the Custom-section
// removal: dragging widgets/label.glimmer.go from the explorer drops a Label
// on the canvas, and dragover previews it instead of refusing the payload.
func TestCanvas_FileDropInstantiates(t *testing.T) {
	c := newTestCanvas(t)
	payload := []files.FileEntry{{Path: "widgets/label.glimmer.go", Name: "label.glimmer.go"}}
	over := &core.DragEvent{PayloadType: FileDropMime, Payload: payload}
	c.OnDragEnter(over)
	c.OnDragOver(over)
	if !over.Accept {
		t.Fatal("OnDragOver refused the .glimmer.go file payload")
	}
	if c.dropType != "Label" {
		t.Fatalf("dropType = %q, want %q", c.dropType, "Label")
	}
	if !c.OnDrop(&core.DropEvent{PayloadType: FileDropMime, Payload: payload}) {
		t.Fatal("OnDrop refused the .glimmer.go file payload")
	}
	found := false
	for _, n := range c.doc.Root.Children {
		if n.Type == "Label" {
			found = true
		}
	}
	if !found {
		t.Errorf("doc children = %+v, want a Label from the file drop", c.doc.Root.Children)
	}

	bad := &core.DragEvent{PayloadType: FileDropMime, Payload: []files.FileEntry{{Path: "notes.txt", Name: "notes.txt"}}}
	c.OnDragOver(bad)
	if bad.Accept {
		t.Error("OnDragOver accepted a non-glimmer file")
	}
	if c.OnDrop(&core.DropEvent{PayloadType: FileDropMime, Payload: []files.FileEntry{{Path: "notes.txt"}}}) {
		t.Error("OnDrop accepted a non-glimmer file")
	}
}
