package projectsync

import (
	"cmp"
	"encoding/base64"
	"maps"
	"path"
	"slices"
	"strings"
	"time"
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
	// clash are those of unsendable that go once a file or a folder of the same name is
	// out of the way.
	clash map[string]bool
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
		e.anew(p) // both added it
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
	var alsoGone, rewrittenToo []string // of files whose first send was not answered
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
		if f.Base == "" && f.Drop == nil && len(f.Sent) > 0 && known {
			switch {
			case v == "":
				alsoGone = append(alsoGone, p)
			case !f.had(v):
				rewrittenToo = append(rewrittenToo, p)
			}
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
		gone = append(append(gone, deleted...), alsoGone...)
		rewritten = append(rewritten, rewrittenToo...)
	}
	if lost || len(gone) >= massDeletions && 2*len(gone) > files {
		for _, p := range gone {
			f := e.st.Files[p]
			f.Lost, f.Stray, f.Gone, f.Conflict = true, "", false, nil
		}
	}
	if lost {
		for _, p := range rewritten {
			unseen(p)
		}
	}
}

// strayTime is how far apart the two halves of a move may be: the file that goes and the
// one that comes.
const strayTime = time.Minute

// noteStrays marks files that disappeared about when an ignored file came
// (fileState.Lost, Stray). One may have become the other, edited on the way, so that
// nothing else tells: then the server's copy is the only one that anybody else has. It may
// have gone by way of a new file.
//
// **Requires:** the folder was scanned just now.
func (e *Engine) noteStrays() {
	now := time.Now()
	old := map[string]bool{}
	for _, p := range e.st.Ignored {
		old[p] = true
	}
	first := e.st.Ignored == nil
	was := e.strays
	e.strays, e.st.Ignored = map[string]time.Time{}, []string{}
	arrived := map[string]bool{}
	for _, p := range sortedKeys(e.disk.files) {
		v, known := e.disk.version(p)
		f := e.st.Files[p]
		if known && v == "" || f != nil && f.Base != "" {
			continue
		}
		if !e.disk.ignore.ignored(p) {
			arrived[v] = true
			continue
		}
		since, ok := was[p]
		if !ok {
			since = now
		}
		if first || old[p] || now.Sub(since) >= strayTime {
			e.st.Ignored = append(e.st.Ignored, p)
		} else {
			e.strays[p] = since
		}
	}
	if len(e.strays) == 0 {
		return
	}
	recent := func(p string) bool { return now.Sub(e.disk.files[p].since) < strayTime }
	// What went may be a new file, which the server does not have yet. It may have been
	// one of the old ones itself, however long ago that went.
	further := slices.ContainsFunc(sortedKeys(e.disk.files), func(p string) bool {
		v, known := e.disk.version(p)
		f := e.st.Files[p]
		return known && v == "" && (f == nil || f.Base == "") && recent(p)
	})
	for p, f := range e.st.Files {
		v, known := e.disk.version(p)
		if !known || v != "" || f.Base == "" || f.Large || f.absent() || f.Gone || arrived[f.Base] ||
			f.Conflict != nil && f.Conflict.Mine == "" || !further && (f.deleted() || !recent(p)) {
			continue
		}
		to := sortedKeys(e.strays)
		if i := slices.IndexFunc(to, func(s string) bool { return path.Ext(s) == path.Ext(p) }); i > 0 {
			to = to[i:]
		}
		f.Lost, f.Stray = true, to[0]
	}
}

// changes compares the folder, as last scanned, with the state.
func (e *Engine) changes() *changeSet { return e.compare(false) }

// compare is changes. With level set, changeSet.send has only what is a change of the
// server's present version; else also what a pull has to merge first.
func (e *Engine) compare(level bool) *changeSet {
	c := &changeSet{why: map[string]string{}, clash: map[string]bool{}}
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
		case f.Large && known:
			continue // checkFolder has made a conflict of a file in its place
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
			why := "it disappeared together with many others"
			if f.Stray != "" {
				why = "it may have moved to " + f.Stray + ", which a .gitignore keeps from the server"
			}
			wait(p, v, why)
			c.missing = append(c.missing, p)
			continue
		case f.Drop != nil:
			// Saved again after it was given up; the pull that comes before a
			// send sorts it out.
			wait(p, v, "")
			if !level {
				c.send = append(c.send, change{path: p, version: v, base: f.Base})
			}
			continue
		case f.clean(v) && !f.Unsure, f.Conflict != nil && f.Conflict.Theirs == v:
			continue // or both sides are the same by now, which the next pull sees
		case f.Conflict != nil:
			wait(p, v, f.Conflict.Why)
			continue
		case v != "" && f.Base == "" && e.disk.ignore.ignored(p):
			c.ignored = append(c.ignored, p)
			continue
		}
		if (level || f.clean(v)) && f.Unsure {
			wait(p, v, whyUnsure)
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
			if e.blocked[p] == "" && !e.cfg.Busy(p) && !level {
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
	// Each may take away what the other counted on: a removal that waits for its file's
	// new place, a write that needs the room of a removal.
	for before := -1; before != len(c.send); {
		before = len(c.send)
		e.untangle(c)
		e.holdMoves(c)
	}
	e.untangle(c)
	slices.Sort(c.waiting)
	slices.Sort(c.marks)
	return c
}

// holdMoves keeps back the removal of a file that moved to where it cannot be sent
// now (a conflict, say), and what replaces it in its old place: the server would have
// it nowhere. A file may have been edited since it moved, and then nothing tells where
// it came from: so no removal goes out while some other file waits for its turn, for an
// answer, for a file or folder of its name to go, or to be readable (one that never can be
// sent, being too large, would hold them for good).
//
// Where a .gitignore keeps the new place from the server for good, the person is asked
// whether the file is to go (Status.Missing).
func (e *Engine) holdMoves(c *changeSet) {
	sent, held, ignored := map[string]bool{}, map[string]string{}, map[string]string{}
	for _, ch := range c.send {
		sent[ch.path] = true
	}
	other := "" // that waits
	for _, p := range sortedKeys(e.disk.unread) {
		if !e.disk.ignore.ignored(p) {
			other = p // or one that took the place of an old one, or a folder with some in it
		}
	}
	for _, p := range c.waiting {
		v, known := e.disk.version(p)
		if known && v == "" || sent[p] {
			continue
		}
		held[v] = p
		never := !c.clash[p] && slices.ContainsFunc(c.unsendable, func(n FileNote) bool { return n.Path == p })
		if !never {
			other = p
		}
	}
	delete(held, "")
	for _, p := range c.ignored {
		if v, _ := e.disk.version(p); v != "" {
			ignored[v] = p
		}
	}
	c.send = slices.DeleteFunc(c.send, func(ch change) bool {
		if to := held[ch.base]; to != "" {
			c.why[ch.path] = "it moved to " + to + ", which has to be sent first"
			return true
		}
		if ch.version == "" && other != "" {
			c.why[ch.path] = "it may have moved to " + other + ", which has to be sent first"
			return true
		}
		to := ignored[ch.base]
		if f := e.st.Files[ch.path]; to == "" || ch.version != "" || f != nil && f.Gone {
			return false
		}
		c.why[ch.path] = "it moved to " + to + ", which a .gitignore keeps from the server"
		c.missing = append(c.missing, ch.path)
		return true
	})
	slices.Sort(c.missing)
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
// after any of them. First go .gitignore files (the server refuses what the old one
// excludes) and writes, then removals that make room for a write, then those writes, and
// the other removals last. So a file that moved is there twice for a moment and never
// missing, unless it made the room for itself.
func (e *Engine) untangle(c *changeSet) {
	removed := map[string]bool{}
	for _, ch := range c.send {
		if ch.version == "" {
			removed[ch.path] = true
		}
	}
	// A file of the server that is gone here will go there too, once its turn comes.
	leaves := func(p string) bool {
		v, known := e.disk.version(p)
		f := e.st.Files[p]
		return known && v == "" && f != nil && !f.Large && !f.absent() && f.Conflict == nil && f.Base == e.server[p].Version
	}
	serverFolders, forNow := map[string]bool{}, map[string]bool{}
	for p := range e.server {
		if !removed[p] {
			in := serverFolders
			if leaves(p) {
				in = forNow
			}
			eachFolder(p, func(d string) { in[d] = true })
		}
	}
	c.send = slices.DeleteFunc(c.send, func(ch change) bool {
		if ch.version == "" || ch.base != "" {
			return false
		}
		why, waits := "", forNow[ch.path]
		if serverFolders[ch.path] {
			why = "the server has a folder of this name"
		}
		eachFolder(ch.path, func(d string) {
			switch {
			case e.server[d].Version == "" || removed[d]:
			case leaves(d):
				waits = true
			default:
				why = "the server has a file where its folder is"
			}
		})
		switch {
		case why != "":
			c.why[ch.path], c.clash[ch.path] = why, true
			c.unsendable = append(c.unsendable, FileNote{ch.path, why})
		case waits:
			c.why[ch.path] = "what was in its place has to be removed on the server first"
		}
		return why != "" || waits
	})
	makes, needs := rooms(c.send)
	rank := func(ch change) int {
		n := 0
		switch {
		case ch.version == "" && !makes(ch):
			return 6
		case ch.version == "":
			return 3
		case needs(ch):
			n = 3
		}
		if isIgnoreFile(ch.path) {
			return n + 1
		}
		return n + 2
	}
	slices.SortStableFunc(c.send, func(a, b change) int {
		return cmp.Or(cmp.Compare(rank(a), rank(b)), cmp.Compare(a.path, b.path))
	})
}

// rooms tells which removals of send make room for a write of it, a file for a folder or the
// other way round, and which writes need that.
func rooms(send []change) (makes, needs func(change) bool) {
	at := map[bool]map[string]bool{true: {}, false: {}}     // the paths of removals, and of writes
	within := map[bool]map[string]bool{true: {}, false: {}} // the folders above them
	for _, ch := range send {
		at[ch.version == ""][ch.path] = true
		eachFolder(ch.path, func(d string) { within[ch.version == ""][d] = true })
	}
	meets := func(ch change, removal bool) bool {
		yes := within[removal][ch.path]
		eachFolder(ch.path, func(d string) { yes = yes || at[removal][d] })
		return yes
	}
	return func(ch change) bool { return ch.version == "" && meets(ch, false) },
		func(ch change) bool { return ch.version != "" && meets(ch, true) }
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

// firstPart is as much of send as one commit of at most most files takes, in send's
// order. What belongs together (units) is not divided, unless it alone is too much for a
// commit. While a file has to wait for a later one, files are removed only to make
// room: any of them may be the old place of that one, edited since it moved, and the
// commit that brings it may be long in coming.
func firstPart(send []change, limit int64, most int) []change {
	part := cutPart(send, limit, most)
	later := func(c change) bool { return c.version != "" && !slices.Contains(part, c) }
	if !slices.ContainsFunc(part, func(c change) bool { return c.version == "" }) || !slices.ContainsFunc(send, later) {
		return part
	}
	makes, _ := rooms(send)
	return cutPart(slices.DeleteFunc(slices.Clone(send), func(c change) bool {
		return c.version == "" && !makes(c)
	}), limit, most)
}

func cutPart(send []change, limit int64, most int) []change {
	const rest = 2000 // the rest of the message
	size, files := int64(rest), 0
	fits := func(unit []int) bool {
		add := int64(0)
		for _, i := range unit {
			add += wireSize(send[i])
		}
		if files+len(unit) > most || size+add > limit {
			return false
		}
		size, files = size+add, files+len(unit)
		return true
	}
	taken := map[int]bool{}
	all := units(send)
	for _, unit := range all {
		if !fits(unit) {
			break
		}
		for _, i := range unit {
			taken[i] = true
		}
	}
	if len(taken) == 0 {
		for _, i := range all[0] {
			ok := fits([]int{i})
			if ok || len(taken) == 0 {
				taken[i] = true
			}
			if !ok {
				break
			}
		}
	}
	var part []change
	for i, c := range send {
		if taken[i] {
			part = append(part, c)
		}
	}
	return part
}

// modelsFolder is the folder that a page has its models in, beside itself.
const modelsFolder = "models"

// units groups send by what the draft should have together, as indices in order.
// One save of a page writes files of the page's folder and of the models folder in
// it. Which page a model is for is not known here, so all of the folder is a unit.
// So are both places of a file that moved, also when its old one is taken, and a removal
// with what needs its room.
//
// The units come in the order in which a commit each leaves the draft usable: those
// with a .gitignore first, those that remove files last, else by their first change.
func units(send []change) [][]int {
	unit := make([]int, len(send)) // the index of another member, a root names itself
	root := func(i int) int {
		for unit[i] != i {
			unit[i] = unit[unit[i]]
			i = unit[i]
		}
		return i
	}
	join := func(i, j int) {
		if i, j = root(i), root(j); i != j {
			unit[max(i, j)] = min(i, j)
		}
	}
	folders := map[string]int{}
	written, writes, removals := map[string]int{}, map[string]int{}, map[string]int{} // by version, by path twice
	for i, c := range send {
		unit[i] = i
		dir := path.Dir(c.path)
		if path.Base(dir) == modelsFolder {
			dir = path.Dir(dir)
		}
		if j, ok := folders[dir]; ok {
			join(i, j)
		}
		folders[dir] = i
		if c.version != "" {
			written[c.version], writes[c.path] = i, i
		} else {
			removals[c.path] = i
		}
	}
	for i, c := range send {
		if j, ok := written[c.base]; ok {
			join(i, j)
		}
		inTheWay := removals // a file where c's folder comes
		if c.version == "" {
			inTheWay = writes // the other way round
		}
		eachFolder(c.path, func(d string) {
			if j, ok := inTheWay[d]; ok {
				join(i, j)
			}
		})
	}
	first := map[int]int{} // by root, the place in out
	var out [][]int
	for i := range send {
		r := root(i)
		if _, ok := first[r]; !ok {
			first[r] = len(out)
			out = append(out, nil)
		}
		out[first[r]] = append(out[first[r]], i)
	}
	slices.SortStableFunc(out, func(a, b []int) int {
		rank := func(unit []int) int {
			if slices.ContainsFunc(unit, func(i int) bool { return isIgnoreFile(send[i].path) }) {
				return 0
			}
			if slices.ContainsFunc(unit, func(i int) bool { return send[i].version == "" }) {
				return 2
			}
			return 1
		}
		return cmp.Compare(rank(a), rank(b))
	})
	return out
}
