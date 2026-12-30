package docpage

import (
	"slices"
	"strings"
)

// voice is one voice a browser reads with.
type voice struct{ name, lang string }

// bestVoice is the index of the voice to read language lang with ("es-MX"), -1 when
// there is none. The browser's own better voices come first: Microsoft's natural ones in
// Edge, Google's elsewhere. Among them the one of the same region wins, then one of the
// language; for Spanish of another region those of Spain come last.
func bestVoice(voices []voice, lang string, edge bool) int {
	want := strings.ToLower(strings.ReplaceAll(lang, "_", "-"))
	base, _, _ := strings.Cut(want, "-")
	if base == "" {
		return -1
	}
	named := func(words ...string) func(voice) bool {
		return func(v voice) bool {
			name := strings.ToLower(v.name)
			return !slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(name, w) })
		}
	}
	makers := []func(voice) bool{named("google"), named()}
	if edge {
		makers = []func(voice) bool{named("microsoft", "natural"), named("microsoft"), named()}
	}
	of := func(v voice) string { return strings.ToLower(strings.ReplaceAll(v.lang, "_", "-")) }
	spoken := func(v voice) bool { got, _, _ := strings.Cut(of(v), "-"); return got == base }
	places := []func(voice) bool{
		func(v voice) bool { return of(v) == want },
		func(v voice) bool { return spoken(v) && (base != "es" || want == "es-es" || of(v) != "es-es") },
		spoken,
	}
	for _, maker := range makers {
		for _, place := range places {
			if i := slices.IndexFunc(voices, func(v voice) bool { return maker(v) && place(v) }); i >= 0 {
				return i
			}
		}
	}
	return -1
}
