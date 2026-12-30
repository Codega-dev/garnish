package wikifake

import "strings"

// A deck of slides is a page in a .ss file, and its slug is its whole path.

func isDeck(p string) bool { return strings.HasSuffix(p, ".ss") }

// slugOf is the slug of the page at p, and fileOf the page's path again.
func slugOf(p string) string { return strings.TrimSuffix(p, ".md") }

func fileOf(slug string) string {
	if isDeck(slug) {
		return slug
	}
	return slug + ".md"
}

// notADeck is what wiki.validate finds of a deck without settings at its start.
func notADeck(src string) []map[string]any {
	if strings.HasPrefix(src, "---\n") {
		return nil
	}
	return []map[string]any{{"severity": "error", "message": "A deck starts with its settings between two lines of ---.", "code": "not_a_deck",
		"line": 1, "column": 1, "anchor": map[string]any{"kind": "file"}, "fixes": nil, "new": true}}
}
