package wikifake

import (
	"path"
	"slices"
	"strings"
)

// language is the language folder file is in, "" for none.
func (s *Server) language(file string) string {
	if first, _, ok := strings.Cut(file, "/"); ok && slices.Contains(s.Languages, first) {
		return first
	}
	return ""
}

// target is the page a link written in the page at from leads to, "" when there is
// none. A link that starts with "/" is looked for in the page's own language, then as
// it is written, then in the default language, and a file in a language folder may
// end in its language: the plugin's rule (its docs, "Languages").
func (s *Server) target(branch map[string]string, from, href string) string {
	href, _, _ = strings.Cut(href, "#")
	if href == "" {
		return from
	}
	at := strings.Trim(strings.TrimSuffix(href, ".md"), "/")
	places := []string{path.Join(path.Dir(from), at)}
	if strings.HasPrefix(href, "/") {
		places = nil
		if code := s.language(from); code != "" {
			places = append(places, path.Join(code, at))
		}
		places = append(places, at)
		if len(s.Languages) > 0 {
			places = append(places, path.Join(s.Languages[0], at))
		}
	}
	for _, p := range places {
		if file := s.fileAt(branch, p); file != "" {
			return file
		}
	}
	return ""
}

// fileAt is the page a link's place p stands for.
func (s *Server) fileAt(branch map[string]string, p string) string {
	ending := s.language(p + "/")
	if _, ok := branch[p]; ok && isData(p) && !s.NoData {
		return p
	}
	for _, c := range []string{p, path.Join(p, "_index"), path.Join(p, "index")} {
		if _, ok := branch[c+".md"]; ok {
			return c + ".md"
		}
		if _, ok := branch[c+"-"+ending+".md"]; ok && ending != "" {
			return c + "-" + ending + ".md"
		}
	}
	for _, c := range []string{p, p + ".ss", path.Join(p, "_index.ss")} {
		if _, ok := branch[c]; ok && isDeck(c) {
			return c
		}
	}
	return ""
}

// names are the languages' names, in themselves.
var names = map[string]string{"en": "English", "de": "Deutsch", "fr": "Français"}

// tree is wiki.tree's answer: the menu of the language wanted, or every folder.
func (s *Server) tree(branch map[string]string, want string, files bool) map[string]any {
	out := map[string]any{"nodes": nodes(branch, "")}
	root := func(dirs ...string) {
		for _, dir := range dirs {
			if page := folderPage(branch, dir); page != "" {
				title, hidden := front(branch[page])
				out["root"] = map[string]any{"slug": slugOf(page), "title": title, "hidden": hidden, "page": page}
				return
			}
		}
	}
	if len(s.Languages) == 0 {
		root("")
		if len(guidesIn(branch)) > 0 && !files {
			out["nodes"] = s.guideNodes(branch, "")
		}
		return out
	}
	lang := s.Languages[0]
	for _, w := range strings.Split(want, ",") {
		if slices.Contains(s.Languages, w) {
			lang = w
			break
		}
	}
	langs := []any{}
	for _, code := range s.Languages {
		langs = append(langs, map[string]any{"code": code, "name": names[code], "folder": code})
	}
	out["lang"], out["languages"] = lang, langs
	if files {
		root("")
		return out
	}
	out["nodes"] = s.folderNodes(branch, lang)
	if len(guidesIn(branch)) > 0 {
		out["nodes"] = s.guideNodes(branch, lang)
	}
	root(lang+"/", s.Languages[0]+"/", "")
	return out
}

// folderNodes are the pages of a language, and those outside every language, in their
// folders.
func (s *Server) folderNodes(branch map[string]string, lang string) []map[string]any {
	if lang == "" {
		return nodes(branch, "")
	}
	rest := []map[string]any{}
	for _, n := range nodes(branch, "") {
		if f, _ := n["folder"].(string); !slices.Contains(s.Languages, f) {
			rest = append(rest, n)
		}
	}
	list := append(nodes(branch, lang+"/"), rest...)
	slices.SortFunc(list, byTitle)
	return list
}

// languages is wiki.languages' answer for the page at p.
func (s *Server) languages(branch map[string]string, p string) map[string]any {
	lang, list := s.language(p), []any{}
	if lang != "" {
		at := strings.TrimSuffix(strings.TrimSuffix(strings.TrimPrefix(p, lang+"/"), ".md"), "-"+lang)
		at = strings.TrimSuffix(strings.TrimSuffix("/"+at, "/_index"), "/index")
		for _, code := range s.Languages {
			if file := s.fileAt(branch, path.Join(code, at)); file != "" {
				list = append(list, map[string]any{"code": code, "path": file, "older": code != s.Languages[0] && slices.Contains(s.Older, file)})
			}
		}
	}
	return map[string]any{"path": p, "lang": lang, "languages": list}
}
