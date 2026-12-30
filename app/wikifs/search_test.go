package wikifs

import (
	"reflect"
	"testing"
)

// The paths of a search are the FS's on this side and the plugin's on the other.
func TestSearchPaths(t *testing.T) {
	f, w := open(t)
	f.with(func() {
		f.answer = func(op string, _ map[string]any) (int, any, bool) {
			page := map[string]any{"path": "guides/setup.md", "title": "Setup", "marks": [][2]int{{0, 3}}}
			switch op {
			case "search.answer":
				page["cited"] = true
				return 200, map[string]any{"confidence": "high", "text": "Yes.", "sources": []any{page}}, true
			}
			return 0, nil, false
		}
	})
	sc := SearchScope{Guides: []string{"/crew.manifest"}, Exclude: []string{"/about.md"}}
	done := 0
	w.SearchAnswer("set?", AnswerStyle{Split: true}, sc, func(got Answer, err error) {
		done++
		if err != nil || got.Confidence != ConfidenceHigh || !got.Sources[0].Cited || got.Sources[0].Path != "/guides/setup.md" {
			t.Errorf("answered %+v, %v", got, err)
		}
	})
	pump(t, w, "the answers", func() bool { return done == 1 })
	req := f.requests("search.answer")[0]
	if !reflect.DeepEqual(req["guides"], []any{"crew.manifest"}) || !reflect.DeepEqual(req["exclude"], []any{"about.md"}) {
		t.Errorf("asked %v", req)
	}
}
