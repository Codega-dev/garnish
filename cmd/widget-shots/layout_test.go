//go:build shots

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// renderOne with layoutOut set writes one rectangle per id-carrying widget.
func TestRenderOneWritesLayoutPerID(t *testing.T) {
	theme.SetTheme(themes.Dark())
	dir := t.TempDir()
	lp := filepath.Join(dir, "l.json")
	s := shot{name: "probe", w: 300, h: 200, layoutOut: lp, make: func() core.Widget {
		c := inputs.NewContainer("probe-root")
		c.AddChild(inputs.NewLabel("probe-a", "A"))
		c.AddChild(inputs.NewLabel("probe-b", "B"))
		c.AddChild(inputs.NewLabel("", "no id"))
		return c
	}}
	if err := renderOne(dir, s); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "probe.png")); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(lp)
	if err != nil {
		t.Fatal(err)
	}
	var rects []layoutRect
	if err := json.Unmarshal(raw, &rects); err != nil {
		t.Fatal(err)
	}
	ids := []string{}
	for _, r := range rects {
		ids = append(ids, r.ID)
	}
	if len(ids) != 3 || ids[0] != "probe-root" || ids[1] != "probe-a" || ids[2] != "probe-b" {
		t.Fatalf("ids = %v", ids)
	}
	if rects[1].W <= 0 {
		t.Fatalf("empty rect %+v", rects[1])
	}
}
