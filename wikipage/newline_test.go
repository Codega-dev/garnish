package wikipage

import (
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/garnish/app/collab"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/files"
)

// stored is a page of draft d1 as the wiki holds it.
func (r *rig) stored(page string) string {
	r.Helper()
	src, ok := r.srv.Page("d1", page)
	if !ok {
		r.Fatalf("no page %q", page)
	}
	return src
}

// A save changes the words that were edited, and not how the page ends.
func TestASaveKeepsTheEndOfThePage(t *testing.T) {
	pages := site()
	pages["bare.md"] = strings.TrimSuffix(doc("Bare", "Who we are."), "\n")
	r := open(t, setup{pages: pages})
	r.draft("d1")
	for i, page := range []string{"about.md", "bare.md"} {
		was := r.stored(page)
		r.page("/" + page)
		r.p.SaveAll()
		r.p.docs.Reload("/" + page)
		r.quiet(50 * time.Millisecond)
		if n := len(r.srv.Requests("save_many")); n != i {
			t.Fatalf("%s: %d saves, one of an unchanged page", page, n)
		}
		ed := r.ed()
		ed.DeleteRange(over(t, ed, "Who"))
		ed.InsertText(editors.FirstPosition(ed.Doc), "What")
		r.p.SaveAll()
		r.until("the save", func() bool { return !r.p.HasUnsavedChanges() })
		if got, want := r.stored(page), strings.Replace(was, "Who", "What", 1); got != want {
			t.Errorf("%s: saved %q, want %q", page, got, want)
		}
	}
}

func TestANewWikiPageEndsInOneNewline(t *testing.T) {
	r := open(t, setup{})
	r.draft("d1")
	r.p.openNew("/", "Fresh", false)
	r.p.createPage()
	r.showing("/fresh.md")
	r.typeText("First words.")
	r.p.SaveAll()
	r.until("the save", func() bool { return !r.p.HasUnsavedChanges() })
	if got := r.stored("fresh.md"); got != doc("Fresh", "First words.") {
		t.Errorf("saved %q", got)
	}
}

// Somebody else's save that says what this tab says is taken as saved, and one
// that only ends in another way is no news.
func TestTheSameTextFromElsewhereIsNoNews(t *testing.T) {
	r := open(t, setup{})
	r.draft("d1")
	r.page("/about.md")
	r.until("the events", func() bool { return r.p.live.was })
	was := r.ed().Doc
	r.typeText("Now: ")
	r.srv.Put("d1", "about.md", doc("About us", "Now: Who we are."))
	r.until("the save to be noticed", func() bool { return !r.p.HasUnsavedChanges() })
	r.srv.Put("d1", "about.md", strings.TrimSuffix(doc("About us", "Now: Who we are."), "\n"))
	base := func() string { v, _ := r.p.view.BaseVersion("/about.md"); return v }
	before := base()
	r.until("the other end to be noticed", func() bool { return base() != before })
	if r.ed().Doc != was || r.p.HasUnsavedChanges() || r.notice() != "" {
		t.Errorf("read again %v, unsaved %v, notice %q", r.ed().Doc != was, r.p.HasUnsavedChanges(), r.notice())
	}
	r.typeText("And ")
	r.p.SaveAll()
	r.until("the save", func() bool { return !r.p.HasUnsavedChanges() })
	if got := r.stored("about.md"); !strings.HasSuffix(got, "And Now: Who we are.") {
		t.Errorf("saved %q", got)
	}
}

// A merge takes the other side's text and the end of its file.
func TestAMergeKeepsTheEndOfThePage(t *testing.T) {
	for _, end := range []string{"\n", ""} {
		r := open(t, setup{srv: quiet})
		r.draft("d1")
		r.page("/guides/setup.md")
		r.typeText("Mine: ")
		theirs := strings.TrimSuffix(doc("Setup guide", "Do this first.\n\n## Next steps\n\nTheirs. Read [about us](/about/)."), "\n") + end
		r.srv.Put("d1", "guides/setup.md", theirs)
		r.p.SaveAll()
		r.until("the notice", func() bool { return r.notice() != "" })
		r.action("Merge their changes")
		r.until("the merge", func() bool { return r.notice() == "" })
		r.p.SaveAll()
		r.until("the save", func() bool { return !r.p.HasUnsavedChanges() })
		if got, want := r.stored("guides/setup.md"), strings.Replace(theirs, "Do this", "Mine: Do this", 1); got != want {
			t.Errorf("saved %q, want %q", got, want)
		}
	}
}

// A move changes the links in other pages, and not how those pages end.
func TestAMoveKeepsTheEndOfOtherPages(t *testing.T) {
	r := open(t, setup{})
	r.draft("d1")
	r.page("/_index.md")
	was := r.stored("_index.md")
	r.p.moveEntries([]files.FileEntry{entry("/guides/setup.md", "Setup guide", false)}, "/")
	r.until("the question", func() bool { return r.isOpen("wiki-ask-dialog") })
	r.press("wiki-ask-ok")
	r.until("the move", func() bool { _, ok := r.srv.Page("d1", "setup.md"); return ok })
	if got, want := r.stored("_index.md"), strings.Replace(was, "/guides/setup/", "/setup/", 1); got != want {
		t.Errorf("saved %q, want %q", got, want)
	}
	r.until("the open page to follow", func() bool { return strings.Contains(r.ed().Source(), "(/setup/)") })
	if r.p.HasUnsavedChanges() {
		t.Error("the page reads as unsaved")
	}
}

// Two people in one draft: one saves, and the other has nothing unsaved, hears
// nothing and does not send the page again.
func TestCoEditorsAgreeOnTheEndOfThePage(t *testing.T) {
	relay := memRelay{mu: &sync.Mutex{}, subs: map[string][]func(collab.Event){}, who: "u1"}
	r := open(t, setup{bind: func(b *Binding) { b.Relay = relay }})
	other := relay
	other.who = "u2"
	ben := join(r, "u2", "Ben", other)
	r.on(ben, "/about.md")
	theirs := edOf(ben.p)
	r.both(ben, "both to be there", func() bool {
		return r.p.docs.CoEditors("/about.md") == 1 && ben.p.docs.CoEditors("/about.md") == 1
	})
	was := theirs.Doc
	r.typeText("One. ")
	r.both(ben, "the text to travel", func() bool { return strings.Contains(theirs.Source(), "One. Who we are.") })
	r.p.SaveAll()
	r.both(ben, "the save on both sides", func() bool { return !r.p.HasUnsavedChanges() && !ben.p.HasUnsavedChanges() })
	r.quietBoth(ben, recheck+500*time.Millisecond)
	if ben.p.HasUnsavedChanges() || ben.p.notice() != nil || theirs.Doc != was {
		t.Errorf("unsaved %v, notice %+v, read again %v", ben.p.HasUnsavedChanges(), ben.p.notice(), theirs.Doc != was)
	}
	ben.p.SaveAll()
	r.quietBoth(ben, 100*time.Millisecond)
	if n := len(r.srv.Requests("save_many")); n != 1 {
		t.Errorf("%d saves, want 1", n)
	}
	if got := r.stored("about.md"); got != doc("About us", "One. Who we are.") {
		t.Errorf("saved %q", got)
	}
}
