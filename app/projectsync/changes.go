package projectsync

import (
	"cmp"
	"encoding/base64"
	"maps"
	"slices"
	"strings"
)

// change is a file whose local version is not the server's.
type change struct {
	path    string
	version string // "" = deleted
	base    string
	size    int64
}

// changeSet is what differs in the folder from what it was last level with.
type changeSet struct {
	send       []change // can go now, in the order they have to
	waiting    []string // all that is not on the server, by path
	missing    []string // gone in suspicious numbers
	unsendable []FileNote
	ignored    []string
	marks      []string // path and version of each waiting file
	why        map[string]string
}

// fingerprint tells one set of changes from another, "" for none.
func (c *changeSet) fingerprint() string {
	if len(c.marks) == 0 {
		return ""
	}
	return Version([]byte(strings.Join(c.marks, "\n")))
}

// Deletions beyond these are asked about: at least massDeletions files, more
// than half of what there was.
const massDeletions = 10

// noteLost marks files that disappeared in suspicious numbers (fileState.Lost):
// many at once, or some while nothing else is as this folder had it. In the
// latter case the folder was lost, and what has an old name was written after
// that, by somebody who did not have the version its base names.
//
// **Requires:** the folder was scanned just now.
func (e *Engine) noteLost() {
	unseen := func(p string) {
		e.st.Files[p] = &fileState{} // both added it
		e.st.Head = ""
	}
	arrived := map[string]bool{} // versions of new files: a file that moved is not lost
	for p := range e.disk.files {
		v, known := e.disk.version(p)
		f := e.st.Files[p]
		if known && v != "" && (f == nil || f.Base == "") {
			arrived[v] = true
		}
	}
	files, left := 0, 0
	var gone, deleted, rewritten []string
	for _, p := range sortedKeys(e.st.Files) {
		f := e.st.Files[p]
		v, known := e.disk.version(p)
		switch {
		case !f.absent() || !known:
		case f.had(v):
			f.Lost, f.Drop = false, nil // it is back
		case v != "":
			unseen(p)
			continue
		case arrived[f.Base]:
			f.Lost = false // it was in the middle of a move
		}
		if f.Base == "" || f.Large || f.Drop != nil {
			continue
		}
		files++
		switch {
		case !known || f.had(v) || v == "" && arrived[f.Base]:
			left++
		case v != "":
			rewritten = append(rewritten, p)
		case f.Lost:
		case f.deleted():
			deleted = append(deleted, p)
		default:
			gone = append(gone, p)
		}
	}
	// One file changed and the only other one deleted is work, not a loss.
	lost := left == 0 && (len(gone) >= 2 || len(gone) == 1 && len(rewritten) == 0 && (files >= 2 || !e.disk.any()))
	if lost {
		// Files the person did delete too, as long as the server has them: perhaps
		// they were moved, and where they went is lost.
		gone = append(gone, deleted...)
	}
	if lost || len(gone) >= massDeletions && 2*len(gone) > files {
		for _, p := range gone {
			f := e.st.Files[p]
			f.Lost, f.Gone, f.Conflict = true, false, nil
		}
	}
	if lost {
		for _, p := range rewritten {
			unseen(p)
		}
	}
}

// changes compares the folder, as last scanned, with the state.
func (e *Engine) changes() *changeSet {
	c := &changeSet{why: map[string]string{}}
	wait := func(p, v, why string) {
		c.waiting = append(c.waiting, p)
		c.marks = append(c.marks, p+" "+v)
		if why != "" {
			c.why[p] = why
		}
	}
	for _, p := range e.paths(nil) {
		f := e.st.Files[p]
		if f == nil {
			f = &fileState{}
		}
		v, known := e.disk.version(p)
		local := e.disk.files[p]
		switch {
		case f.Large:
			continue
		case known && f.Drop != nil && *f.Drop == v:
			continue // given up; the next pull replaces it
		case !known:
			if why := e.disk.oddity(p); why != "" {
				wait(p, "?", why)
				c.unsendable = append(c.unsendable, FileNote{p, why})
			} else {
				wait(p, "?", "it is being written")
			}
			continue
		case f.Lost && v == "":
			wait(p, v, "it disappeared together with many others")
			c.missing = append(c.missing, p)
			continue
		case f.Drop != nil:
			// Saved again after it was given up; the pull that comes before a
			// send sorts it out.
			wait(p, v, "")
			c.send = append(c.send, change{path: p, version: v, base: f.Base})
			continue
		case f.clean(v):
			continue
		case f.Conflict != nil:
			wait(p, v, f.Conflict.Why)
			continue
		case v != "" && f.Base == "" && e.disk.ignore.ignored(p):
			c.ignored = append(c.ignored, p)
			continue
		}
		ch := change{path: p, version: v, base: f.Base}
		if v != "" {
			ch.size = local.info.Size()
		}
		if e.server != nil && e.server[p].Version != f.Base {
			// The server's version must be merged in first. That is sendAll's
			// work too, unless something stands in the way.
			why := e.behind(p, f)
			wait(p, v, why)
			if e.blocked[p] == "" && !e.cfg.Busy(p) {
				c.send = append(c.send, ch)
			}
			continue
		}
		if why := e.refused[p+" "+v]; why != "" || ch.size > e.cfg.MaxFile || wireSize(ch) > e.cfg.MaxSend {
			if why == "" {
				why = "it is too large to send"
			}
			wait(p, v, why)
			c.unsendable = append(c.unsendable, FileNote{p, why})
			continue
		}
		wait(p, v, "")
		c.send = append(c.send, ch)
	}
	e.holdMoves(c)
	e.untangle(c)
	slices.Sort(c.waiting)
	slices.Sort(c.marks)
	return c
}

// holdMoves keeps back the removal of a file that moved to where it cannot be sent
// now (a conflict, say): the server would have it nowhere.
func (e *Engine) holdMoves(c *changeSet) {
	sent, held := map[string]bool{}, map[string]string{}
	for _, ch := range c.send {
		sent[ch.path] = true
	}
	for _, p := range c.waiting {
		if v, _ := e.disk.version(p); v != "" && !sent[p] {
			held[v] = p
		}
	}
	c.send = slices.DeleteFunc(c.send, func(ch change) bool {
		to := held[ch.base]
		if ch.version != "" || to == "" {
			return false
		}
		c.why[ch.path] = "it moved to " + to + ", which has to be sent first"
		return true
	})
}

// any reports whether there is any file in the folder.
func (d *disk) any() bool {
	for _, f := range d.files {
		if f.info != nil {
			return true
		}
	}
	return false
}

// paths lists every path of the folder, the state and more, in order.
func (e *Engine) paths(more map[string]ListedFile) []string {
	all := make(map[string]bool, len(e.disk.files)+len(more))
	for p, f := range e.disk.files {
		if f.info != nil {
			all[p] = true
		}
	}
	for p := range e.st.Files {
		all[p] = true
	}
	for p := range more {
		all[p] = true
	}
	return sortedKeys(all)
}

func sortedKeys[V any](m map[string]V) []string { return slices.Sorted(maps.Keys(m)) }

// untangle puts c.send in the order the server has to apply it, and takes out
// files that cannot be written there: a file and a folder of one name.
//
// The order also makes a send that is cut into several commits safe to stop
// after any of them. First go removals that make room for a write, then
// .gitignore files (the server refuses what the old one excludes), then writes,
// and the other removals last, so a file that moved is there twice for a moment
// and never missing.
func (e *Engine) untangle(c *changeSet) {
	removed, written, folders := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, ch := range c.send {
		if ch.version == "" {
			removed[ch.path] = true
			continue
		}
		written[ch.path] = true
		eachFolder(ch.path, func(d string) { folders[d] = true })
	}
	serverFolders := map[string]bool{}
	for p := range e.server {
		if !removed[p] {
			eachFolder(p, func(d string) { serverFolders[d] = true })
		}
	}
	c.send = slices.DeleteFunc(c.send, func(ch change) bool {
		if ch.version == "" || ch.base != "" {
			return false
		}
		why := ""
		if serverFolders[ch.path] {
			why = "the server has a folder of this name"
		}
		eachFolder(ch.path, func(d string) {
			if e.server[d].Version != "" && !removed[d] {
				why = "the server has a file where its folder is"
			}
		})
		if why != "" {
			c.why[ch.path] = why
			c.unsendable = append(c.unsendable, FileNote{ch.path, why})
		}
		return why != ""
	})
	rank := func(ch change) int {
		switch {
		case ch.version == "":
			room := folders[ch.path]
			eachFolder(ch.path, func(d string) { room = room || written[d] })
			if room {
				return 0
			}
			return 3
		case isIgnoreFile(ch.path):
			return 1
		}
		return 2
	}
	slices.SortStableFunc(c.send, func(a, b change) int {
		return cmp.Or(cmp.Compare(rank(a), rank(b)), cmp.Compare(a.path, b.path))
	})
}

// eachFolder calls fn with every folder above p.
func eachFolder(p string, fn func(string)) {
	for i := range p {
		if p[i] == '/' {
			fn(p[:i])
		}
	}
}

// wireSize bounds what a change takes up in a commit's message.
func wireSize(c change) int64 {
	return int64(base64.StdEncoding.EncodedLen(int(c.size))) + 6*int64(len(c.path)) + 200
}

// partFiles is how many files one commit takes. The plugin stages them one by one, at
// some 20 to 40 ms each on a slow machine, has 30 s for a call and lets nobody else in
// meanwhile.
const partFiles = 200

// firstPart is as much of send as one commit takes.
func firstPart(send []change, limit int64) []change {
	size := int64(2000) // the rest of the message
	for i, c := range send {
		if size += wireSize(c); i == partFiles || size > limit && i > 0 {
			return send[:i]
		}
	}
	return send
}
