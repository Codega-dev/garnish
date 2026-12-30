package wikifake

import (
	"maps"
	"path"
	"slices"
	"strings"
)

func isGuide(p string) bool { return strings.HasSuffix(p, ".manifest") }

func guidesIn(branch map[string]string) []string {
	return slices.DeleteFunc(slices.Sorted(maps.Keys(branch)), func(p string) bool { return !isGuide(p) })
}

// placeGuides puts Guides among the files of every draft.
func (s *Server) placeGuides() {
	for _, branch := range s.Pages {
		for p, text := range s.Guides {
			if _, ok := branch[p]; !ok {
				branch[p] = text
			}
		}
	}
	s.Guides = nil
}

// guideLang is the language that the titles of guides are in.
func (s *Server) guideLang(req map[string]any) string {
	if want := str(req, "lang"); want != "" || len(s.Languages) == 0 {
		return want
	}
	return s.Languages[0]
}

// guideOwn is a guide's own page, or where it would be, and its title.
func (s *Server) guideOwn(branch map[string]string, file, lang string) (page, title string, exists bool) {
	name := strings.TrimSuffix(path.Base(file), ".manifest")
	page = path.Join(lang, name)
	if lang == "" {
		page = strings.TrimSuffix(file, ".manifest")
	}
	if own := s.fileAt(branch, page); own != "" {
		title, _ = front(branch[own])
		return own, title, true
	}
	return page + ".md", strings.ToUpper(name[:1]) + strings.ReplaceAll(name[1:], "-", " "), false
}

// guideRead follows the lines of a guide as wiki.guide does.
func (s *Server) guideRead(branch map[string]string, file, text, lang string) (lines, problems []map[string]any) {
	lines, problems = []map[string]any{}, []map[string]any{}
	section, own := false, false
	for i, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "//") {
			continue
		}
		if strings.HasPrefix(line, "#") {
			section, own = true, false
			continue
		}
		at, intro := strings.CutPrefix(line, "$")
		at = strings.TrimSpace(at)
		l := map[string]any{"line": i + 1, "path": at, "kind": "page", "intro": intro, "title": strings.TrimSuffix(path.Base(at), ".md")}
		problem := func(code, message string) {
			problems = append(problems, map[string]any{"line": i + 1, "code": "guide_" + code, "message": message})
		}
		if intro && !section {
			problem("intro_without_section", "There is no section above this line.")
		} else if intro && own {
			problem("second_intro", "The section has a page of its own already.")
		}
		own = own || intro
		if isGuide(at) {
			l["kind"] = "guide"
			if to := path.Join(path.Dir(file), at); branch[to] != "" {
				_, l["title"], _ = s.guideOwn(branch, to, lang)
				l["file"] = to
			}
		} else {
			codes := s.Languages
			if len(codes) == 0 {
				codes = []string{""}
			}
			missing := []string{}
			for _, code := range codes {
				if to := s.fileAt(branch, path.Join(code, strings.TrimSuffix(at, ".md"))); to == "" {
					missing = append(missing, code)
				} else if l["file"] == nil || code == lang {
					l["file"] = to
					l["title"], _ = front(branch[to])
				}
			}
			if l["file"] != nil && len(missing) > 0 {
				l["missing"] = missing
			}
		}
		if l["file"] == nil {
			problem("not_found", "There is no file "+at+".")
		}
		lines = append(lines, l)
	}
	return lines, problems
}

// guides is wiki.guides' answer.
func (s *Server) guides(branch map[string]string, req map[string]any) map[string]any {
	lang, rows, folder := s.guideLang(req), []map[string]any{}, ""
	for _, file := range guidesIn(branch) {
		page, title, exists := s.guideOwn(branch, file, lang)
		if !exists {
			page = ""
		}
		lines, problems := s.guideRead(branch, file, branch[file], lang)
		n := len(problems)
		for _, l := range lines {
			if l["missing"] != nil {
				n++
			}
		}
		rows = append(rows, map[string]any{"path": file, "title": title, "page": page, "problems": n})
		folder = path.Dir(file)
	}
	slices.SortStableFunc(rows, byTitle)
	return map[string]any{"folder": folder, "guides": rows}
}

// guide is wiki.guide's answer.
func (s *Server) guide(branch map[string]string, file, draft string, req map[string]any) any {
	lang := s.guideLang(req)
	out := map[string]any{"path": file}
	text, given := req["source"].(string)
	if !given {
		have, ok := branch[file]
		if !ok {
			return refusal{"NOT_FOUND", "wiki: no guide at " + file}
		}
		s.blobs[Version(have)] = have
		text, out["source"], out["version"], out["head"] = have, have, Version(have), "head-"+draft
	}
	out["page"], out["title"], out["page_exists"] = s.guideOwn(branch, file, lang)
	out["lines"], out["problems"] = s.guideRead(branch, file, text, lang)
	return out
}

func (s *Server) guideFindings(branch map[string]string, file string) []map[string]any {
	out := []map[string]any{}
	_, problems := s.guideRead(branch, file, branch[file], "")
	for _, p := range problems {
		out = append(out, map[string]any{"severity": "error", "message": p["message"], "code": p["code"], "line": p["line"],
			"anchor": map[string]any{"kind": "file"}, "fixes": nil, "new": true})
	}
	return out
}

// partial reports whether the page's settings let a print leave parts out.
func partial(src string) bool { return strings.Contains(src, "\npartial: true\n") }

// outline is wiki.pdf.outline's answer: the sections and pages of a guide, the pages of
// a folder, or the headings of a page. The links that exclude strands are those written
// from the root.
func (s *Server) outline(branch map[string]string, req map[string]any) any {
	if s.Outline != nil {
		return s.Outline
	}
	entries, title, allowed := []map[string]any{}, "", false
	add := func(level int, title, at string) {
		entries = append(entries, map[string]any{"level": level, "title": title, "path": at})
	}
	lang := s.guideLang(req)
	files := map[string]string{} // by path in the entries
	page := func(level int, file, at string) {
		t, _ := front(branch[file])
		add(level, t, at)
		files[at] = file
	}
	switch guide, folder := str(req, "guide"), str(req, "folder"); {
	case guide != "":
		own, t, exists := s.guideOwn(branch, guide, lang)
		title, allowed = t, partial(branch[own])
		if exists {
			page(1, own, strings.TrimPrefix(own, lang+"/"))
		}
		depth := 0
		for line := range strings.Lines(branch[guide]) {
			line = strings.TrimSpace(line)
			if name := strings.TrimLeft(line, "#"); name != line {
				depth = len(line) - len(name)
				name = strings.TrimSpace(name)
				add(depth, name, "#"+name)
			} else if at := strings.TrimSpace(strings.TrimPrefix(line, "$")); strings.HasSuffix(at, ".md") {
				if file := s.fileAt(branch, path.Join(lang, strings.TrimSuffix(at, ".md"))); file != "" {
					page(depth+1, file, at)
				}
			}
		}
	case folder != "":
		own := folderPage(branch, folder+"/")
		title, _ = front(branch[own])
		allowed = partial(branch[own])
		page(1, own, own)
		for _, p := range slices.Sorted(maps.Keys(branch)) {
			if path.Dir(p) == folder && p != own && !isGuide(p) {
				page(2, p, p)
			}
		}
	default:
		src := branch[str(req, "path")]
		title, _ = front(src)
		allowed = partial(src)
		for line := range strings.Lines(src) {
			if name := strings.TrimLeft(line, "#"); name != line {
				name = strings.TrimSpace(name)
				add(len(line)-len(strings.TrimLeft(line, "#")), name, "#"+slug(name))
			}
		}
	}
	stranded, out := []map[string]any{}, strs(req, "exclude")
	for _, e := range entries {
		from, _ := e["path"].(string)
		if files[from] == "" || slices.Contains(out, from) {
			continue
		}
		for _, l := range links(branch[files[from]]) {
			for _, gone := range out {
				if files[gone] != "" && s.target(branch, files[from], l.target) == files[gone] {
					t, _ := front(branch[files[gone]])
					stranded = append(stranded, map[string]any{"path": from, "title": e["title"], "text": l.text, "left_out": gone, "left_title": t})
				}
			}
		}
	}
	return map[string]any{"title": title, "partial_allowed": allowed, "entries": entries, "stranded": stranded}
}
