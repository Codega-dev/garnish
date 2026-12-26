package wikipage

import (
	"testing"

	"github.com/ricochet2200/glimmer/inputs"
)

func TestDraftBarNoticeRows(t *testing.T) {
	r := open(t, setup{})
	var opened []string
	mk := func(labels ...string) *notice {
		n := &notice{severity: inputs.NoticeWarning, text: "notice"}
		for _, l := range labels {
			l := l
			n.rows = append(n.rows, noticeRow{text: l, open: func() { opened = append(opened, l) }})
		}
		return n
	}
	show := func(n *notice) {
		r.p.general = n // sync re-shows the bar's notice on every frame, so keep it
		r.p.sync()
		r.frame()
	}

	show(mk("first", "second", "third"))
	if got, want := r.rows("wiki-notice-list"), []string{"first", "second", "third"}; len(got) != len(want) {
		t.Fatalf("rows = %q, want %q", got, want)
	} else {
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("rows = %q, want %q", got, want)
			}
		}
	}
	if !r.widget("wiki-notice-list").Base().IsVisible() {
		t.Fatal("list hidden with three rows")
	}

	r.row(r.widget("wiki-notice-list").(*inputs.Tree), "second")
	if len(opened) != 1 || opened[0] != "second" {
		t.Fatalf("opened = %v, want only second", opened)
	}

	show(mk("only"))
	if got := r.rows("wiki-notice-list"); len(got) != 1 || got[0] != "only" {
		t.Fatalf("rows = %q, want [only]", got)
	}
	if !r.widget("wiki-notice-list").Base().IsVisible() {
		t.Fatal("list hidden with one row")
	}

	show(mk())
	if got := r.rows("wiki-notice-list"); len(got) != 0 {
		t.Fatalf("rows = %q, want none", got)
	}
	if r.widget("wiki-notice-list").Base().IsVisible() {
		t.Fatal("list visible with no rows")
	}
}
