package gowrite

import (
	"go/format"
	"testing"
)

func TestKeepRegenStatements_TicketsShape(t *testing.T) {
	old := `package p

func (page *P) bindData() {
	// T ← DS
	// Union scope — keep it on regen.
	s := u()
	page.s = s
	// fixed read — keep it on regen.
	bnd := bind(a)
	t := h()
	// shared — keep it on regen.
	page.t = t
	x.Do(bnd)
}
`
	regenerated := `package p

func (page *P) bindData() {
	// T ← DS
	s := u()
	bnd := bind(b)
	t := h()
	x.Do(bnd)
}
`
	want := `package p

func (page *P) bindData() {
	// T ← DS
	// Union scope — keep it on regen.
	s := u()
	page.s = s
	bnd := bind(b)
	t := h()
	// shared — keep it on regen.
	page.t = t
	x.Do(bnd)
}
`
	got, err := keepRegenStatements("tickets.glimmer.go", []byte(old), []byte(regenerated))
	if err != nil {
		t.Fatalf("keepRegenStatements: %v", err)
	}
	gotFmt, err := format.Source(got)
	if err != nil {
		t.Fatalf("format.Source(got): %v\n%s", err, got)
	}
	wantFmt, err := format.Source([]byte(want))
	if err != nil {
		t.Fatalf("format.Source(want): %v", err)
	}
	if string(gotFmt) != string(wantFmt) {
		t.Errorf("keepRegenStatements output (formatted):\n%s\nwant:\n%s", gotFmt, wantFmt)
	}
}

func TestKeepRegenStatements_NoMarkerIsIdentity(t *testing.T) {
	old := `package p

func (page *P) bindData() {
	s := u()
	page.s = s
}
`
	regenerated := `package p

func (page *P) bindData() {
	s := u()
	bnd := bind(b)
}
`
	got, err := keepRegenStatements("x.glimmer.go", []byte(old), []byte(regenerated))
	if err != nil {
		t.Fatalf("keepRegenStatements: %v", err)
	}
	if string(got) != regenerated {
		t.Errorf("got %q, want byte-equal regenerated %q", got, regenerated)
	}
}

func TestKeepRegenStatements_NoBindData(t *testing.T) {
	old := `package p

func (page *P) Build() {
	x := 1
}
`
	regenerated := `package p

func (page *P) bindData() {
	s := u()
}
`
	got, err := keepRegenStatements("x.glimmer.go", []byte(old), []byte(regenerated))
	if err != nil {
		t.Fatalf("keepRegenStatements: %v", err)
	}
	if string(got) != regenerated {
		t.Errorf("got %q, want byte-equal regenerated %q", got, regenerated)
	}
}
