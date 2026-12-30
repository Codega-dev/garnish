package wikifs

import "testing"

func TestTheURLOfADeck(t *testing.T) {
	pages := []Page{
		{Path: "/_index.md", Slug: "_index"},
		{Path: "/talks/_index.ss", Slug: "talks/_index.ss"},
		{Path: "/talks/tour.ss", Slug: "talks/tour.ss"},
		{Path: "/talks/quay.ss", Slug: "talks/quay.ss"},
		{Path: "/talks/quay.md", Slug: "talks/quay"},
		{Path: "/talks/buoy.ss", Slug: "talks/buoy.ss"},
		{Path: "/talks/buoy/_index.md", Slug: "talks/buoy/_index"},
	}
	for p, want := range map[string]string{
		"/talks/tour.ss":   "/talks/tour/",
		"/talks/_index.ss": "/talks/",
		"/talks/quay.ss":   "/talks/quay.ss", // the page has /talks/quay/
		"/talks/buoy.ss":   "/talks/buoy.ss", // and a folder /talks/buoy/
		"/talks/new.ss":    "/talks/new/",    // about to come
	} {
		if got := deckURL(p, pages); got != want {
			t.Errorf("deckURL(%q) = %q, want %q", p, got, want)
		}
	}
	if got := deckURL("/talks/tour.ss", nil); got != "/talks/tour.ss" {
		t.Errorf("without the list: %q", got)
	}
	for href, want := range map[string]string{
		"/talks/tour": "/talks/tour.ss", "/talks/tour/": "/talks/tour.ss", "/talks/tour.ss#slide-2": "/talks/tour.ss",
		"/talks/": "/talks/_index.ss", "/talks/quay/": "/talks/quay.md", "/talks/quay.ss": "/talks/quay.ss",
		"/talks/buoy/": "/talks/buoy/_index.md", "/talks/buoy.ss": "/talks/buoy.ss",
	} {
		if pg, _ := PageForHref(href, pages); pg.Path != want {
			t.Errorf("PageForHref(%q) = %q, want %q", href, pg.Path, want)
		}
	}
	if Slug("/talks/tour.ss") != "talks/tour.ss" || SlugPath("talks/tour.ss") != "/talks/tour.ss" || SlugPath("talks/tour") != "/talks/tour.md" {
		t.Error("the slug of a deck is its path")
	}
	if !IsFolderPage("/talks/_index.ss") || IsFolderPage("/talks/tour.ss") {
		t.Error("folder pages")
	}
}

// A deck that is renamed keeps being one, and is sent as it is.
func TestADeckMoves(t *testing.T) {
	f, w := open(t)
	deck := "---\ntitle: Tour\n---\n\n---\ntitle: One\n---\n\n# One\n"
	f.set("d1", "talks/tour.ss", deck)
	if err := rename(t, w, "/talks/tour.ss", "/talks/harbour.ss"); err != nil {
		t.Fatal(err)
	}
	req := f.requests("save_many")[0]
	if got := moves(req); got["talks/harbour.ss"] != "talks/tour.ss" {
		t.Errorf("moved_from = %v", got)
	}
	for _, m := range req["files"].([]any) {
		if m := m.(map[string]any); str(m, "path") == "talks/harbour.ss" && str(m, "source") != deck {
			t.Errorf("sent %q", str(m, "source"))
		}
	}
}
