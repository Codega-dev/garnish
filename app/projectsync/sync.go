package projectsync

import (
	"context"
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
)

// Pull fetches what others changed and merges it into the folder. It blocks.
// Local changes stay local; Run or Flush sends them.
//
// **On error:** the Remote's or the disk's; what was fetched so far stays and
// the rest comes with the next call.
func (e *Engine) Pull(ctx context.Context) error {
	return e.do(ctx, PhaseFetching, func(ctx context.Context) error {
		if err := e.scan(); err != nil {
			return err
		}
		return e.pull(ctx, false)
	})
}

// Flush sends every change now and returns nil when the server has all of them: a listing
// of the draft from after the last change has shown so. It blocks.
//
// When it finds the draft gone it says so once and holds the changes; the next
// Flush makes a new draft of them.
//
// **On error:** the Remote's, or an *UnsentError with what is left and why.
func (e *Engine) Flush(ctx context.Context) error {
	return e.do(ctx, PhaseSending, func(ctx context.Context) error {
		if err := e.flush(ctx); err != nil {
			return err
		}
		return e.prove(ctx)
	})
}

// FlushUnlessHeld is Flush for whoever sends without having been told to by the person, as
// when they leave. Changes that are held (Status.Held) stay here: whether they go into a new
// draft is up to the person. It blocks.
//
// It goes by the files as they are now. The last Status may be from before the hold, or from
// a moment in which a file was another one.
//
// **On error:** Flush's; *UnsentError when the changes are held.
func (e *Engine) FlushUnlessHeld(ctx context.Context) error {
	return e.do(ctx, PhaseSending, func(ctx context.Context) error {
		if err := e.settle(ctx); err != nil {
			return err
		}
		if e.holds(e.changes()) {
			if err := e.unsent(); err != nil {
				return err
			}
			return e.held() // nobody has looked yet at what it is about
		}
		if err := e.flush(ctx); err != nil {
			return err
		}
		return e.prove(ctx)
	})
}

// flush is Flush without the listing.
func (e *Engine) flush(ctx context.Context) error {
	if err := e.settle(ctx); err != nil {
		return err
	}
	e.st.Hold = ""
	e.refused = map[string]string{}
	if len(e.st.Sends) > 0 {
		e.st.Listed = "" // one may have arrived since
	}
	if err := e.deliver(ctx); err != nil {
		return err
	}
	return e.unsent()
}

// listing is a List of the whole scope at one commit.
type listing struct {
	head  string
	files map[string]ListedFile
}

// list lists the scope in draft. With skip set, it answers nil when the draft is
// at that commit.
func (e *Engine) list(ctx context.Context, draft, skip string) (*listing, error) {
	prefixes := e.disk.scope.prefixes()
	for try := 0; ; try++ {
		if try == 3 {
			prefixes = []string{""} // the draft moves faster than several calls
		}
		out := &listing{files: map[string]ListedFile{}}
		level := true
		for i, prefix := range prefixes {
			l, err := e.cfg.Remote.List(ctx, draft, prefix)
			if err != nil {
				return nil, err
			}
			if i == 0 {
				if skip != "" && l.Head == skip {
					return nil, nil
				}
				out.head = l.Head
			}
			if l.Head != out.head {
				level = false
				break
			}
			for _, f := range l.Files {
				if e.disk.scope.has(f.Path) {
					out.files[f.Path] = f
				}
			}
		}
		if level {
			return out, nil
		}
	}
}

// pull makes the folder level with the draft. full lists even when the draft
// has not moved. So does a pull when something is unknown or not proven.
func (e *Engine) pull(ctx context.Context, full bool) error {
	if err := e.findNewDraft(ctx); err != nil {
		return err
	}
	skip := e.st.Head
	if full || e.server == nil || !e.proven() || e.owes() > 0 {
		skip = ""
	}
	var l *listing
	for try := 0; ; try++ {
		var err error
		l, err = e.list(ctx, e.st.Draft, skip)
		if err == nil && l != nil {
			err = e.learnSends(ctx, e.st.Draft, l.head)
		}
		if errors.Is(err, ErrDraftGone) {
			return e.draftGone(ctx, err)
		}
		if errors.Is(err, errMovedOn) {
			if try < 5 {
				continue
			}
			return &RemoteError{Op: "git.log", Kind: ErrOffline, Message: "the draft changes all the time"}
		}
		if err != nil || l == nil {
			return err
		}
		break
	}
	drafted := map[string]mainFile{}
	if e.st.Draft != "" {
		cs, err := e.cfg.Remote.Changes(ctx, e.st.Draft)
		if errors.Is(err, ErrDraftGone) {
			return e.draftGone(ctx, err)
		}
		if err != nil {
			return err
		}
		for _, c := range cs {
			drafted[c.Path] = mainFile{Old: c.Old, New: c.New}
		}
		if at := l.head; len(cs) > 0 {
			if e.st.At == "" {
				// Were the changes there at l already? A draft without any is at a
				// commit of the main version.
				again, err := e.cfg.Remote.List(ctx, e.st.Draft, "go.")
				if err != nil && !errors.Is(err, ErrDraftGone) {
					return err
				}
				if again.Head != l.head {
					at = ""
				}
			}
			e.st.At = at
		}
	}
	// The calls took their time; what was saved meanwhile is a change.
	if err := e.scan(); err != nil {
		return err
	}
	err := e.reconcile(ctx, l)
	e.learnMain(drafted)
	return err
}

// learnMain takes over what the draft changed, for the files that are here in the
// version it speaks of. The draft may have merged the main version meanwhile; for
// a file that did not get here yet, that newer main version is not where the
// local file comes from.
func (e *Engine) learnMain(drafted map[string]mainFile) {
	for p := range e.st.Main {
		if _, ok := drafted[p]; !ok && e.level(p, e.server[p].Version) {
			delete(e.st.Main, p)
		}
	}
	for p, m := range drafted {
		if _, known := e.st.Main[p]; !known || e.level(p, m.New) {
			e.st.Main[p] = m
		}
	}
}

// level reports whether the local file comes from version v. Files outside the
// project have no local side to be behind.
func (e *Engine) level(p, v string) bool {
	if !e.disk.scope.has(p) {
		return true
	}
	f := e.st.Files[p]
	return f == nil && v == "" || f != nil && f.Base == v
}

// findNewDraft settles whether a draft whose creation was never answered exists,
// and goes on in it if so. It may be gone again already: published, then the main version
// has the send. If it was not, and nothing tells that there was a draft at all, the changes are
// sent again: they are this folder's alone, and go into a draft of their own once more. Else
// they are held as in draftGone, and Status says with ErrMaybeSent that nobody can tell.
func (e *Engine) findNewDraft(ctx context.Context) error {
	if e.st.Draft != "" || e.st.NewDraft == "" {
		return nil
	}
	_, err := e.cfg.Remote.List(ctx, e.st.NewDraft, "go.")
	if errors.Is(err, ErrDraftGone) {
		return e.newDraftGone(ctx)
	}
	if err != nil {
		return err
	}
	sends := e.st.Sends
	e.follow(e.st.NewDraft)
	e.st.Sends = sends
	return e.save()
}

func (e *Engine) newDraftGone(ctx context.Context) error {
	sends := e.st.Sends
	if len(sends) == 0 {
		return nil
	}
	found, err := e.landings(ctx, "", sends)
	if err != nil {
		return err
	}
	if slices.Contains(found, landedUnknown) {
		main, err := e.cfg.Remote.List(ctx, "", "go.")
		if err != nil {
			return err
		}
		for i, s := range sends {
			if found[i] == landedUnknown && s.Head == main.Head && !s.tells() {
				found[i] = landedGone // nothing was published since
			}
		}
	}
	maybe := map[string][]string{}
	for i, l := range found {
		switch l {
		case landedYes:
			e.follow("")
			e.learnSend(sends[i], l)
			if err := e.save(); err != nil {
				return err
			}
			return e.pull(ctx, true) // what became of it since
		case landedUnknown:
			for p, f := range sends[i].Files {
				maybe[p] = append(maybe[p], f.Version)
			}
		case landedNot, landedGone:
			sends[i].Absent = true
		}
	}
	if len(maybe) == 0 {
		return e.save() // the name stays: the request may still arrive
	}
	e.follow("")
	e.st.Hold, e.st.Maybe = holdAll, maybe
	return e.save()
}

// follow makes draft the one the folder goes by. The files stay as they are
// until the next pull; their bases tell what is a change. The Removals stay: whoever gives
// them up says so.
func (e *Engine) follow(draft string) {
	e.st.Draft, e.st.NewDraft, e.st.Head, e.st.Listed, e.st.At, e.st.Hold = draft, "", "", "", "", ""
	e.st.Main, e.st.MainConflicts = map[string]mainFile{}, map[string]*mainConflict{}
	e.st.Sends, e.st.Maybe = nil, nil
	e.server, e.seen = nil, ""
}

// draftGone goes on without a draft that was published or discarded elsewhere.
// What the draft had changed counts as changed here, against the main version it
// came from, unless the main version has it: nothing is dropped because somebody
// else dropped it.
//
// It was published if the main version has all of the draft as it was seen last, or
// contains its commit. An older server cannot say the latter. Then the draft may as
// well have been discarded, while somebody else published some of the same changes:
// each change that the main version lacks is merged into it once more, or becomes a
// conflict.
//
// **Ensures:** with nil the folder follows the main version. If it is not known that
// the draft was published and nothing here was unsent, its changes are held
// (state.Hold), so that not every open window brings a discarded draft back by
// itself.
func (e *Engine) draftGone(ctx context.Context, cause error) error {
	ds, err := e.cfg.Remote.Drafts(ctx)
	if err != nil {
		return err
	}
	for _, d := range ds {
		if d.ID == e.st.Draft {
			return cause // it is there; the server is in some trouble
		}
	}
	// Paths outside the scope matter for telling a published draft.
	all, err := e.cfg.Remote.List(ctx, "", "")
	if err != nil {
		return err
	}
	main := map[string]string{}
	for _, f := range all.Files {
		main[f.Path] = f.Version
	}
	published := true
	whole := true // all of the draft had got here
	for p, m := range e.st.Main {
		f := e.st.Files[p]
		lost := f != nil && (f.Drop != nil || f.Lost) // it was here, and is not any more
		whole = whole && e.level(p, m.New) && !lost
		published = published && main[p] == m.New
	}
	if !published && e.st.At != "" {
		published, err = e.cfg.Remote.Contains(ctx, e.st.At)
		if err != nil && !errors.Is(err, ErrTooOld) && !errors.Is(err, ErrDenied) && !errors.Is(err, ErrRefused) {
			return err // ask again another time
		}
		if err != nil {
			// The log of an older server still proves that it was published, not that it was not.
			log, err := e.cfg.Remote.Log(ctx, "", ".", logLimit)
			if err != nil && !errors.Is(err, ErrTooOld) && !errors.Is(err, ErrDenied) && !errors.Is(err, ErrRefused) {
				return err
			}
			published = slices.ContainsFunc(log, func(c LoggedCommit) bool { return c.ID == e.st.At })
		}
	}
	// What was sent last and not answered may be in it as well.
	sends := e.st.Sends
	var found []landing
	if len(sends) > 0 {
		if found, err = e.landings(ctx, "", sends); err != nil {
			return err
		}
		again, err := e.cfg.Remote.List(ctx, "", "go.")
		if err != nil {
			return err
		}
		if again.Head != all.Head {
			return e.draftGone(ctx, cause) // the answers are about another commit
		}
	}
	published = published || slices.Contains(found, landedYes)
	var maybe []*send
	for i, s := range sends {
		if (found[i] == landedUnknown || found[i] == landedGone) && !published {
			maybe = append(maybe, s) // it may have been discarded with the draft
		} else {
			e.learnSend(s, found[i])
		}
	}
	unsent := e.changes().fresh(e, maybe)
	for p, m := range e.st.Main {
		if published || main[p] == m.New {
			continue // the file goes on from the draft's version
		}
		if !e.disk.scope.has(p) || unsafePath(p) != "" || neverSyncedPath(p) {
			continue
		}
		f := e.fileOf(p)
		if f.Base == main[p] || f.Large {
			continue
		}
		if f.Base != m.New && f.Base == m.Old {
			continue // the draft's file never got here
		}
		if f.Base != m.New {
			m.Old = "" // where the local file comes from is not known: both added it
		}
		if v, known := e.disk.version(p); known && v == "" && !f.absent() && f.Base != "" && m.Old == "" {
			// Deleted here. Should the main version have a file of this name, the person is asked.
			*f = fileState{Base: f.Base, Gone: true}
			continue
		}
		if m.New == "" && !whole {
			// The file may have moved, and to where never got here: it comes back.
			none := ""
			*f = fileState{Base: m.Old, Drop: &none}
			continue
		}
		*f = fileState{Base: m.Old, Gone: m.New == "", Drop: f.Drop, Lost: f.Lost}
	}
	for p := range e.st.Removals {
		if e.disk.scope.has(p) {
			e.removeHere(p, e.st.Removals[p])
			delete(e.st.Removals, p)
		} else if !published {
			delete(e.st.Removals, p) // with all that the draft did there
		}
	}
	e.follow("")
	if !published && !unsent {
		e.st.Hold = holdAll
	}
	if err := e.save(); err != nil {
		return err
	}
	l := &listing{head: all.Head, files: map[string]ListedFile{}}
	for _, f := range all.Files {
		if e.disk.scope.has(f.Path) {
			l.files[f.Path] = f
		}
	}
	return e.reconcile(ctx, l)
}

// holdAll is state.Hold until the changes that are held are known.
const holdAll = "*"

// step is one file to write (or remove), and what holds once that is done.
type step struct {
	path   string
	expect string // the local version that may be replaced
	data   []byte
	remove bool
	then   fileState
}

// reconcile brings the folder level with l. For each file it compares the
// version here, the server's, and the base both come from:
//
//   - the server's is the base: nothing to fetch; a local change waits to be sent;
//   - the local one is the base: the server's takes its place;
//   - both are the same: that is the new base;
//   - all differ: they are merged, or it is a conflict.
//
// **Ensures:** a local version is only replaced if it was the base, was merged
// into what replaces it, or was given up by the person (Drop). Head is l's when
// every file is level, or in a conflict that knows l's version.
func (e *Engine) reconcile(ctx context.Context, l *listing) error {
	e.filter(l)
	e.server, e.seen, e.blocked = l.files, l.head, map[string]string{}
	e.st.Head = "" // until all of l is here
	level := true
	var removes []step
	var merges []string
	fetch := map[string][]string{} // paths by the version they need
	expect := map[string]string{}
	take := func(p, v string, s ListedFile) {
		if s.Version == "" {
			removes = append(removes, step{path: p, expect: v, remove: true})
		} else if s.Size > e.cfg.MaxFile {
			removes = append(removes, step{path: p, expect: v, remove: true, then: fileState{Base: s.Version, Large: true}})
		} else {
			fetch[s.Version] = append(fetch[s.Version], p)
			expect[p] = v
		}
	}
	for _, p := range e.paths(l.files) {
		s := l.files[p]
		v, known := e.disk.version(p)
		if !known {
			base := ""
			if f := e.st.Files[p]; f != nil {
				base = f.Base
			}
			if base != s.Version {
				level = false
				if why := e.disk.oddity(p); why != "" {
					e.blocked[p] = why
				}
			}
			continue
		}
		f := e.fileOf(p)
		if f.Large {
			if v == "" && s.Version != "" && (s.Version == f.Base || s.Size > e.cfg.MaxFile) {
				*f = fileState{Base: s.Version, Large: true}
				continue
			}
			// It fits now, or somebody made a file here without having seen that
			// one: both added it.
			*f = fileState{}
		}
		if f.Lost && v == "" {
			if s.Version == "" {
				*f = fileState{}
			}
			level = level && f.Base == s.Version
			continue // the person is asked, whatever the server has
		}
		if back, ok := e.st.Removals[p]; ok {
			if v == "" && f.Base == "" && s.Version == back {
				continue // the merge brought it back, and it goes again
			}
			if v == "" && f.Base == "" && s.Version != "" {
				e.removeHere(p, back) // others changed it since: the person is asked
				f = e.st.Files[p]
			}
			delete(e.st.Removals, p)
		}
		if f.Drop != nil {
			if *f.Drop == v && v != s.Version {
				take(p, v, s)
				continue
			}
			if *f.Drop == "" {
				e.anew(p) // by somebody who has not seen the server's
				f = e.st.Files[p]
			}
			f.Drop = nil
		}
		if f.Conflict == nil && slices.Contains(f.Sent, s.Version) && s.Version != f.Base {
			// Sent from here, though the answer was lost: the local file goes on
			// from it.
			*f = fileState{Base: s.Version, Gone: f.Gone}
		}
		switch {
		case v == s.Version:
			*f = fileState{Base: s.Version}
		case f.Unsure: // also when the file is what it was before: that may have undone it
			f.Conflict = &conflict{Mine: v, Theirs: s.Version, Why: whyUnsure}
		case s.Version == f.Base:
			f.Conflict, f.Unsure = nil, false
		case f.clean(v):
			take(p, v, s)
		case f.Conflict != nil && f.Conflict.Mine == v && f.Conflict.Theirs == s.Version:
		case v == "":
			f.Conflict = &conflict{Mine: v, Theirs: s.Version, Why: whyDeleted}
		case s.Version == "":
			f.Conflict = &conflict{Mine: v, Theirs: s.Version, Why: whyDeletedOut}
		case s.Size > e.cfg.MaxFile:
			f.Conflict = &conflict{Mine: v, Theirs: s.Version, Why: whyLarge}
		case f.Base == "":
			f.Conflict = &conflict{Mine: v, Theirs: s.Version, Why: whyBothAdded}
		default:
			merges = append(merges, p)
		}
	}
	e.toLoad, e.loaded = len(expect), 0
	defer func() { e.toLoad, e.loaded = 0, 0 }()

	// Removals first: what comes may need the place.
	ok, err := e.apply(removes)
	level = level && ok
	if err != nil {
		return err
	}
	err = readAll(ctx, e.cfg.Remote, sortedKeys(fetch), func(c Contents) error {
		var steps []step
		for _, v := range sortedKeys(c.Files) {
			for _, p := range fetch[v] {
				steps = append(steps, step{path: p, expect: expect[p], data: c.Files[v], then: fileState{Base: v}})
			}
		}
		for _, v := range c.TooLarge {
			for _, p := range fetch[v] {
				steps = append(steps, step{path: p, expect: expect[p], remove: true, then: fileState{Base: v, Large: true}})
			}
		}
		for _, v := range c.Unknown {
			for _, p := range fetch[v] {
				e.blocked[p], level = "the server cannot find its content", false
			}
		}
		ok, err := e.apply(steps)
		level = level && ok
		e.loaded += len(steps)
		if e.toLoad > len(steps) {
			e.tell(e.pub.last().Phase)
		}
		return err
	})
	if err != nil {
		return err
	}
	ok, err = e.mergeFiles(ctx, merges)
	if err != nil {
		return err
	}
	if level && ok {
		e.st.Head, e.st.Listed = l.head, l.head
	}
	e.st.Loaded = true
	if e.st.Hold == holdAll {
		e.st.Hold = e.changes().fingerprint()
	}
	return e.save()
}

// filter takes out of l what this machine does not get, and notes why.
func (e *Engine) filter(l *listing) {
	e.skipped = nil
	paths := sortedKeys(l.files)
	clash := caseClashes(paths)
	if len(clash) > 0 && !e.disk.foldsCase() {
		clash = nil
	}
	for _, p := range paths {
		why := unsafePath(p)
		if why == "" && clash[p] {
			why = "this disk takes its name for that of another file"
		}
		if why == "" && !neverSyncedPath(p) {
			continue
		}
		delete(l.files, p)
		if why != "" {
			e.skipped = append(e.skipped, FileNote{p, why})
		}
	}
}

// apply writes steps to the folder. The state first says what is about to
// happen, so a crash in between is understood at the next Open.
//
// **Ensures:** false when a file could not be replaced: the app holds edits for
// it, it changed meanwhile, or something is in its place.
// **On error:** the disk's, after everything else was tried.
func (e *Engine) apply(steps []step) (bool, error) {
	if len(steps) == 0 {
		return true, nil
	}
	all := true
	for _, s := range steps {
		if !s.remove || s.expect != "" {
			next := &nextState{Base: s.then.Base}
			if !s.remove {
				next.Local = Version(s.data)
			}
			if !s.then.Large { // a crash before that: it is simply fetched again
				e.fileOf(s.path).Next = next
			}
		}
	}
	if err := e.save(); err != nil {
		for _, s := range steps {
			e.fileOf(s.path).Next = nil
		}
		return false, err
	}
	var failed error
	var changed []FileChange
	for _, s := range steps {
		f := e.fileOf(s.path)
		f.Next = nil
		if e.cfg.Busy(s.path) {
			all = false
			continue
		}
		done, err := e.disk.replace(s.path, s.expect, s.data, s.remove)
		switch {
		case err != nil:
			all = false
			e.blocked[s.path] = err.Error()
			if !errors.Is(err, errInTheWay) && failed == nil {
				failed = fmt.Errorf("projectsync: %s: %w", s.path, err)
			}
		case !done:
			all = false
		default:
			*f = s.then
			e.replaced(s.path)
			if !s.remove || s.expect != "" {
				changed = append(changed, FileChange{Path: s.path, Removed: s.remove})
			}
		}
	}
	err := e.save()
	e.change(changed)
	if failed != nil {
		err = failed
	}
	return all, err
}

// mergeFiles merges the server's version into each of paths, or makes it a
// conflict.
//
// **Ensures:** false when a file could not be written now.
func (e *Engine) mergeFiles(ctx context.Context, paths []string) (bool, error) {
	need := map[string]bool{}
	level := true
	paths = slices.DeleteFunc(slices.Clone(paths), func(p string) bool {
		busy := e.cfg.Busy(p) // its next save is merged
		level = level && !busy
		if !busy {
			need[e.st.Files[p].Base], need[e.server[p].Version] = true, true
		}
		return busy
	})
	content := map[string][]byte{}
	err := readAll(ctx, e.cfg.Remote, sortedKeys(need), func(c Contents) error {
		for v, b := range c.Files {
			content[v] = b
		}
		return nil
	})
	if err != nil {
		return false, err
	}
	var steps []step
	for _, p := range paths {
		f := e.st.Files[p]
		theirs := e.server[p].Version
		v, _ := e.disk.version(p)
		mine, same := e.disk.read(p, v)
		if !same {
			level = false // saved again just now
			continue
		}
		baseText, haveBase := content[f.Base]
		theirText, haveTheirs := content[theirs]
		var merged []byte
		why := whyNoBase
		switch {
		case !haveTheirs:
			why = whyLarge
		case haveBase:
			merged, why = Merge(p, baseText, mine, theirText)
		}
		switch {
		case why != "":
			f.Conflict = &conflict{Mine: v, Theirs: theirs, Why: why}
		case Version(merged) == v:
			*f = fileState{Base: theirs} // theirs is in it already; still to be sent
		default:
			steps = append(steps, step{path: p, expect: v, data: merged, then: fileState{Base: theirs}})
		}
	}
	ok, err := e.apply(steps)
	return level && ok, err
}

// sendAll sends what can be sent, in as many commits as it takes, merging
// first what others changed.
//
// **Requires:** the folder was scanned just now.
// **On error:** the Remote's or the disk's; what was not sent stays a change.
func (e *Engine) sendAll(ctx context.Context) error {
	if err := e.findNewDraft(ctx); err != nil {
		return err
	}
	refused := 0 // commits in a row that came too late
	raced := 0   // pulls that met with a save
	torn := 0    // commits that did
	for round := 0; round < 1000; round++ {
		if len(e.rewritten()) > 0 {
			e.st.Head = "" // the server's files were not looked at
		}
		c := e.changes()
		if len(c.send) == 0 {
			break
		}
		if e.holds(c) {
			return nil
		}
		e.st.Hold = ""
		if e.st.Head == "" || e.server == nil {
			if err := e.pull(ctx, true); err != nil {
				return err
			}
			if c = e.changes(); e.st.Hold != "" {
				return nil
			}
			if raced < 3 && slices.ContainsFunc(c.send, func(ch change) bool { return e.server[ch.path].Version != ch.base }) {
				raced++
				continue
			}
		}
		// What a pull could not bring level is not sent, nor what depends on it.
		if c = e.compare(true); len(c.send) == 0 {
			break
		}
		status, err := e.sendPart(ctx, firstPart(c.send, e.partSize, e.partFiles), len(c.send), refused < 3, torn < 5)
		if errors.Is(err, ErrDraftGone) {
			err = e.draftGone(ctx, err)
		}
		if err != nil {
			return err
		}
		if status == tornSave {
			torn++
			if err := e.settle(ctx); err != nil {
				return err
			}
			continue
		}
		if refused++; status == Committed {
			refused = 0
		}
		if refused > 0 {
			if refused == 10 {
				return &RemoteError{Op: "git.commit", Kind: ErrOffline, Message: "others change the same files all the time"}
			}
			if err := e.pull(ctx, true); err != nil {
				return err
			}
		}
		if err := e.settle(ctx); err != nil {
			return err
		}
	}
	if e.st.Head == "" && (e.st.Draft != "" || e.lacks()) {
		return e.pull(ctx, true)
	}
	return nil
}

// lacks reports whether files are to be loaded again.
func (e *Engine) lacks() bool {
	for _, f := range e.st.Files {
		if f.Drop != nil {
			return true
		}
	}
	return false
}

// sendPart sends one commit. of is how many files wait in all. exact demands
// that the draft is where this folder knows it, so that afterwards the folder is
// level with the new commit; without it only the files' bases are checked, which
// always gets through in the end. By then no send without an answer is open: the pull after
// each commit that came too late has settled them.
//
// whole demands that every file still is as it was scanned: else a save came in
// between, and what goes out would be half of it.
//
// **Ensures:** the state names what is sent, and a new draft's name, before the
// request goes out, so a lost answer is recognised (findNewDraft, reconcile).
// It answers Committed, Stale, Moved, or tornSave when whole was not to be had and
// nothing was sent.
func (e *Engine) sendPart(ctx context.Context, part []change, of int, exact, whole bool) (string, error) {
	if len(e.st.Sends) > 0 && e.st.Draft != "" && exact {
		// Did one of them get through after all?
		l, err := e.cfg.Remote.List(ctx, e.st.Draft, "go.")
		if err != nil {
			return "", err
		}
		if l.Head != e.seen {
			return Stale, nil
		}
	}
	req := CommitRequest{}
	sent := e.readPart(&req, part)
	if len(sent) < len(part) {
		if whole {
			return tornSave, nil
		}
		sent = e.writesOnly(&req, sent)
	}
	if len(sent) == 0 {
		return Committed, nil
	}
	s := &send{Head: e.seen, Files: map[string]sentFile{}}
	if e.address(&req, s); e.st.Draft != "" && exact {
		req.ExpectHead = e.seen // Head, unless some file is behind
	}
	for _, c := range sent {
		f := e.fileOf(c.path)
		if !slices.Contains(f.Sent, c.version) {
			f.Sent = append(f.Sent[max(0, len(f.Sent)-20):], c.version)
		}
		s.Files[c.path] = sentFile{Base: c.base, Version: c.version, Old: c.version != "" && e.lists(c.version)}
	}
	var err error
	if req.Message, err = e.asked(ctx, s, message(sent, of)); err != nil {
		return "", err
	}
	ans, err := e.cfg.Remote.Commit(ctx, req)
	e.answered(s, ans, err)
	if errors.Is(err, ErrRefused) {
		// Perhaps because of what somebody did since: a file where a folder is needed, say.
		l, lerr := e.cfg.Remote.List(ctx, e.st.Draft, "go.")
		if lerr != nil {
			return "", lerr
		}
		if l.Head != e.seen {
			return Stale, nil
		}
		if e.setAside(sent, err) {
			return Committed, nil
		}
	}
	if errors.Is(err, ErrTooLarge) {
		e.sendLess(sent)
		return Committed, nil
	}
	if err != nil {
		return "", err
	}
	if ans.Status != Committed {
		return Stale, nil
	}
	if e.st.Draft == "" {
		ok, err := e.made(ctx, req.NewDraft, ans)
		if err != nil {
			return "", err
		}
		if !ok {
			return Stale, nil
		}
	} else if req.ExpectHead != "" {
		// Nothing had moved the draft, so nothing sent before got through.
		for _, o := range e.st.Sends {
			e.learnSend(o, landedNot)
		}
		e.st.Sends = nil
	}
	level := req.ExpectHead != "" && e.st.Head == req.ExpectHead
	e.st.Head, e.seen = "", ans.Commit
	if level {
		e.st.Head = ans.Commit
	}
	for i, c := range sent {
		got, ok := ans.Versions[c.path]
		if !ok {
			got = c.version
		}
		if got != c.base {
			e.st.At = ans.Commit
		}
		m, ok := e.st.Main[c.path]
		if !ok {
			m.Old = c.base
		} else if m.New != c.base {
			m.Old = ""
		}
		m.New = got
		e.st.Main[c.path] = m
		f := e.fileOf(c.path)
		*f = fileState{Base: got}
		if got != c.version {
			f.Alias = c.version // stored otherwise than sent, by a rule of the repository
		}
		if got == "" {
			delete(e.server, c.path)
		} else {
			e.server[c.path] = ListedFile{Path: c.path, Version: got, Size: int64(len(req.Ops[i].Content))}
		}
	}
	return Committed, e.save()
}

// address makes req and s ones for the draft that is followed, or for a new one.
func (e *Engine) address(req *CommitRequest, s *send) {
	req.Draft = e.st.Draft
	s.Draft, s.New, s.Own = e.st.Draft, e.st.Draft == "", e.st.At != ""
	if s.New {
		if e.st.NewDraft == "" {
			e.st.NewDraft = e.newDraftName()
		}
		req.NewDraft, s.Draft = e.st.NewDraft, e.st.NewDraft
	}
}

// made follows the new draft of ans, which was to be called name. It reports false when
// that name was taken. Only this folder knows it, so the first request got through after
// all: the folder goes on in that draft, and its twin is taken back. So it is when that
// draft is gone already, and may have been published.
//
// The sends without an answer are kept until it is known what became of them, also with an
// error. The twin may be left over then, for somebody to discard.
func (e *Engine) made(ctx context.Context, name string, ans CommitAnswer) (bool, error) {
	if ans.Draft != name {
		_, err := e.cfg.Remote.List(ctx, name, "go.")
		there := err == nil
		if err != nil && !errors.Is(err, ErrDraftGone) {
			return false, err
		}
		if !there {
			found, err := e.landings(ctx, "", e.st.Sends)
			if err != nil {
				return false, err
			}
			there = slices.Contains(found, landedYes) || slices.Contains(found, landedUnknown)
		}
		if there {
			if err := e.cfg.Remote.DeleteDraft(ctx, ans.Draft, ans.Commit); err != nil && !errors.Is(err, ErrDraftGone) && !errors.Is(err, ErrChangedAgain) {
				return false, err
			}
			sends := e.st.Sends
			if !errors.Is(err, ErrDraftGone) {
				e.follow(name)
			}
			e.st.Sends = sends // the pull that comes next finds out which it was
			return false, nil
		}
	}
	server := e.server
	e.follow(ans.Draft)
	e.server = server // the draft started from the main version
	return true, nil
}

// lists reports whether some file of the server has content v.
func (e *Engine) lists(v string) bool {
	for _, f := range e.server {
		if f.Version == v {
			return true
		}
	}
	return false
}

// tornSave is an answer of sendPart.
const tornSave = "torn"

// readPart puts part into req, without the files that were saved again since the
// scan, and returns what it put there.
func (e *Engine) readPart(req *CommitRequest, part []change) (sent []change) {
	e.disk.mu.Lock()
	defer e.disk.mu.Unlock()
	for _, c := range part {
		op := Op{Path: c.path, Base: c.base, Remove: c.version == ""}
		if !op.Remove {
			b, same := e.disk.read(c.path, c.version)
			if !same {
				continue
			}
			op.Content = b
		}
		req.Ops = append(req.Ops, op)
		sent = append(sent, c)
	}
	return sent
}

// writesOnly takes the removals out of req, and the writes that need their room. The new
// place of a file that is removed may be what was just saved again and is not in req.
func (e *Engine) writesOnly(req *CommitRequest, sent []change) []change {
	c := &changeSet{why: map[string]string{}, clash: map[string]bool{}}
	c.send = slices.DeleteFunc(slices.Clone(sent), func(ch change) bool { return ch.version == "" })
	e.untangle(c)
	var out []change
	var ops []Op
	for i, ch := range sent {
		if slices.ContainsFunc(c.send, func(o change) bool { return o.path == ch.path }) {
			out, ops = append(out, ch), append(ops, req.Ops[i])
		}
	}
	req.Ops = ops
	return out
}

// sendLess learns from ErrTooLarge: half as much from now on, and a file that is
// too large by itself waits until it is another one.
func (e *Engine) sendLess(sent []change) {
	if len(sent) == 1 {
		e.refused[sent[0].path+" "+sent[0].version] = "it is too large to send"
		return
	}
	size := int64(0)
	for _, c := range sent {
		size += wireSize(c)
	}
	e.partSize = size / 2
}

// setAside handles a refusal that is about single files, so that they do not
// keep the others back. It reports false when it is not.
func (e *Engine) setAside(sent []change, err error) bool {
	var re *RemoteError
	if !errors.As(err, &re) {
		return false
	}
	if strings.Contains(re.Message, "nothing to commit: the changes match trunk") {
		// To the server these files are what it has (line ends, say).
		for _, c := range sent {
			f := e.fileOf(c.path)
			f.Alias, f.Sent = c.version, nil
		}
		return true
	}
	// Longest names first, each taken out of the text, so that "b.txt" is not
	// found in "a b.txt".
	text, found := re.Message, false
	byLength := slices.SortedFunc(slices.Values(sent), func(a, b change) int { return len(b.path) - len(a.path) })
	for _, c := range byLength {
		named := regexp.MustCompile("(^|[\\s\"'])" + regexp.QuoteMeta(c.path) + "($|[\\s\"':])")
		if named.MatchString(text) {
			text = named.ReplaceAllString(text, "$1$2")
			e.refused[c.path+" "+c.version] = re.Message
			found = true
		}
	}
	return found
}

// message is the commit message for part of the changes, of how many in all.
func message(sent []change, of int) string {
	verb := "Update"
	if len(sent) == 1 {
		c := sent[0]
		switch {
		case c.version == "":
			verb = "Remove"
		case c.base == "":
			verb = "Add"
		}
	}
	m := verb + " " + path.Base(sent[0].path)
	if len(sent) > 1 {
		m = fmt.Sprintf("%s and %d more", m, len(sent)-1)
	}
	if of > len(sent) {
		m += fmt.Sprintf(" (%d more to follow)", of-len(sent))
	}
	return m
}
