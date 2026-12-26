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
	for _, c := range []string{p, path.Join(p, "_index"), path.Join(p, "index")} {
		if _, ok := branch[c+".md"]; ok {
			return c + ".md"
		}
		if _, ok := branch[c+"-"+ending+".md"]; ok && ending != "" {
			return c + "-" + ending + ".md"
		}
	}
	return ""
}
