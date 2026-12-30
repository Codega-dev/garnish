package wikifs

import (
	"errors"
	"io/fs"
	"testing"
	"time"

	"example.com/garnish/internal/testwait"
)

// A link is asked about once until its pages change, by everybody who follows it.
func TestResolveLinkAsksOncePerVersion(t *testing.T) {
	f := newFake(t, map[string]string{"de/tides.md": "---\ntitle: Gezeiten\n---\n"})
	asked, down := 0, false
	f.answer = func(op string, req map[string]any) (int, any, bool) {
		if op != "page" || req["link"] == nil {
			return 0, nil, false
		}
		asked++
		switch {
		case down:
			return 502, map[string]string{"message": "busy"}, true
		case req["link"] == "/tides/" && req["from"] == "de/harbour.md":
			return 200, map[string]any{"path": "de/tides.md"}, true
		}
		return 502, map[string]string{"code": "NOT_FOUND", "message": "wiki: no page"}, true
	}
	w := New(f.url, "tok")
	ask := func(href string, times int) (page string, err error) {
		t.Helper()
		left := times
		for range times {
			w.ResolveLink("", "/de/harbour.md", href, func(p string, e error) { page, err, left = p, e, left-1 })
		}
		testwait.UntilDo(t, 5*time.Second, "the answer", w.Poll, func() bool { return left == 0 })
		return page, err
	}
	if _, known := w.LinkTarget("", "/de/harbour.md", "/tides/"); known {
		t.Error("known before it was asked")
	}
	if got, err := ask("/tides/#high", 3); got != "/de/tides.md" || err != nil {
		t.Errorf("answered %q, %v", got, err)
	}
	if got, known := w.LinkTarget("", "/de/harbour.md", "/tides/?x=1"); got != "/de/tides.md" || !known {
		t.Errorf("remembered %q, %v", got, known)
	}
	if _, err := ask("/tides/", 1); err != nil || asked != 1 {
		t.Errorf("err %v after %d questions, want one", err, asked)
	}
	for range 2 {
		if _, err := ask("/gone/", 1); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("a dead link answered %v", err)
		}
	}
	if got, known := w.LinkTarget("", "/de/harbour.md", "/gone/"); got != "" || !known || asked != 2 {
		t.Errorf("a dead link is remembered as %q, %v after %d questions", got, known, asked)
	}
	// Other pages, and an answer that is none, are asked again.
	w.ServerChanged(Change{})
	if _, known := w.LinkTarget("", "/de/harbour.md", "/gone/"); known {
		t.Error("known after the pages changed")
	}
	down = true
	if _, err := ask("/tides/", 1); err == nil || errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a failure answered %v", err)
	}
	down = false
	if got, err := ask("/tides/", 1); got != "/de/tides.md" || err != nil || asked != 4 {
		t.Errorf("after a failure: %q, %v, %d questions", got, err, asked)
	}
}

// A redirect out of the pages at hand is an answer of its own: no page, and not missing.
func TestResolveLinkMoved(t *testing.T) {
	f := newFake(t, map[string]string{"a.md": "x"})
	f.answer = func(op string, req map[string]any) (int, any, bool) {
		if op != "page" || req["link"] == nil {
			return 0, nil, false
		}
		return 200, map[string]any{"moved": "#/runbooks/night"}, true
	}
	w := New(f.url, "tok")
	for range 2 { // asked, and remembered
		var err error
		answered := false
		w.ResolveLink("", "/a.md", "/old/night", func(_ string, e error) { err, answered = e, true })
		testwait.UntilDo(t, 5*time.Second, "the answer", w.Poll, func() bool { return answered })
		var moved *ElsewhereError
		if !errors.As(err, &moved) || moved.Address != "#/runbooks/night" {
			t.Errorf("answered %v", err)
		}
	}
	if page, known := w.LinkTarget("", "/a.md", "/old/night"); page != "" || known {
		t.Errorf("the link's page is %q, known %v", page, known)
	}
}
