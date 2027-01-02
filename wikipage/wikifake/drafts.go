package wikifake

import (
	"cmp"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/ricochet2200/glimmer/editors"
)

// details adds to a draft's row what only wiki.draft.details answers.
func (s *Server) details(row map[string]any, draft string) {
	was, now := s.Pages[""], s.Pages[draft]
	changes, diagnostics := []map[string]any{}, []map[string]any{}
	all := maps.Clone(was)
	maps.Copy(all, now)
	for _, p := range slices.Sorted(maps.Keys(all)) {
		old, had := was[p]
		src, has := now[p]
		c := map[string]any{"path": p, "status": "M", "version": "", "old_version": ""}
		if had {
			c["old_version"] = Version(old)
		}
		if has {
			c["version"] = Version(src)
		}
		switch {
		case had && has && old == src:
			continue
		case !had:
			c["status"] = "A"
		case !has:
			c["status"] = "D"
		}
		changes = append(changes, c)
		if has && strings.HasSuffix(p, ".md") {
			if found := s.findings(now, p); len(found) > 0 {
				diagnostics = append(diagnostics, map[string]any{"path": p, "findings": found})
			}
		}
	}
	pages := []map[string]any{}
	for _, p := range slices.Sorted(maps.Keys(s.Reviews[draft])) {
		var r editors.Review
		_ = json.Unmarshal([]byte(s.Reviews[draft][p]), &r) // written here
		open := 0
		for _, t := range r.Comments {
			if t.Open {
				open++
			}
		}
		if open+len(r.Suggestions) > 0 {
			pages = append(pages, map[string]any{"path": p, "comments_open": open, "suggestions": len(r.Suggestions)})
		}
	}
	thread := s.Drafts[draft].Thread
	if thread == nil {
		thread = []map[string]any{}
	}
	row["comments"], row["changes"], row["review_pages"], row["diagnostics"] = thread, changes, pages, diagnostics
}

// called is the name of the account with an address, else the address.
func (s *Server) called(email string) string {
	for _, p := range s.People {
		if email != "" && p["email"] == email {
			return cmp.Or(p["name"], email)
		}
	}
	return email
}

// draftCall answers what changes a draft's own details, and wiki.people.
func (s *Server) draftCall(op, draft string, req map[string]any, caller string) (any, func()) {
	if op == "people" {
		q, out := strings.ToLower(str(req, "query")), []map[string]string{}
		for _, p := range s.People {
			if strings.Contains(strings.ToLower(p["name"]+"\n"+p["email"]), q) {
				out = append(out, p)
			}
		}
		return map[string]any{"people": out}, nil
	}
	d := s.Drafts[draft]
	switch op {
	case "draft.rename":
		name := strings.TrimSpace(str(req, "name"))
		for id, other := range s.Drafts {
			if id != draft && strings.EqualFold(other.Name, name) {
				return refusal{"HANDLER_ERROR", "wiki: another draft is called " + name}, nil
			}
		}
		d.Name = name
	case "draft.assign":
		d.Assignee = str(req, "assignee")
	case "draft.comments":
		thread := d.Thread
		if thread == nil {
			thread = []map[string]any{}
		}
		return map[string]any{"comments": thread}, nil
	case "draft.comment":
		s.Now++
		d.Thread = append(d.Thread, map[string]any{"at": time.Unix(s.Now, 0).UTC().Format(time.RFC3339),
			"author": caller, "author_name": cmp.Or(s.Names[caller], caller), "text": str(req, "comment")})
	}
	return map[string]any{"ok": true, "name": d.Name}, func() { s.announce(draft) }
}
