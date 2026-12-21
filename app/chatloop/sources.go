package chatloop

import (
	"fmt"
	"strings"
)

// SourcesSection extracts the ordered sources lists the tool results carry
// (each after a line that is exactly "## Sources") and returns one merged
// GLFM sources section: entries in first-seen order, deduplicated by
// entry text and numbered from 1. It returns "" when no result holds an
// entry.
//
// **invariant:** entry text is never rewritten; only its number changes
// when lists merge.
func SourcesSection(results []string) string {
	var entries []string
	seen := map[string]bool{}
	for _, text := range results {
		lines := strings.Split(text, "\n")
		for i := 0; i < len(lines); i++ {
			if strings.TrimSuffix(lines[i], "\r") != "## Sources" {
				continue
			}
			j := i + 1
			for j < len(lines) && strings.TrimSpace(lines[j]) == "" {
				j++
			}
			for ; j < len(lines); j++ {
				entry, ok := sourceEntry(lines[j])
				if !ok {
					break
				}
				if !seen[entry] {
					seen[entry] = true
					entries = append(entries, entry)
				}
			}
			i = j - 1
		}
	}
	if len(entries) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("## Sources\n\n")
	for i, e := range entries {
		fmt.Fprintf(&b, "%d. %s\n", i+1, e)
	}
	return b.String()
}

// sourceEntry parses one ordered-list line ("<digits>. <text>") and
// returns the entry text verbatim.
func sourceEntry(line string) (string, bool) {
	line = strings.TrimSuffix(line, "\r")
	i := 0
	for i < len(line) && line[i] >= '0' && line[i] <= '9' {
		i++
	}
	if i == 0 || !strings.HasPrefix(line[i:], ". ") {
		return "", false
	}
	entry := line[i+2:]
	if entry == "" {
		return "", false
	}
	return entry, true
}

// withSources returns answer with the merged sources section appended,
// unless there is nothing to append or answer already carries a
// "## Sources" line.
func withSources(answer string, results []string) string {
	section := SourcesSection(results)
	if section == "" {
		return answer
	}
	for _, line := range strings.Split(answer, "\n") {
		if strings.TrimSuffix(line, "\r") == "## Sources" {
			return answer
		}
	}
	return strings.TrimRight(answer, "\n") + "\n\n" + section
}
