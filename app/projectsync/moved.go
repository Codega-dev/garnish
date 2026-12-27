package projectsync

import (
	"context"
	"maps"
	"path"
	"slices"
	"strings"
)

// whyMoved is for a file that a moved folder took along, when it is not clear which one of
// that name it is. Only an older plugin has that, see ownVersion.
const whyMoved = "a folder was moved, and more than one file of this name was put into it. Give the file here another name, then publish again"

// question is a conflict with the main version as it is put to a person.
type question struct {
	MainConflict
	// gone: the server's merge does not have the file at all, and does not ask about it.
	gone bool
	why  string // set if nobody can answer it
}

// ownTexts makes what the server's git answers about a merge a matter between two people:
// mine is the draft's file at the path, and theirs is the main version's.
//
// git follows files that were moved, and first merges what both sides did to one. When
// something else is at its new place, or the other side has moved it elsewhere, the result
// is in the answer as if it were a side's file: a text that nobody wrote, with git's marks
// in it perhaps, or another file of the other side. So a version of the answer counts only
// if it is that side's file at the path, or one that this side has elsewhere, where git has
// followed a move. What the other side had done to the moved file is in no other answer
// then, and gets a question of its own, at the place where that side has the file.
//
// draft and main are all the files of the two. main may be nil if no conflict needs it
// (needsMain).
//
// **invariant:** every version in a question is that of a file of its side.
// **On error:** the Remote's.
func (e *Engine) ownTexts(ctx context.Context, files []MainConflict, draft, main map[string]string) ([]question, error) {
	var out []question
	listed := map[string]bool{}
	var madeDraft, madeMain []string // what git had put in the place of a side's file
	for _, f := range files {
		listed[f.Path] = true
		q := question{MainConflict: f}
		if _, why := nameClash(f.Path, draft, main); why != "" {
			out = append(out, q)
			continue
		}
		var ok bool
		if q.Draft, ok = ownVersion(f.Path, f.Draft, draft, main); !ok {
			q.why = whyMoved
		}
		if q.Draft != f.Draft && f.Draft != "" {
			madeDraft = append(madeDraft, f.Draft)
		}
		if main != nil {
			if q.Main, ok = ownVersion(f.Path, f.Main, main, draft); !ok {
				q.why = whyMoved
			}
			if q.Main != f.Main && f.Main != "" {
				madeMain = append(madeMain, f.Main)
			}
		}
		out = append(out, q)
	}
	if len(madeDraft)+len(madeMain) == 0 {
		return out, nil
	}
	changes, err := e.cfg.Remote.Changes(ctx, e.st.Draft)
	if err != nil {
		return nil, err
	}
	// Where the draft changed nothing it has what both started from.
	base := maps.Clone(draft)
	for _, c := range changes {
		base[c.Path] = c.Old
	}
	var moved []question
	need := map[string]bool{}
	for p, b := range base {
		d, m := draft[p], main[p]
		if b == "" || listed[p] {
			continue
		}
		made, changed := madeDraft, m
		if d != "" {
			made, changed = madeMain, d
		}
		if (d == "") == (m == "") || changed == b || len(made) == 0 {
			continue
		}
		moved = append(moved, question{MainConflict: MainConflict{Path: p, Base: b, Draft: d, Main: m}, gone: true})
		for _, v := range append([]string{b, changed}, made...) {
			need[v] = true
		}
	}
	content := map[string][]byte{}
	if err := readAll(ctx, e.cfg.Remote, sortedKeys(need), func(c Contents) error {
		for v, b := range c.Files {
			content[v] = b
		}
		return nil
	}); err != nil {
		return nil, err
	}
	for _, q := range moved {
		made, changed := madeDraft, q.Main
		if q.Draft != "" {
			made, changed = madeMain, q.Draft
		}
		if slices.ContainsFunc(made, func(v string) bool {
			return v == changed || mayHold(content[v], content[q.Base], content[changed])
		}) {
			out = append(out, q)
		}
	}
	slices.SortFunc(out, func(a, b question) int { return strings.Compare(a.Path, b.Path) })
	return out, nil
}

// needsMain reports whether a conflict may have a version that is not a file of its side: git
// names no base where something else is in the new place of a moved file.
func needsMain(files []MainConflict, draft map[string]string) bool {
	return slices.ContainsFunc(files, func(f MainConflict) bool {
		return f.Base == "" || f.Draft == "" && f.Main == "" || strings.Contains(f.Path, "~") || draft[f.Path] != "" && draft[f.Path] != f.Draft
	})
}

// ownVersion is the version of the file of one side that git's v at p stands for, "" for
// none. own are the files of that side.
//
// The rest is for a plugin from before it had git leave folders alone
// (merge.directoryRenames=false). There a folder that the other side moved takes along what
// this side has put into it: the file is not at p, but one of the same name is where this side
// has the folder. It reports false if that may be any of several. Without this the person
// would be told that they deleted the file, and the answer would publish that.
func ownVersion(p, v string, own, other map[string]string) (string, bool) {
	if own[p] != "" || v == "" {
		return own[p], true
	}
	if slices.Contains(slices.Collect(maps.Values(own)), v) {
		return v, true
	}
	found := ""
	for q, w := range own {
		if path.Base(q) == path.Base(p) && other[q] == "" {
			if found != "" && found != w {
				return "", false
			}
			found = w
		}
	}
	return found, true
}

// mayHold reports whether made can be what git merged a file into that changed from base to
// text. All lines that are new in text are in it then, whether they clashed or not. Of what is
// not text git takes one side, so that tells nothing.
func mayHold(made, base, text []byte) bool {
	if made == nil || base == nil || text == nil || !isText(made) || !isText(base) || !isText(text) {
		return true
	}
	lines := func(b []byte) map[string]bool {
		out := map[string]bool{}
		for l := range strings.Lines(string(b)) {
			out[strings.TrimRight(l, "\r\n")] = true
		}
		return out
	}
	had, has := lines(base), lines(made)
	for l := range lines(text) {
		if !had[l] && !has[l] {
			return false
		}
	}
	return true
}
