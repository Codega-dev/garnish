package wikifake

import (
	"maps"
	"slices"
	"strings"
)

// Search is the fake's search. Words and titles are looked for in the published pages, more
// simply than the plugin does: a part of a line, in any case.
type Search struct {
	// None answers as a plugin from before there was a search.
	None bool
	// Plain is a wiki without a search plugin: words and titles only.
	Plain bool
	// NoModel is one without a model to write answers.
	NoModel bool
	// Answers are the model's, by question: wiki.search.answer's answer. Any other
	// question has none.
	Answers map[string]map[string]any
	// Feedback are the rows people sent, with "by".
	Feedback []map[string]any
}

func (s *Server) search(op string, req map[string]any, caller string) any {
	op, is := strings.CutPrefix(op, "search.")
	if !is || s.Search.None {
		return nil
	}
	switch op {
	case "options":
		return map[string]any{"smart": !s.Search.Plain, "answers": !s.Search.Plain && !s.Search.NoModel,
			"default_style": "Answer in short sentences.", "rules": "Say only what the passages say.",
			"max_question_bytes": 4000, "max_style_bytes": 4000, "max_instructions_bytes": 2000}
	case "query":
		mode, query := str(req, "mode"), strings.ToLower(str(req, "query"))
		if mode == "smart" && s.Search.Plain {
			return refusal{"HANDLER_ERROR", "wiki: search by meaning is not configured"}
		}
		words := []string{strings.Trim(query, "*")}
		if mode == "smart" {
			words = strings.FieldsFunc(query, func(r rune) bool { return strings.ContainsRune(" ?.,", r) })
			words = slices.DeleteFunc(words, func(w string) bool { return len(w) < 4 })
		}
		hits := s.found(mode, words, req)
		return map[string]any{"hits": hits, "total": len(hits)}
	case "answer":
		if a := s.Search.Answers[str(req, "question")]; a != nil {
			return a
		}
		return map[string]any{"confidence": "none", "sources": s.found("smart", strings.Fields(strings.ToLower(str(req, "question"))), req)}
	case "feedback":
		row := maps.Clone(req)
		row["by"] = caller
		s.Search.Feedback = append(s.Search.Feedback, row)
		return map[string]any{"ok": true}
	}
	return nil
}

// found is the hits of a search: a page each, or by meaning a place each.
func (s *Server) found(mode string, words []string, req map[string]any) []map[string]any {
	hits := []map[string]any{}
	without, _ := req["exclude"].([]any)
	for _, p := range slices.Sorted(maps.Keys(s.Pages[""])) {
		if !strings.HasSuffix(p, ".md") || slices.Contains(without, any(p)) || !s.inScope(p, req) {
			continue
		}
		src := s.Pages[""][p]
		title, _ := front(src)
		page := func(sections ...map[string]any) map[string]any {
			return map[string]any{"path": p, "slug": strings.TrimSuffix(p, ".md"), "title": title, "sections": sections}
		}
		inTitle := marks(title, words)
		if mode == "title" {
			if inTitle != nil || strings.Contains(p, words[0]) {
				h := page()
				h["marks"] = inTitle
				hits = append(hits, h)
			}
			continue
		}
		var sections []map[string]any
		heading, last := "", "-"
		_, body, _ := strings.Cut(strings.TrimPrefix(src, "---\n"), "\n---\n")
		for line := range strings.Lines(body) {
			line = strings.TrimSpace(line)
			if text, is := strings.CutPrefix(line, "#"); is {
				heading = strings.TrimSpace(strings.TrimLeft(text, "#"))
				continue
			}
			if at := marks(line, words); at != nil && heading != last {
				last = heading
				sections = append(sections, map[string]any{"title": heading, "anchor": strings.ReplaceAll(strings.ToLower(heading), " ", "-"), "excerpt": line, "marks": at})
			}
		}
		switch {
		case mode == "smart":
			for _, sec := range sections {
				hits = append(hits, page(sec))
			}
		case sections != nil || inTitle != nil:
			h := page(sections...)
			h["marks"] = inTitle
			hits = append(hits, h)
		}
	}
	return hits
}

// inScope goes by the guide files' lines alone.
func (s *Server) inScope(p string, req map[string]any) bool {
	guides, _ := req["guides"].([]any)
	unlisted, _ := req["unlisted"].(bool)
	if len(guides) == 0 && !unlisted {
		return true
	}
	listed := false
	for file, text := range s.Pages[""] {
		if !isGuide(file) {
			continue
		}
		if has := strings.Contains(text, p); has {
			listed = true
			if slices.Contains(guides, any(file)) {
				return true
			}
		}
	}
	return unlisted && !listed
}

func marks(text string, words []string) [][2]int {
	var out [][2]int
	low := strings.ToLower(text)
	for i := 0; i < len(low); {
		n := 0
		for _, w := range words {
			if len(w) > 2 && strings.HasPrefix(low[i:], w) {
				n = max(n, len(w))
			}
		}
		if n > 0 {
			out = append(out, [2]int{i, i + n})
		}
		i += max(1, n)
	}
	return out
}
