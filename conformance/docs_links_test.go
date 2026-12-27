package conformance

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"unicode"
)

// docsLinkFinding is one relative markdown link or image that does not
// resolve, or a fragment that names no heading of its target.
type docsLinkFinding struct {
	File   string // slash path relative to the repo root
	Line   int
	Target string
	Detail string
}

var (
	docLinkPattern     = regexp.MustCompile(`!?\[[^\]]*\]\(([^)\n]+)\)`)
	docATXHeading      = regexp.MustCompile(`^ {0,3}(#{1,6})(?:[ \t]+(.*?))?[ \t]*$`)
	docSetextUnderline = regexp.MustCompile(`^ {0,3}(=+|-+)[ \t]*$`)
	docInlineLink      = regexp.MustCompile(`!?\[([^\]]*)\]\([^)]*\)`)
	docHTMLTag         = regexp.MustCompile(`<[^>]*>`)
	docATXClosingHash  = regexp.MustCompile(`[ \t]+#+[ \t]*$`)
)

// stripDocFences blanks fenced code blocks (``` or ~~~, up to three leading
// spaces), preserving line numbering.
func stripDocFences(text string) []string {
	lines := strings.Split(text, "\n")
	out := make([]string, len(lines))
	inFence := false
	fenceChar := byte(0)
	fenceLen := 0
	for i, line := range lines {
		trimmed := line
		for k := 0; k < 3 && strings.HasPrefix(trimmed, " "); k++ {
			trimmed = trimmed[1:]
		}
		fc := byte(0)
		if strings.HasPrefix(trimmed, "```") {
			fc = '`'
		} else if strings.HasPrefix(trimmed, "~~~") {
			fc = '~'
		}
		if fc != 0 {
			n := 0
			for n < len(trimmed) && trimmed[n] == fc {
				n++
			}
			if !inFence {
				inFence, fenceChar, fenceLen = true, fc, n
			} else if fc == fenceChar && n >= fenceLen {
				inFence = false
			}
			continue
		}
		if inFence {
			continue
		}
		out[i] = line
	}
	return out
}

// docInlineCodeSpans returns the text of every CommonMark inline-code span
// in line (backtick runs of matching length).
func docInlineCodeSpans(line string) []string {
	var spans []string
	for i := 0; i < len(line); {
		if line[i] != '`' {
			i++
			continue
		}
		j := i
		for j < len(line) && line[j] == '`' {
			j++
		}
		run := j - i
		k := j
		matched := false
		for k < len(line) {
			if line[k] != '`' {
				k++
				continue
			}
			e := k
			for e < len(line) && line[e] == '`' {
				e++
			}
			if e-k == run {
				content := line[j:k]
				if len(content) >= 2 && content[0] == ' ' && content[len(content)-1] == ' ' && strings.TrimSpace(content) != "" {
					content = content[1 : len(content)-1]
				}
				spans = append(spans, content)
				i = e
				matched = true
				break
			}
			k = e
		}
		if !matched {
			i = j
		}
	}
	return spans
}

// stripDocInlineCode blanks inline-code spans so markdown-looking text inside
// them is not mistaken for a link.
func stripDocInlineCode(line string) string {
	var b strings.Builder
	for i := 0; i < len(line); {
		if line[i] != '`' {
			b.WriteByte(line[i])
			i++
			continue
		}
		j := i
		for j < len(line) && line[j] == '`' {
			j++
		}
		run := j - i
		k := j
		closed := false
		for k < len(line) {
			if line[k] != '`' {
				k++
				continue
			}
			e := k
			for e < len(line) && line[e] == '`' {
				e++
			}
			if e-k == run {
				for n := i; n < e; n++ {
					b.WriteByte(' ')
				}
				i = e
				closed = true
				break
			}
			k = e
		}
		if !closed {
			b.WriteString(line[i:j])
			i = j
		}
	}
	return b.String()
}

// renderHeadingText approximates the rendered inline text of a markdown
// heading: code spans lose their backticks, links keep their text, tags and
// emphasis markers disappear.
func renderHeadingText(h string) string {
	// Replace inline code spans with their content.
	var b strings.Builder
	for i := 0; i < len(h); {
		if h[i] != '`' {
			b.WriteByte(h[i])
			i++
			continue
		}
		j := i
		for j < len(h) && h[j] == '`' {
			j++
		}
		run := j - i
		k := j
		closed := false
		for k < len(h) {
			if h[k] != '`' {
				k++
				continue
			}
			e := k
			for e < len(h) && h[e] == '`' {
				e++
			}
			if e-k == run {
				content := h[j:k]
				if len(content) >= 2 && content[0] == ' ' && content[len(content)-1] == ' ' {
					content = content[1 : len(content)-1]
				}
				b.WriteString(content)
				i = e
				closed = true
				break
			}
			k = e
		}
		if !closed {
			i = j
		}
	}
	s := b.String()
	s = docInlineLink.ReplaceAllString(s, "$1")
	s = docHTMLTag.ReplaceAllString(s, "")
	s = strings.NewReplacer("**", "", "__", "", "*", "", "~~", "").Replace(s)
	return s
}

// githubHeadingSlug applies GitHub's heading slug rules to rendered text:
// lowercase; keep letters, digits, spaces, hyphens and underscores; turn
// spaces into hyphens.
func githubHeadingSlug(text string) string {
	s := strings.ToLower(strings.TrimSpace(text))
	var b strings.Builder
	for _, r := range s {
		switch {
		case unicode.IsLetter(r), unicode.IsDigit(r), r == '-', r == '_':
			b.WriteRune(r)
		case r == ' ':
			b.WriteByte('-')
		}
	}
	return b.String()
}

// docHeadingSlugs parses the headings of a markdown document and returns
// their GitHub anchor slugs, with duplicate headings suffixed -1, -2, ...
func docHeadingSlugs(text string) map[string]bool {
	lines := stripDocFences(text)
	slugs := map[string]bool{}
	counts := map[string]int{}
	add := func(raw string) {
		base := githubHeadingSlug(renderHeadingText(raw))
		if base == "" {
			return
		}
		n := counts[base]
		counts[base] = n + 1
		s := base
		if n > 0 {
			s = fmt.Sprintf("%s-%d", base, n)
		}
		slugs[s] = true
	}
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if strings.HasPrefix(strings.TrimLeft(line, " "), "```") || strings.HasPrefix(strings.TrimLeft(line, " "), "~~~") {
			continue
		}
		if m := docATXHeading.FindStringSubmatch(line); m != nil {
			body := strings.TrimSpace(m[2])
			body = docATXClosingHash.ReplaceAllString(body, "")
			add(body)
			continue
		}
		if i+1 < len(lines) && strings.TrimSpace(line) != "" && docSetextUnderline.MatchString(lines[i+1]) {
			add(strings.TrimSpace(line))
			i++
		}
	}
	return slugs
}

// docBasePath is a doc link target with its fragment split off.
func docSplitLinkTarget(raw string) (path, anchor string) {
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(raw, "<") {
		if end := strings.Index(raw, ">"); end >= 0 {
			raw = raw[1:end]
		}
	} else if i := strings.IndexAny(raw, " \t"); i >= 0 {
		raw = raw[:i]
	}
	if i := strings.Index(raw, "#"); i >= 0 {
		return raw[:i], raw[i+1:]
	}
	return raw, ""
}

// scanDocLinks walks docs/**/*.md and README.md under root and returns every
// relative link or image that does not resolve, and every #anchor that does
// not match a heading of its target. Absolute URLs and fenced/inline code are
// skipped; links into a known sibling repository are skipped when that
// sibling directory is absent.
func scanDocLinks(root string) ([]docsLinkFinding, error) {
	var files []string
	readme := filepath.Join(root, "README.md")
	if _, err := os.Stat(readme); err == nil {
		files = append(files, readme)
	}
	docsDir := filepath.Join(root, "docs")
	err := filepath.WalkDir(docsDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if strings.HasSuffix(d.Name(), ".md") {
			files = append(files, path)
		}
		return nil
	})
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	sort.Strings(files)

	slugCache := map[string]map[string]bool{}
	var findings []docsLinkFinding
	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		rel, err := filepath.Rel(root, file)
		if err != nil {
			return nil, err
		}
		rel = filepath.ToSlash(rel)
		lines := stripDocFences(string(raw))
		for lineNo, line := range lines {
			if strings.TrimSpace(line) == "" {
				continue
			}
			scrubbed := stripDocInlineCode(line)
			for _, m := range docLinkPattern.FindAllStringSubmatch(scrubbed, -1) {
				rawTarget := m[1]
				dest, anchor := docSplitLinkTarget(rawTarget)
				if strings.HasPrefix(dest, "http://") || strings.HasPrefix(dest, "https://") ||
					strings.HasPrefix(dest, "mailto:") || strings.HasPrefix(dest, "//") ||
					strings.HasPrefix(dest, "/") || strings.Contains(dest, ":") {
					continue
				}
				if decoded, err := url.PathUnescape(dest); err == nil {
					dest = decoded
				}
				target := file
				if dest != "" {
					target = filepath.Clean(filepath.Join(filepath.Dir(file), filepath.FromSlash(dest)))
					if _, err := os.Stat(target); err != nil {
						if docsSiblingMissing(root, target) {
							continue
						}
						findings = append(findings, docsLinkFinding{
							File: rel, Line: lineNo + 1, Target: strings.TrimSpace(rawTarget),
							Detail: "target does not exist",
						})
						continue
					}
				}
				if anchor == "" {
					continue
				}
				if decoded, err := url.PathUnescape(anchor); err == nil {
					anchor = decoded
				}
				if !strings.HasSuffix(target, ".md") {
					continue
				}
				slugs, ok := slugCache[target]
				if !ok {
					data, err := os.ReadFile(target)
					if err != nil {
						continue
					}
					slugs = docHeadingSlugs(string(data))
					slugCache[target] = slugs
				}
				if !slugs[strings.ToLower(anchor)] {
					findings = append(findings, docsLinkFinding{
						File: rel, Line: lineNo + 1, Target: strings.TrimSpace(rawTarget),
						Detail: "anchor matches no heading",
					})
				}
			}
		}
	}
	return findings, nil
}

// docsSiblingMissing reports whether target lies inside a known sibling
// checkout (glimmer, omni, mci) whose directory is not present.
func docsSiblingMissing(root, target string) bool {
	parent := filepath.Dir(root)
	rel, err := filepath.Rel(parent, target)
	if err != nil || strings.HasPrefix(rel, "..") {
		return false
	}
	first := strings.Split(filepath.ToSlash(rel), "/")[0]
	switch first {
	case "glimmer", "omni", "mci":
		info, err := os.Stat(filepath.Join(parent, first))
		return err != nil || !info.IsDir()
	}
	return false
}

// TestDocsLinksResolve checks every relative markdown link and image under
// docs/ and in README.md: the target must exist and an #anchor must match a
// heading of the target by GitHub's slug rules. Absolute URLs and links in
// code are skipped. Historical documents carry exact per-file counts in
// docsLinkBacklog; everything else must be clean.
func TestDocsLinksResolve(t *testing.T) {
	t.Parallel()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Dir(cwd)
	findings, err := scanDocLinks(root)
	if err != nil {
		t.Fatal(err)
	}
	actual := map[string][]docsLinkFinding{}
	for _, f := range findings {
		actual[f.File] = append(actual[f.File], f)
	}
	for file, fs := range actual {
		if !strings.HasPrefix(file, "docs/plans/") {
			for _, f := range fs {
				t.Errorf("%s:%d: %s (%s)", f.File, f.Line, f.Target, f.Detail)
			}
			continue
		}
		want, ok := docsLinkBacklog[file]
		if !ok {
			for _, f := range fs {
				t.Errorf("%s:%d: %s (%s) — unlisted historical file", f.File, f.Line, f.Target, f.Detail)
			}
			continue
		}
		if len(fs) != want {
			t.Errorf("%s: %d broken links, backlog pins %d", file, len(fs), want)
		}
	}
	for file, want := range docsLinkBacklog {
		if !strings.HasPrefix(file, "docs/plans/") {
			t.Errorf("docsLinkBacklog lists %s, which is not a historical plan record", file)
		}
		if got := len(actual[file]); got != want {
			t.Errorf("%s: %d broken links, backlog pins %d — update the backlog exactly", file, got, want)
		}
	}
	if got, want := docsLinkBacklogTotal(), 12; got != want {
		t.Errorf("docsLinkBacklogTotal() = %d, docs/kb/conformance/rules.md records %d", got, want)
	}
}

// TestDocsLinksResolveSelfTest proves the scanner reports a broken link and a
// broken anchor.
func TestDocsLinksResolveSelfTest(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	mustWrite := func(rel, content string) {
		t.Helper()
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mustWrite("README.md", "[ok](docs/target.md)\n")
	mustWrite("docs/target.md", "# Good Heading\n\n## Second Heading\n")
	mustWrite("docs/broken.md", ""+
		"[missing](nope.md)\n"+
		"[bad anchor](target.md#does-not-exist)\n"+
		"[good anchor](target.md#good-heading)\n"+
		"[own anchor](#bad-anchor)\n"+
		"```\n[ignored](not-a-link.md)\n```\n"+
		"`[ignored](also-not-a-link.md)`\n")
	findings, err := scanDocLinks(root)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{
		"nope.md":                  false,
		"target.md#does-not-exist": false,
		"#bad-anchor":              false,
	}
	for _, f := range findings {
		key := f.Target
		if _, ok := want[key]; ok {
			want[key] = true
		}
	}
	for target, seen := range want {
		if !seen {
			t.Errorf("self-test: expected a finding for %s, got %+v", target, findings)
		}
	}
	if len(findings) != len(want) {
		t.Errorf("self-test: got %d findings, want %d: %+v", len(findings), len(want), findings)
	}
}
