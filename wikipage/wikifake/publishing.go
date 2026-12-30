package wikifake

import (
	"maps"
)

// publishing answers the handlers around publishing a draft. It merges nothing: a
// sync takes the published pages the draft has not changed since the fake began, and
// a test that needs a clash answers it with Server.Answer.
func (s *Server) publishing(op, draft string, req map[string]any) (any, func()) {
	d := s.Drafts[draft]
	if d == nil {
		return refusal{"", "wiki: unknown draft " + draft}, nil
	}
	news := func() { s.announce(draft) }
	switch op {
	case "publish_check":
		list, comments, _ := s.pending(draft)
		out := map[string]any{"draft": draft, "head": "h", "trunk": "t", "behind": false, "new_errors": []any{}, "suggestions": list,
			"comments_open": comments, "unsigned": []any{}, "minor_correction": map[string]any{"possible": false}, "stale_translations": []any{}, "can_schedule": true}
		if d.Schedule != nil {
			out["schedule"] = d.Schedule
		}
		if len(s.ChangeLogs) > 0 {
			out["change_logs"] = s.ChangeLogs
		}
		maps.Copy(out, s.Check)
		return out, nil
	case "schedule":
		d.Schedule = map[string]any{"publish_at": req["publish_at"], "by": "me@example.com", "by_name": "Ada", "state": "waiting"}
		return map[string]any{"status": "scheduled", "draft": draft, "head": "h", "schedule": d.Schedule}, news
	case "unschedule":
		was := d.Schedule != nil
		d.Schedule = nil
		return map[string]any{"ok": true, "cancelled": was}, news
	case "sync":
		return map[string]any{"status": "up_to_date", "draft": draft, "head": "h"}, nil
	}
	for _, p := range strs(req, "paths") { // revert
		if src, was := s.Pages[""][p]; was {
			s.Pages[draft][p] = src
		} else {
			delete(s.Pages[draft], p)
		}
	}
	return map[string]any{"status": "reverted", "draft": draft, "head": "h2"}, news
}
