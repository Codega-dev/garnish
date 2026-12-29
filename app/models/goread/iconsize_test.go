package goread

import (
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models/gowrite"
)

// TestExpressionIconSizeIsKept: a theme-derived icon size is not an int the
// inspector can hold, so it is carried as written rather than dropped.
func TestExpressionIconSizeIsKept(t *testing.T) {
	const src = `package main

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

func (rt *Rt) Build() {
	open := inputs.NewButton("open", "")
	open.SetIconSize(theme.Active().Tokens.Space(theme.IconUnitMd))
	rt.AddChild(open)
}
`
	reg := catalog.New()
	doc, drops, err := ParseSourceWithDrops("rt.glimmer.go", []byte(src), reg)
	if err != nil {
		t.Fatalf("ParseSourceWithDrops: %v", err)
	}
	if len(drops) != 0 {
		t.Fatalf("drops = %+v, want none", drops)
	}
	out, err := gowrite.EmitFile(reg, doc, "main", "Rt")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	const want = "open.SetIconSize(theme.Active().Tokens.Space(theme.IconUnitMd))"
	if !strings.Contains(string(out), want) {
		t.Errorf("re-emitted file lost %q:\n%s", want, out)
	}
}
