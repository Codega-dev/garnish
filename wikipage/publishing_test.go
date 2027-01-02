package wikipage

import (
	"maps"
	"net/http"
	"strings"
	"testing"
	"time"

	"example.com/garnish/app/servedpage"
	"example.com/garnish/wikipage/wikifake"
)

func (r *rig) last(op string) map[string]any {
	r.Helper()
	list := r.srv.Requests(op)
	if len(list) == 0 {
		r.Fatalf("no %s was sent", op)
	}
	return list[len(list)-1].Body
}

func anyList(v ...map[string]any) []any {
	out := make([]any, len(v))
	for i := range v {
		out[i] = v[i]
	}
	return out
}

// sends publishes a draft as the plugin's page about it does once it is open: at once, or
// with what is chosen there.
func (r *rig) sends(ref string, chosen ...servedpage.Args) {
	r.Helper()
	r.until("the page about it", r.servedOpen)
	a := servedpage.Args{"draft": ref, "head": "h"}
	for _, more := range chosen {
		maps.Copy(a, more)
	}
	r.does("send", a)
}

// A minor correction keeps the signatures there are, and owes no change log entry.
func TestPublishChoices(t *testing.T) {
	r := open(t, setup{srv: func(s *wikifake.Server) {
		s.Answer = func(op string, _ map[string]any) (int, any, bool) {
			return http.StatusOK, map[string]any{"status": "moved"}, op == "draft.publish"
		}
	}})
	r.draft("d1")
	for _, c := range []struct {
		chosen servedpage.Args
		want   map[string]any
	}{
		{servedpage.Args{"minor": true}, map[string]any{"minor_correction": true, "skip_change_logs": true}},
		{servedpage.Args{"unlogged": true}, map[string]any{"skip_change_logs": true}},
		{nil, nil},
	} {
		r.press("wiki-publish")
		r.sends("d1", c.chosen)
		r.until("the refusal", func() bool { return strings.Contains(r.notice(), "somebody saved") })
		req := r.last("draft.publish")
		for _, k := range []string{"minor_correction", "skip_change_logs"} {
			if req[k] != c.want[k] {
				t.Errorf("%v: %s = %v, want %v", c.chosen, k, req[k], c.want[k])
			}
		}
		r.action("Close")
	}
}

// The bar says when a draft is to be published, that it was not, and why not at once.
func TestSchedule(t *testing.T) {
	r := open(t, setup{})
	r.draft("d1")
	at := time.Now().Add(48 * time.Hour).UTC().Truncate(time.Minute)
	r.press("wiki-publish")
	r.sends("d1", servedpage.Args{"later": true, "at": at.Format(time.RFC3339)})
	r.until("the bar to say when", func() bool { return strings.Contains(r.text("wiki-status"), "To be published "+inZone(at)) })
	if got := r.last("draft.schedule"); got["publish_at"] != at.Format(time.RFC3339) || got["head"] != "h" {
		t.Errorf("sent %v", got)
	}
	if r.p.ref != "d1" || len(r.srv.Requests("draft.publish")) != 0 {
		t.Error("the draft was published at once")
	}
	r.menu("Cancel the schedule")
	r.until("no schedule", func() bool { return !strings.Contains(r.text("wiki-status"), "To be published") })

	r.srv.With(func() {
		r.srv.Drafts["d1"].Schedule = map[string]any{"publish_at": "2026-12-20T09:30:00Z", "by_name": "Ada", "state": "failed", "error": "1 page is not signed"}
	})
	r.p.loadDrafts()
	r.until("the failure", func() bool { return strings.Contains(r.text("wiki-status"), "Not published at 2026-12-20 09:30") })
	r.menu("Cancel the schedule")
	r.until("it to be cleared", func() bool { return !strings.Contains(r.text("wiki-status"), "Not published") })
}
