package savefile

import (
	"path"
	"strings"
	"unicode"
	"unicode/utf8"
)

// nameMost is how long a name may be, in bytes; a file system has 255, and a number may follow.
const nameMost = 200

// Name is name as a file can be called on every system: without folders, characters that are not
// seen or that a system gives a meaning, and dots or spaces at either end. A long one is cut
// before its ending.
func Name(name string) string {
	name = strings.Map(func(r rune) rune {
		switch {
		case r == utf8.RuneError || unicode.IsControl(r) || unicode.Is(unicode.Cf, r): // Cf turns the writing direction, too
			return -1
		case strings.ContainsRune(`/\:*?"<>|`, r):
			return '-'
		}
		return r
	}, name)
	name = strings.Trim(name, ". ")
	ending := path.Ext(name)
	if len(ending) > nameMost/4 {
		ending = "" // no ending, but a dot in a sentence
	}
	stem := strings.TrimSuffix(name, ending)
	for len(stem)+len(ending) > nameMost {
		_, last := utf8.DecodeLastRuneInString(stem)
		stem = stem[:len(stem)-last]
	}
	if stem = strings.TrimRight(stem, ". "); stem == "" {
		stem = "file"
	}
	if reserved[strings.ToUpper(strings.TrimSpace(strings.SplitN(stem, ".", 2)[0]))] {
		stem = "_" + stem
	}
	return stem + ending
}

// reserved are the names that Windows has for devices, with any ending.
var reserved = func() map[string]bool {
	out := map[string]bool{"CON": true, "PRN": true, "AUX": true, "NUL": true}
	for _, n := range "123456789" {
		out["COM"+string(n)], out["LPT"+string(n)] = true, true
	}
	return out
}()
