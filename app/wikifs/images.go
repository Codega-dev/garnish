package wikifs

import (
	"bytes"
	"net/url"
	"path"
	"regexp"
	"strings"
)

var (
	codeRe = regexp.MustCompile("(?ms)^[ \t]*```.*?(^[ \t]*```|\\z)|^[ \t]*~~~.*?(^[ \t]*~~~|\\z)|`[^`\n]*`")
	// mdImageRe, htmlImageRe and refDefRe capture an image's address.
	mdImageRe   = regexp.MustCompile(`!\[(?:[^\]\\]|\\.)*\]\(\s*(<[^>\n]*>|[^\s)]+)`)
	htmlImageRe = regexp.MustCompile(`(?i)<(?:img|source|video)\b[^>]*?\ssrc\s*=\s*("[^"]*"|'[^']*'|[^\s>]+)`)
	refDefRe    = regexp.MustCompile(`(?im)^ {0,3}\[[^\]]+\]:\s*(<[^>\n]*>|\S+\.(?:png|jpe?g|gif|svg|webp|bmp)\S*)`)
	schemeRe    = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*:`)
)

// hasSignedBlock reports whether a page's front matter holds the signed: key
// that a publish writes.
func hasSignedBlock(source []byte) bool {
	text := string(bytes.TrimPrefix(source, []byte{0xEF, 0xBB, 0xBF})) // a byte order mark
	first, rest, _ := strings.Cut(text, "\n")
	if strings.TrimRight(first, " \t\r") != "---" {
		return false
	}
	for line := range strings.Lines(rest) {
		line = strings.TrimRight(line, " \t\r\n")
		if line == "---" || line == "..." {
			return false
		}
		if line == "signed:" || strings.HasPrefix(line, "signed: ") {
			return true
		}
	}
	return false
}

// brokenByMove reports whether moving a page from repo path oldPath to newPath
// would make an image address in source lead elsewhere. Images do not move, so
// only addresses relative to the page's folder can break.
func brokenByMove(source, oldPath, newPath string) bool {
	from, to := path.Dir(oldPath), path.Dir(newPath)
	if from == to {
		return false
	}
	text := codeRe.ReplaceAllString(source, "")
	for _, re := range []*regexp.Regexp{mdImageRe, htmlImageRe, refDefRe} {
		for _, m := range re.FindAllStringSubmatch(text, -1) {
			ref := strings.Trim(m[1], `<>"'`)
			if i := strings.IndexAny(ref, "?#"); i >= 0 {
				ref = ref[:i]
			}
			if ref == "" || strings.HasPrefix(ref, "/") || schemeRe.MatchString(ref) {
				continue
			}
			if d, err := url.PathUnescape(ref); err == nil {
				ref = d
			}
			if path.Join(from, ref) != path.Join(to, ref) {
				return true
			}
		}
	}
	return false
}
