package wikifake

import (
	"maps"
	"path"
	"slices"
	"strings"
)

// guideNodes are wiki.tree's nodes in a wiki with guide files, hidden pages included: the
// guides in the language lang, then the pages that none has. It reads sections, their own
// pages ("$") and pages; guides in guides, comments and weights are the plugin's alone.
func (s *Server) guideNodes(branch map[string]string, lang string) []map[string]any {
	rest, out := maps.Clone(branch), []map[string]any{}
	node := func(file, title string) map[string]any {
		n := map[string]any{"slug": "", "title": title}
		if src, ok := branch[file]; ok {
			n["slug"] = strings.TrimSuffix(file, ".md")
			n["title"], n["hidden"] = front(src)
			delete(rest, file)
		}
		return n
	}
	within := func(n map[string]any, page string) map[string]any {
		if n["slug"] != "" {
			n["page"] = page
		}
		n["collapsed"] = true
		return n
	}
	for _, file := range slices.Sorted(maps.Keys(s.Guides)) {
		name := strings.TrimSuffix(path.Base(file), ".manifest")
		own := s.fileAt(branch, path.Join(lang, name))
		guide := within(node(own, name), own)
		guide["guide"] = file
		in := []map[string]any{guide}
		add := func(n map[string]any) {
			parent := in[len(in)-1]
			kids, _ := parent["children"].([]map[string]any)
			parent["children"] = append(kids, n)
		}
		lines := strings.Split(s.Guides[file], "\n")
		for i, line := range lines {
			title := strings.TrimLeft(line, "#")
			if depth := len(line) - len(title); depth > 0 {
				own := ""
				if i+1 < len(lines) {
					if at, ok := strings.CutPrefix(lines[i+1], "$"); ok {
						own = s.fileAt(branch, path.Join(lang, strings.TrimSuffix(strings.TrimSpace(at), ".md")))
					}
				}
				in = in[:min(depth, len(in))]
				n := within(node(own, strings.TrimSpace(title)), own)
				add(n)
				in = append(in, n)
			} else if at, ok := strings.CutSuffix(line, ".md"); ok && line[0] != '$' {
				if page := s.fileAt(branch, path.Join(lang, at)); page != "" {
					add(node(page, ""))
				}
			}
		}
		if prune(guide) {
			out = append(out, guide)
		}
	}
	slices.SortStableFunc(out, byTitle)
	if left := s.folderNodes(rest, lang); len(left) > 0 {
		out = append(out, map[string]any{"slug": "", "title": "Not in a guide", "hidden": true, "collapsed": true, "unlisted": true, "children": left})
	}
	return out
}

// prune takes the sections without a page out of n, and reports whether n has one.
func prune(n map[string]any) bool {
	kids, _ := n["children"].([]map[string]any)
	kids = slices.DeleteFunc(kids, func(c map[string]any) bool { return !prune(c) })
	n["children"] = kids
	return n["slug"] != "" || len(kids) > 0
}
