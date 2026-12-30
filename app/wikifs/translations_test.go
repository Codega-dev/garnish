package wikifs

import (
	"maps"
	"reflect"
	"testing"
	"time"

	"example.com/garnish/internal/testwait"
)

// Paths are FS paths on this side and the plugin's own on the other.
func TestTranslations(t *testing.T) {
	f := newFake(t, nil)
	asked := map[string]map[string]any{}
	job := map[string]any{"id": "j1", "draft": "d1", "state": "running", "total": 2, "done": 1, "now": []string{"de/ropes.md"},
		"saved": []string{"de/tides.md"}, "failed": []any{map[string]any{"path": "de/deck.md", "message": "too long"}}}
	f.answer = func(op string, req map[string]any) (int, any, bool) {
		asked[op] = maps.Clone(req)
		switch op {
		case "translate", "translate.cancel":
			return 200, job, true
		case "translate.status":
			return 200, map[string]any{"jobs": []any{job}}, true
		}
		return 0, nil, false
	}
	w := New(f.url, "tok")
	wait := func(what string, start func(done func(error))) {
		t.Helper()
		in := false
		start(func(err error) {
			if in = true; err != nil {
				t.Errorf("%s: %v", what, err)
			}
		})
		testwait.UntilDo(t, 5*time.Second, what, w.Poll, func() bool { return in })
	}
	check := func(j TranslateJob) {
		t.Helper()
		if j.ID != "j1" || j.Over() || j.Now[0] != "/de/ropes.md" || j.Saved[0] != "/de/tides.md" || j.Failed[0] != (TranslateProblem{"/de/deck.md", "too long"}) {
			t.Errorf("job %+v", j)
		}
	}
	wait("translate", func(done func(error)) {
		w.Translate(TranslateRequest{Draft: "d1", Pages: []string{"/en/ropes.md"}, Folder: "/en/deck", Languages: []string{"de"}, Only: TranslationMissing},
			func(j TranslateJob, err error) { check(j); done(err) })
	})
	if req := asked["translate"]; req["folder"] != "en/deck" || !reflect.DeepEqual(req["pages"], []any{"en/ropes.md"}) || req["only"] != "missing" || !reflect.DeepEqual(req["languages"], []any{"de"}) {
		t.Errorf("asked %v", req)
	}
	wait("jobs", func(done func(error)) {
		w.TranslateJobs(func(list []TranslateJob, err error) { check(list[0]); done(err) })
	})
	wait("cancel", func(done func(error)) {
		w.CancelTranslate("j1", func(j TranslateJob, err error) { check(j); done(err) })
	})
}
