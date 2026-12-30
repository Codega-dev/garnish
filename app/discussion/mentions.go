package discussion

import (
	"regexp"
	"slices"
	"strings"

	"github.com/ricochet2200/glimmer/inputs"
)

// WriteMentions rewrites each picked "@Name" in text to the GLFM link
// `[@Name](user:<id>)`. Longer names win so "@Anna" is not eaten by "@Ann".
func WriteMentions(text string, mentions []inputs.Mention) string {
	ms := slices.Clone(mentions)
	slices.SortStableFunc(ms, func(a, b inputs.Mention) int { return len(b.Name) - len(a.Name) })
	var alts []string
	ids := map[string]string{}
	for _, m := range ms {
		if m.ID == "" || m.Name == "" {
			continue
		}
		if _, dup := ids["@"+m.Name]; dup {
			continue
		}
		ids["@"+m.Name] = m.ID
		alts = append(alts, regexp.QuoteMeta("@"+m.Name))
	}
	if len(alts) == 0 {
		return text
	}
	// One pass, longest alternative first: a rewritten link is never
	// re-scanned, so "@Ann" cannot eat the front of "@Anna".
	return regexp.MustCompile(strings.Join(alts, "|")).ReplaceAllStringFunc(text, func(m string) string {
		return "[" + m + "](user:" + ids[m] + ")"
	})
}
