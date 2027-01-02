package wikifs

import (
	"errors"
	"reflect"
	"testing"

	"github.com/ricochet2200/glimmer/files"
)

const book = "books/crew.manifest"

// sent is the last request of op.
func (f *fake) sent(t *testing.T, op string) map[string]any {
	t.Helper()
	q := f.requests(op)
	if len(q) == 0 {
		t.Fatalf("no %s was sent", op)
	}
	return q[len(q)-1]
}

// A guide file is read, saved, moved and deleted like a page, and stays a guide.
func TestGuideFilesAreFiles(t *testing.T) {
	f, w := open(t)
	f.set("d1", book, "a.md\n")
	f.answer = func(op string, req map[string]any) (int, any, bool) {
		if op != "guide" {
			return 0, nil, false
		}
		return 200, map[string]any{"path": book, "source": "a.md\n", "version": version("a.md\n"), "head": "h1"}, true
	}
	v := w.At("d1")
	var got string
	v.ReadFile("/"+book, "", func(data []byte, err error) {
		if got = string(data); err != nil {
			t.Error(err)
		}
	})
	pump(t, w, "the answer", func() bool { return got != "" })
	if q := f.sent(t, "guide"); got != "a.md\n" || q["path"] != book || q["draft"] != "d1" {
		t.Errorf("read %q by %v", got, q)
	}
	if res := batch(t, w, files.BatchOp{Kind: files.BatchWrite, Path: "/" + book, Data: []byte("b.md\n")}); res.Err != nil {
		t.Fatal(res.Err)
	}
	if f.branches["d1"][book] != "b.md\n" {
		t.Errorf("saved %q", f.branches["d1"][book])
	}
	for _, to := range []string{"/crew.md", "/crew"} {
		if res := batch(t, w, files.BatchOp{Kind: files.BatchRename, Path: "/" + book, NewPath: to}); !errors.Is(res.Err, ErrNotPage) {
			t.Errorf("a guide moved to %s: %v", to, res.Err)
		}
	}
	if res := batch(t, w, files.BatchOp{Kind: files.BatchWrite, Path: "/books/.manifest"}); !errors.Is(res.Err, ErrNotPage) {
		t.Errorf("a guide without a name: %v", res.Err)
	}
}

// Every path in the answers about guides is one of the FS, and nothing stays nothing.
func TestCheckingGuides(t *testing.T) {
	f, w := open(t)
	f.answer = func(op string, req map[string]any) (int, any, bool) {
		switch op {
		case "guides":
			return 200, map[string]any{"folder": "books", "guides": []any{
				map[string]any{"path": book, "title": "Crew", "page": "crew.md", "problems": 2}, map[string]any{"path": "books/x.manifest", "title": "X"}}}, true
		case "guide":
			return 200, map[string]any{"path": book, "title": "Crew", "page": "crew.md", "lines": []any{
				map[string]any{"line": 1, "path": "a.md", "kind": "page", "title": "A", "file": "a.md", "missing": []string{"de"}},
				map[string]any{"line": 2, "path": "gone.md", "kind": "page", "title": "gone"}},
				"problems": []any{map[string]any{"line": 2, "code": "guide_not_found", "message": "Gone."}}}, true
		}
		return 0, nil, false
	}
	v, done := w.At("d1"), 0
	v.Guides(func(folder string, list []GuideFile, err error) {
		done++
		want := []GuideFile{{"/" + book, "Crew", "/crew.md", 2}, {"/books/x.manifest", "X", "", 0}}
		if err != nil || folder != "/books" || !reflect.DeepEqual(list, want) {
			t.Errorf("%s %+v %v", folder, list, err)
		}
	})
	v.CheckGuide("/"+book, "a.md\ngone.md", func(c GuideCheck, err error) {
		done++
		if err != nil || c.Page != "/crew.md" || c.PageExists || c.Lines[0].File != "/a.md" || c.Lines[0].Missing[0] != "de" || c.Lines[1].File != "" || c.Problems[0].Line != 2 {
			t.Errorf("%+v %v", c, err)
		}
	})
	pump(t, w, "the answer", func() bool { return done == 2 })
	if q := f.sent(t, "guide"); q["source"] != "a.md\ngone.md" || q["path"] != book {
		t.Errorf("asked by %v", q)
	}
}

// Each kind of document is asked for by its own key, and what is left out goes along.
func TestPrintingInPart(t *testing.T) {
	f, w := open(t)
	f.answer = func(op string, req map[string]any) (int, any, bool) {
		if op != "pdf.outline" {
			return 0, nil, false
		}
		return 200, map[string]any{"title": "Crew", "partial_allowed": true, "entries": []any{map[string]any{"level": 1, "title": "A", "path": "a.md"}},
			"stranded": []any{map[string]any{"path": "a.md", "title": "A", "text": "b", "left_out": "b.md", "left_title": "B"}}}, true
	}
	for _, c := range []struct {
		d   Printed
		key string
		at  string
	}{
		{Printed{Path: "/guides/setup.md"}, "path", "guides/setup.md"}, {Printed{Folder: "/guides"}, "folder", "guides"}, {Printed{Guide: Guide{File: "/" + book}}, "guide", book},
	} {
		in := false
		w.At("d1").PrintOutline(c.d, []string{"b.md"}, func(o PrintOutline, err error) {
			in = true
			if err != nil || !o.Partial || o.Entries[0].Path != "a.md" || o.Stranded[0].LeftTitle != "B" {
				t.Errorf("%+v %v", o, err)
			}
		})
		pump(t, w, "the answer", func() bool { return in })
		q := f.sent(t, "pdf.outline")
		if n := map[string]any{"draft": "d1", c.key: c.at, "exclude": []any{"b.md"}}; !reflect.DeepEqual(q, n) {
			t.Errorf("%v, not %v", q, n)
		}
	}
}

// A publish that waits for change logs says of which guides; the second try says to skip
// them.
func TestPublishWithoutTheChangeLog(t *testing.T) {
	f, w := open(t)
	f.answer = func(op string, req map[string]any) (int, any, bool) {
		if op != "draft.publish" || req["skip_change_logs"] == true {
			return 200, map[string]any{"sha": "abc"}, op == "draft.publish"
		}
		return 200, map[string]any{"status": "change_log", "change_logs": []any{map[string]any{"guide": book, "title": "Crew", "page": "crew.md", "pages": []string{"a.md"}}}}, true
	}
	var got []PublishResult
	take := func(r PublishResult, err error) {
		if got = append(got, r); err != nil {
			t.Error(err)
		}
	}
	w.PublishDraft("d1", take)
	pump(t, w, "the answer", func() bool { return len(got) == 1 })
	w.PublishDraftWith("d1", PublishOptions{SkipChangeLogs: true}, take)
	pump(t, w, "the answer", func() bool { return len(got) == 2 })
	want := []OwedLog{{"/" + book, "Crew", "/crew.md", []string{"/a.md"}}}
	if got[0].Status != StatusChangeLog || !reflect.DeepEqual(got[0].ChangeLogs, want) || got[1].Status != StatusPublished {
		t.Errorf("%+v", got)
	}
}
