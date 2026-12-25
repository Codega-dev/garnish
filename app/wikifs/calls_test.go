package wikifs

import (
	"errors"
	"io/fs"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/files"
)

// moves are the moved_from of a save's files, by path.
func moves(req map[string]any) map[string]string {
	out := map[string]string{}
	list, _ := req["files"].([]any)
	for _, f := range list {
		m := f.(map[string]any)
		if from := str(m, "moved_from"); from != "" {
			out[str(m, "path")] = from
		}
	}
	return out
}

// A moved page says where it was, so its comments follow; the plugin takes only
// a page the same save deletes.
func TestAMoveSaysWhereThePageWas(t *testing.T) {
	f, w := open(t)
	if err := rename(t, w, "/guides", "/help"); err != nil {
		t.Fatal(err)
	}
	got := moves(f.requests("save_many")[0])
	if len(got) != 3 || got["help/setup.md"] != "guides/setup.md" || got["help/_index.md"] != "guides/_index.md" {
		t.Errorf("moved_from = %v", got)
	}
	// Moved twice, then written, in one batch: still the page it was at first.
	res := batch(t, w,
		files.BatchOp{Kind: files.BatchRename, Path: "/a.md", NewPath: "/b.md"},
		files.BatchOp{Kind: files.BatchRename, Path: "/b.md", NewPath: "/c.md"},
		files.BatchOp{Kind: files.BatchWrite, Path: "/c.md", Data: []byte(doc("C", "c"))},
		files.BatchOp{Kind: files.BatchWrite, Path: "/new.md", Data: []byte(doc("New", "n"))})
	if res.Err != nil {
		t.Fatal(res.Err)
	}
	if got := moves(f.requests("save_many")[1]); len(got) != 1 || got["c.md"] != "a.md" {
		t.Errorf("moved_from = %v, want c.md from a.md", got)
	}
}

func TestASignedPageDoesNotMove(t *testing.T) {
	f, w := open(t)
	f.set("d1", "a.md", "---\ntitle: A\nsigned:\n  - email: x@h\n---\nbody")
	if err := rename(t, w, "/a.md", "/b.md"); !errors.Is(err, ErrSigned) {
		t.Errorf("err = %v, want ErrSigned", err)
	}
	if len(f.requests("save_many")) != 0 {
		t.Error("something was sent")
	}
	// The word elsewhere is no signature.
	f.set("d1", "a.md", "---\ntitle: A\n---\nsigned: yes")
	if err := rename(t, w, "/a.md", "/b.md"); err != nil {
		t.Error(err)
	}
}

// Peeking does not move the base of the next write; adopting does, unless
// something newer is known.
func TestPeekAndAdopt(t *testing.T) {
	f, w := open(t)
	v := w.At("d1")
	readFile(t, w, "/a.md", "d1")
	old, _ := v.BaseVersion("/a.md")
	f.set("d1", "a.md", doc("Alpha", "theirs"))
	var adopt func()
	peek := func() {
		adopt = nil
		v.PeekFile("/a.md", func(b []byte, take func(), err error) {
			if err != nil || !strings.Contains(string(b), "theirs") {
				t.Errorf("peek = %q, %v", b, err)
			}
			adopt = take
		})
		pump(t, w, "peek", func() bool { return adopt != nil })
	}
	peek()
	if now, _ := v.BaseVersion("/a.md"); now != old {
		t.Fatal("a peek moved the base")
	}
	if err := errOf(t, w, func(done func(error)) { v.WriteFile("/a.md", []byte(doc("Alpha", "mine")), done) }); !errors.Is(err, ErrStale) {
		t.Fatalf("write on the old base: %v", err)
	}
	adopt()
	if now, _ := v.BaseVersion("/a.md"); now != version(doc("Alpha", "theirs")) {
		t.Error("adopt did not move the base")
	}
	peek()
	if err := errOf(t, w, func(done func(error)) { v.WriteFile("/a.md", []byte(doc("Alpha", "mine")), done) }); err != nil {
		t.Fatal(err)
	}
	adopt()
	if now, _ := v.BaseVersion("/a.md"); now != version(doc("Alpha", "mine")) {
		t.Error("an old peek replaced a newer write")
	}
	v.Forget("/a.md")
	if _, ok := v.BaseVersion("/a.md"); ok {
		t.Error("Forget kept the base")
	}
}

func TestPublishAnswers(t *testing.T) {
	f, w := open(t)
	var body any
	status := 200
	f.with(func() {
		f.answer = func(op string, _ map[string]any) (int, any, bool) { return status, body, op == "draft.publish" }
	})
	publish := func() (PublishResult, error) {
		var r result[PublishResult]
		w.PublishDraft("d1", r.set)
		return r.wait(t, w)
	}
	body = map[string]any{"ok": true} // a plugin before statuses
	if r, err := publish(); err != nil || r.Status != StatusPublished {
		t.Errorf("old plugin: %+v %v", r, err)
	}
	body = map[string]any{"status": "unresolved", "message": "m", "suggestions": []any{
		map[string]any{"path": "a.md", "count": 2}, map[string]any{"path": "guides/setup.md", "unreadable": true}}}
	r, err := publish()
	if err != nil || r.Status != StatusUnresolved || !slices.Equal(r.Suggestions, []SuggestionsOn{{Path: "/a.md", Count: 2}, {Path: "/guides/setup.md", Unreadable: true}}) {
		t.Errorf("unresolved: %+v %v", r, err)
	}
	status, body = http.StatusBadGateway, map[string]string{"code": "NOT_ALLOWED", "message": "no"}
	if _, err := publish(); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("refused: %v", err)
	}
	status = http.StatusServiceUnavailable
	if _, err := publish(); !errors.Is(err, ErrNotServed) {
		t.Errorf("no handler: %v", err)
	}
	if req := f.requests("draft.publish")[0]; req["statuses"] != true || req["draft"] != "d1" {
		t.Errorf("request = %v", req)
	}
}

// The proof goes in a header of the one call, and a switch of server answers
// the calls that were out.
func TestSignAndServerSwitch(t *testing.T) {
	f, w := open(t)
	var headers []string
	f.with(func() {
		f.header = func(op string, h http.Header) { headers = append(headers, op+"="+h.Get(SigningHeader)) }
		f.answer = func(op string, _ map[string]any) (int, any, bool) {
			return 200, map[string]any{"status": "signed", "pages": []any{}}, op == "sign"
		}
	})
	var r result[SignResult]
	w.Sign("d1", "QA", []SignaturePage{{Path: "/a.md", Fingerprint: "v1:x"}}, "proof-1", r.set)
	if got, err := r.wait(t, w); err != nil || got.Status != "signed" {
		t.Fatalf("%+v %v", got, err)
	}
	var a result[Access]
	reached, release := f.gate(t, "access", nil)
	w.Access(a.set)
	<-reached
	w.SetServer(f.url, f.token)
	release()
	if _, err := a.wait(t, w); !errors.Is(err, ErrServerSwitched) {
		t.Errorf("err = %v", err)
	}
	if !slices.Equal(headers, []string{"sign=proof-1", "access="}) {
		t.Errorf("headers = %q", headers)
	}
	body := f.requests("sign")[0]
	if strings.Contains(strings.Join(slices.Sorted(keysOf(body)), ","), "proof") {
		t.Errorf("the proof is in the body: %v", body)
	}
}

func keysOf(m map[string]any) func(func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}
