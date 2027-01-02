package wikifake

import (
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"
)

// job is one of wiki.translate's.
type job struct {
	row   map[string]any
	todo  []task
	saved []string
	bad   []any
}

type task struct{ source, file string }

// translations is wiki.translations' answer.
func (s *Server) translations(branch, from map[string]string, changed bool) map[string]any {
	langs, pages := []map[string]any{}, []any{}
	for _, code := range s.Languages {
		guide := code + "/glossary_" + code + ".md"
		_, has := branch[guide]
		langs = append(langs, map[string]any{"code": code, "name": names[code], "folder": code, "guidance": guide, "has_guidance": has,
			"pages": 0, "missing": 0, "stale": 0, "failed": 0})
	}
	for _, source := range slices.Sorted(maps.Keys(branch)) {
		if s.language(source) != s.Languages[0] || strings.Contains(source, "/glossary_") {
			continue
		}
		row, open := map[string]any{}, false
		for i, code := range s.Languages {
			langs[i]["pages"] = langs[i]["pages"].(int) + 1
			if i == 0 {
				continue
			}
			file := s.translationOf(branch, source, code)
			tr := map[string]any{"path": file, "state": "current"}
			if _, there := branch[file]; !there {
				tr["state"] = "missing"
			} else if slices.Contains(s.Older, file) {
				tr["state"] = "stale"
			}
			for _, j := range s.jobs {
				if why := s.Unlucky[file]; why != "" && tr["state"] != "current" && len(j.bad) > 0 {
					tr["state"], tr["error"] = "failed", why
				}
			}
			if state := tr["state"].(string); state != "current" {
				langs[i][state], open = langs[i][state].(int)+1, true
			}
			row[code] = tr
		}
		if !changed || open && branch[source] != from[source] {
			pages = append(pages, map[string]any{"path": source, "translations": row})
		}
	}
	return map[string]any{"languages": langs, "pages": pages, "extra": []any{}, "model": s.Model}
}

// translationOf is where the translation of source is or would go.
func (s *Server) translationOf(branch map[string]string, source, code string) string {
	at := strings.TrimSuffix(strings.TrimPrefix(source, s.Languages[0]+"/"), ".md")
	if file := s.fileAt(branch, path.Join(code, strings.TrimSuffix(at, "/_index"))); file != "" && at != "_index" {
		return file
	}
	return path.Join(code, at) + ".md"
}

func (s *Server) translating(op, draft string, branch map[string]string, req map[string]any, caller string) (any, func()) {
	if len(s.Languages) == 0 {
		return refusal{"UNSUPPORTED", "wiki: this wiki has one language"}, nil
	}
	changed, _ := req["changed"].(bool)
	switch op {
	case "translations":
		return s.translations(branch, s.Pages[""], changed), nil
	case "translation.confirm":
		s.Older = slices.DeleteFunc(s.Older, func(p string) bool { return slices.Contains(strs(req, "paths"), p) })
		return map[string]any{"confirmed": len(strs(req, "paths"))}, nil
	case "translation.guidance":
		draft, branch = s.own(draft)
		code := str(req, "lang")
		at := code + "/glossary_" + code + ".md"
		branch[at] = "---\ntitle: Guidance\nhidden: true\n---\n\nWrite it here.\n"
		return map[string]any{"draft": draft, "path": at, "created": true}, func() { s.announce(draft, at) }
	case "translate":
		var todo []task
		for _, row := range s.translations(branch, s.Pages[""], changed)["pages"].([]any) {
			row := row.(map[string]any)
			source := row["path"].(string)
			if pages, folder := strs(req, "pages"), str(req, "folder"); len(pages) > 0 && !slices.Contains(pages, source) || folder != "" && !strings.HasPrefix(source, folder+"/") {
				continue
			}
			for _, code := range s.Languages[1:] {
				tr := row["translations"].(map[string]any)[code].(map[string]any)
				if langs, only := strs(req, "languages"), str(req, "only"); len(langs) > 0 && !slices.Contains(langs, code) ||
					only == "stale" && tr["state"] == "current" || only == "missing" && tr["state"] != "missing" {
					continue
				}
				todo = append(todo, task{source, tr["path"].(string)})
			}
		}
		draft, _ = s.own(draft)
		s.next++
		j := &job{todo: todo, row: map[string]any{"id": "job" + strconv.Itoa(s.next), "draft": draft, "by": caller, "state": "running", "total": len(todo)}}
		s.jobs = append(s.jobs, j)
		return j.out(), func() { s.announce(draft) }
	case "translate.cancel":
		for _, j := range s.jobs {
			if j.row["id"] == req["job"] {
				j.row["state"], j.row["message"], j.todo = "cancelled", strconv.Itoa(len(j.saved))+" translated before it stopped", nil
				return j.out(), nil
			}
		}
	case "translate.status":
		rows := []any{}
		for _, j := range s.jobs {
			s.step(j)
			rows = append(rows, j.out())
		}
		return map[string]any{"jobs": rows}, nil
	}
	return refusal{"NOT_FOUND", "wiki: there is no such translation"}, nil
}

// own is the draft translations go to when none is named.
func (s *Server) own(draft string) (string, map[string]string) {
	if draft == "" {
		draft = "translations"
	}
	if s.Pages[draft] == nil {
		s.Pages[draft] = maps.Clone(s.Pages[""])
		s.Drafts[draft] = &Draft{Name: "Translations", Creator: "me@example.com"}
	}
	return draft, s.Pages[draft]
}

// step makes one translation of a job that runs.
func (s *Server) step(j *job) {
	if s.StuckJobs || j.row["state"] != "running" {
		return
	}
	if len(j.todo) > 0 {
		t := j.todo[0]
		j.todo = j.todo[1:]
		if why := s.Unlucky[t.file]; why != "" {
			j.bad = append(j.bad, map[string]any{"path": t.file, "message": why})
		} else {
			branch := s.Pages[j.row["draft"].(string)]
			branch[t.file] = strings.ReplaceAll(branch[t.source], "title: ", "title: Translated ")
			s.Older = slices.DeleteFunc(s.Older, func(p string) bool { return p == t.file })
			j.saved = append(j.saved, t.file)
		}
		return
	}
	j.row["state"], j.row["message"] = "done", strconv.Itoa(len(j.saved))+" pages translated"
	if len(j.bad) > 0 {
		j.row["message"] = j.row["message"].(string) + ", " + strconv.Itoa(len(j.bad)) + " failed"
	}
}

func (j *job) out() map[string]any {
	out := maps.Clone(j.row)
	out["saved"], out["failed"], out["done"] = j.saved, j.bad, len(j.saved)+len(j.bad)
	if len(j.todo) > 0 && out["state"] == "running" {
		out["now"] = []string{j.todo[0].file}
	}
	return out
}
