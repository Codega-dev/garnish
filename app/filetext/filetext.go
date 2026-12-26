package filetext

import (
	"bytes"
	"strings"

	"github.com/ricochet2200/glimmer/editors"
)

// Ending is what a file has after the text its editor holds: a run of
// newlines, or nothing. The zero value is a file with no final newline.
type Ending string

// OneNewline is how a file that had no text yet ends once it has some.
const OneNewline Ending = "\n"

// Split is the text an editor with flavor fl holds of a file, and how the file
// ends. Every newline at the end is kept; a "\r\n" counts as the "\n" that
// glimmer writes for it everywhere in a markdown body. A flavor that keeps the
// final newline itself, as plain text does, gets the whole file as its text.
//
// **Ensures:** Join(fl, text, end) is data again, but for a "\r" in the
// newlines at the end, and for a file that is nothing but newlines.
func Split(fl editors.Flavor, data []byte) (text string, end Ending) {
	front, body, drops := parts(fl, string(data))
	if !drops {
		return front + body, ""
	}
	kept := strings.TrimRight(body, "\r\n")
	if kept == "" {
		return front, OneNewline // no text yet
	}
	return front + kept, Ending(strings.Repeat("\n", strings.Count(body[len(kept):], "\n")))
}

// Join is the file that holds text and ends in end. A file without text, or
// with nothing but front matter, gets no ending. Empty paragraphs at the end of
// a markdown text, which nothing in the file could tell from its ending, are
// left out.
func Join(fl editors.Flavor, text string, end Ending) []byte {
	front, body, drops := parts(fl, text)
	if drops {
		if body = strings.TrimRight(body, "\r\n"); body != "" {
			body += string(end)
		}
	}
	return []byte(front + body)
}

// Holds reports whether a save of text would write data, given how data ends.
func Holds(fl editors.Flavor, text string, data []byte) bool {
	_, end := Split(fl, data)
	return bytes.Equal(Join(fl, text, end), data)
}

// parts cuts src into its front matter, with the blank lines after it, and the
// rest, and reports whether fl drops the newlines at the end of that rest.
func parts(fl editors.Flavor, src string) (front, body string, drops bool) {
	var md editors.MarkdownFlavor
	switch f := fl.(type) {
	case editors.MarkdownFlavor:
		md = f
	case *editors.GlimmerDocFlavor:
		md = f.MarkdownFlavor
	default:
		return "", src, false
	}
	if md.FrontMatter {
		meta, rest := editors.ParseFrontMatter(src)
		return meta.Block(), rest, true
	}
	return "", src, true
}
