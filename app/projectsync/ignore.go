package projectsync

import (
	"path"
	"regexp"
	"strings"
)

// ignoreRule is one line of a .gitignore.
type ignoreRule struct {
	dir     string // the folder its file is in, "" for the root
	re      *regexp.Regexp
	negate  bool
	dirOnly bool
}

// ignoreRules are a repository's .gitignore files, outer folders first. They
// matter because the server adds files with `git add`, which refuses an ignored
// one and with it the whole commit.
type ignoreRules []ignoreRule

// parseIgnore reads the .gitignore of folder dir.
func parseIgnore(dir, text string) ignoreRules {
	var out ignoreRules
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSuffix(line, "\r")
		for strings.HasSuffix(line, " ") && !strings.HasSuffix(line, `\ `) {
			line = line[:len(line)-1]
		}
		if line == "" || line[0] == '#' {
			continue
		}
		r := ignoreRule{dir: dir}
		if line[0] == '!' {
			r.negate, line = true, line[1:]
		}
		if strings.HasSuffix(line, "/") {
			r.dirOnly, line = true, strings.TrimSuffix(line, "/")
		}
		if line == "" {
			continue
		}
		// A slash at the start or inside ties the pattern to its folder.
		anchored := strings.Contains(line, "/")
		line = strings.TrimPrefix(line, "/")
		if !anchored {
			line = "**/" + line
		}
		re, err := regexp.Compile("^" + globRegexp(line) + "$")
		if err != nil {
			continue // git matches nothing with a broken pattern
		}
		r.re = re
		out = append(out, r)
	}
	return out
}

// globRegexp is a .gitignore pattern as a regular expression.
func globRegexp(p string) string {
	var sb strings.Builder
	for i := 0; i < len(p); {
		switch {
		case strings.HasPrefix(p[i:], "**/") && (i == 0 || p[i-1] == '/'):
			sb.WriteString("(?:.*/)?")
			i += 3
		case p[i:] == "**" && i > 0 && p[i-1] == '/':
			sb.WriteString(".+")
			i += 2
		case p[i] == '*':
			for i < len(p) && p[i] == '*' {
				i++
			}
			sb.WriteString("[^/]*")
		case p[i] == '?':
			sb.WriteString("[^/]")
			i++
		case p[i] == '[':
			end := strings.IndexByte(p[i+1:], ']')
			if end == 0 { // []x] holds a bracket
				if e := strings.IndexByte(p[i+2:], ']'); e >= 0 {
					end = e + 1
				}
			}
			if end <= 0 {
				sb.WriteString(`\[`)
				i++
				continue
			}
			class := p[i+1 : i+1+end]
			i += end + 2
			sb.WriteByte('[')
			if class[0] == '!' || class[0] == '^' {
				sb.WriteString("^/")
				class = class[1:]
			}
			sb.WriteString(strings.NewReplacer(`[`, `\[`, `]`, `\]`).Replace(class))
			sb.WriteByte(']')
		case p[i] == '\\' && i+1 < len(p):
			sb.WriteString(regexp.QuoteMeta(p[i+1 : i+2]))
			i += 2
		default:
			sb.WriteString(regexp.QuoteMeta(p[i : i+1]))
			i++
		}
	}
	return sb.String()
}

// ignored reports whether git would ignore a file at p. A file in an ignored
// folder is ignored whatever other rules say.
func (rs ignoreRules) ignored(p string) bool {
	if len(rs) == 0 {
		return false
	}
	for i := 0; i <= len(p); i++ {
		if i == len(p) || p[i] == '/' {
			if rs.match(p[:i], i < len(p)) {
				return true
			}
		}
	}
	return false
}

// match is the last rule that speaks of p itself.
func (rs ignoreRules) match(p string, isDir bool) bool {
	for i := len(rs) - 1; i >= 0; i-- {
		r := rs[i]
		rel := p
		if r.dir != "" {
			var ok bool
			if rel, ok = strings.CutPrefix(p, r.dir+"/"); !ok {
				continue
			}
		}
		if (!r.dirOnly || isDir) && r.re.MatchString(rel) {
			return !r.negate
		}
	}
	return false
}

// isIgnoreFile reports whether p is a .gitignore.
func isIgnoreFile(p string) bool { return path.Base(p) == ".gitignore" }
