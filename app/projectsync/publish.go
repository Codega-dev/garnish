package projectsync

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Publish sends every change and merges the draft into the main version, which
// the folder then follows. message may be "". It blocks.
//
// If the draft moved meanwhile, what others added is fetched first and goes out
// with it. A conflict with the main version is merged in the draft like any
// other; where a person has to choose, nothing is published, Status.Conflicts
// lists the files with Main set, and after Resolve Publish is called again.
//
// **On error:** ErrNothingToPublish, an *UnsentError with the files that keep it
// back, or the Remote's. After ErrOffline it may have been published: the next
// Pull or Publish finds out.
func (e *Engine) Publish(ctx context.Context, message string) error {
	return e.do(ctx, PhasePublishing, func(ctx context.Context) error {
		had, room := e.st.Draft, false
		for range 10 {
			if !room { // else that would undo it
				if err := e.flush(ctx); err != nil {
					return err
				}
			}
			room = false
			if e.st.Draft == "" {
				if had != "" {
					return nil // the last try got through though its answer did not
				}
				return ErrNothingToPublish
			}
			had = e.st.Draft
			if e.st.Head == "" {
				// Some file here is behind the draft without a change of its own.
				return e.notLevel()
			}
			ans, err := e.tryPublish(ctx, message)
			if errors.Is(err, ErrDraftGone) {
				if err := e.draftGone(ctx, err); err != nil {
					return err
				}
				if e.st.Hold != "" {
					return ErrDraftGone
				}
				continue
			}
			if err != nil {
				return err
			}
			switch ans.Status {
			case Published:
				// The bases stay: what the main version made of them is fetched.
				e.follow("")
				e.st.Removals = map[string]string{}
				if err := e.save(); err != nil {
					return err
				}
				if err := e.pull(ctx, true); err != nil {
					e.note(err) // it is published; the rest comes with the next pull
				}
				return nil
			case Conflicted:
				if room, err = e.mergeMain(ctx, ans); err != nil {
					return err
				}
				if room {
					continue
				}
			}
			e.st.Head = ""
		}
		return &RemoteError{Op: "git.publish", Kind: ErrOffline, Message: "the draft changes all the time"}
	})
}

// tryPublish asks the server to publish the draft as it is at Head.
//
// The plugin tries the merge in the checkout of the main version, and takes it back when git
// asks something. git cannot do that when it asks about a file of the draft in a folder that
// is a file of the main version. A plugin from before it reset the checkout instead does not
// notice, and from then on refuses to publish anything, for everybody. So where that may be, the main version is merged into the
// draft instead: git asks the same there, and the plugin puts a draft right in another way.
// Publishing then goes by the main version that was looked at, for the next may have the file.
func (e *Engine) tryPublish(ctx context.Context, message string) (PublishAnswer, error) {
	changes, err := e.cfg.Remote.Changes(ctx, e.st.Draft)
	if err != nil {
		return PublishAnswer{}, err
	}
	folders := map[string]bool{}
	for _, c := range changes {
		if c.New != "" {
			eachFolder(c.Path, func(d string) { folders[d] = true })
		}
	}
	trunk := ""
	if len(folders) > 0 {
		main, err := e.cfg.Remote.List(ctx, "", "")
		if err != nil {
			return PublishAnswer{}, err
		}
		if slices.ContainsFunc(main.Files, func(f ListedFile) bool { return folders[f.Path] }) {
			got, err := e.commitWith(ctx, CommitRequest{Draft: e.st.Draft, ExpectHead: e.st.Head, MergeTrunk: main.Head,
				Message: "Merge the main version"}, nil)
			switch {
			case err != nil:
				return PublishAnswer{}, err
			case got.Status == Conflicted:
				return PublishAnswer{Status: Conflicted, Trunk: got.Trunk, Files: got.Files}, nil
			case got.Status != Committed || got.Commit != e.st.Head:
				return PublishAnswer{Status: Moved}, nil // or merged: the next round publishes that
			}
			// The draft has all of the main version: nothing is left to ask.
		}
		trunk = main.Head
	}
	return e.cfg.Remote.Publish(ctx, e.st.Draft, e.st.Head, trunk, message)
}

// notLevel is the error for a folder that lacks something the draft has.
func (e *Engine) notLevel() error {
	err := &UnsentError{}
	for _, p := range e.paths(e.server) {
		f := e.st.Files[p]
		if f == nil {
			f = &fileState{}
		}
		if why := e.behind(p, f); why != "" {
			err.Files = append(err.Files, FileNote{p, why})
		}
	}
	if len(err.Files) == 0 {
		return &RemoteError{Op: "git.ls", Kind: ErrOffline, Message: "the draft changes all the time"}
	}
	return err
}

// mergeMain merges the main version into the draft, on the server: every file
// both changed is merged as in reconcile, or as the person picked. The files may
// be outside this project; a draft holds the whole repository.
//
// It reports true when it has only put a file back into the draft, without which the merge
// cannot be made (putBack). The next one is tried at once then, at the new Head.
//
// **On error:** an *UnsentError while some file waits for a pick, or has to be renamed
// (nameClash); nothing was written then. When the server refuses the merge, the answers are
// taken back, and the questions are in Status.Conflicts again.
func (e *Engine) mergeMain(ctx context.Context, ans PublishAnswer) (room bool, err error) {
	// git follows renames: a file main moved conflicts under its new name, where
	// the draft has nothing yet. So what is replaced is looked up.
	l, err := e.cfg.Remote.List(ctx, e.st.Draft, "")
	if err != nil {
		return false, err
	}
	if l.Head != e.st.Head {
		return false, nil // the next round sees what is new
	}
	there := versions(l)
	var main map[string]string
	if needsMain(ans.Files, there) {
		if l, err = e.cfg.Remote.List(ctx, "", ""); err != nil {
			return false, err
		}
		if l.Head != ans.Trunk {
			return false, nil
		}
		main = versions(l)
	}
	if room, err = e.putBack(ctx, ans.Files, there, main); room || err != nil {
		return room, err
	}
	questions, err := e.ownTexts(ctx, ans.Files, there, main)
	if err != nil {
		return false, err
	}
	need := map[string]bool{}
	for _, f := range questions {
		for _, v := range []string{f.Base, f.Draft, f.Main} {
			if v != "" {
				need[v] = true
			}
		}
	}
	content := map[string][]byte{}
	err = readAll(ctx, e.cfg.Remote, sortedKeys(need), func(c Contents) error {
		for v, b := range c.Files {
			content[v] = b
		}
		return nil
	})
	if err != nil {
		return false, err
	}
	req := CommitRequest{Draft: e.st.Draft, ExpectHead: e.st.Head, MergeTrunk: ans.Trunk,
		Message: "Merge the main version"}
	open := &UnsentError{}
	conflicts := map[string]*mainConflict{}
	asked := map[string]string{} // why, for each that has an answer
	removals := map[string]string{}
	size := int64(2000)
	for _, f := range questions {
		if p, why := nameClash(f.Path, there, main); why != "" {
			open.Files = append(open.Files, FileNote{p, why})
			continue
		}
		if f.why != "" {
			open.Files = append(open.Files, FileNote{f.Path, f.why})
			continue
		}
		mc := &mainConflict{Base: f.Base, Draft: f.Draft, Main: f.Main}
		conflicts[f.Path] = mc
		if was := e.st.MainConflicts[f.Path]; was != nil && was.Draft == f.Draft && was.Main == f.Main {
			if mc.Pick = was.Pick; mc.Pick != "" {
				asked[f.Path] = was.Why
			}
		}
		_, haveDraft := content[f.Draft]
		_, haveMain := content[f.Main]
		op := Op{Path: f.Path, Base: there[f.Path]}
		if f.gone && (mc.Pick == Mine && f.Draft == "" || mc.Pick == Theirs && f.Main == "") {
			continue // the merge has it that way
		}
		if f.gone && mc.Pick != "" {
			if p, why := noRoom(f.Path, mc.Pick, there, main); why != "" {
				mc.Pick = "" // the other side can be chosen still
				if n := (FileNote{p, why}); !slices.Contains(open.Files, n) {
					open.Files = append(open.Files, n)
				}
			}
		}
		switch {
		case f.Draft == "" && f.Main == "":
			// Both moved it away, to different names, which are conflicts of their
			// own. See the next case for why it is written.
			if p, _ := noRoom(f.Path, Theirs, there, main); p != "" {
				open.Files = append(open.Files, FileNote{p, whyBothLeft})
				continue
			}
			op.Content = content[f.Base]
			removals[f.Path] = f.Base
		case f.Draft == f.Main:
			op.Content = content[f.Draft] // git merged something else into one of them
			if !haveDraft {
				mc.Why = whyLarge
			}
		case mc.Pick == Mine && f.Draft == "":
			// The server's merge cannot leave out a file that is gone in the draft,
			// so it comes back with the merge and is removed after it.
			op.Content = content[f.Main]
			removals[f.Path] = f.Main
			if !haveMain {
				mc.Why = whyLarge
			}
		case mc.Pick == Mine:
			op.Content = content[f.Draft]
			if !haveDraft {
				mc.Why = whyLarge
			}
		case mc.Pick == Theirs && f.Main == "":
			op.Remove = true
		case mc.Pick == Theirs:
			op.Content = content[f.Main]
			if !haveMain {
				mc.Why = whyLarge
			}
		case f.Draft == "":
			mc.Why = whyDeleted
		case f.Main == "":
			mc.Why = whyDeletedOut
		case !haveDraft || !haveMain:
			mc.Why = whyLarge
		case f.Base == "":
			mc.Why = whyBothAdded
		default:
			base, ok := content[f.Base]
			if !ok {
				mc.Why = whyNoBase
				break
			}
			op.Content, mc.Why = Merge(f.Path, base, content[f.Draft], content[f.Main])
		}
		if mc.Why != "" {
			open.Files = append(open.Files, FileNote{f.Path, mc.Why + " (in this draft and in the main version)"})
			continue
		}
		size += wireSize(change{path: f.Path, size: int64(len(op.Content))})
		req.Ops = append(req.Ops, op)
	}
	maps.DeleteFunc(conflicts, func(_ string, c *mainConflict) bool { return c.Why == "" && c.Pick == "" })
	for p, why := range asked {
		if c := conflicts[p]; c.Pick != "" {
			c.Why = why // should it be asked again
		}
	}
	e.st.MainConflicts = conflicts
	if len(open.Files) > 0 {
		return false, open
	}
	// refuse asks everything again: some answer may be what cannot be done, and nobody can
	// give another one to a question that is not there.
	refuse := func(err error) (bool, error) {
		for _, c := range conflicts {
			c.Pick = ""
		}
		return false, err
	}
	if size > e.cfg.MaxSend {
		return refuse(&RemoteError{Op: "git.commit", Kind: ErrRefused,
			Message: fmt.Sprintf("the %d files changed both in the draft and in the main version are too large to merge in one step", len(req.Ops))})
	}
	got, err := e.commitWith(ctx, req, removals)
	switch {
	case errors.Is(err, ErrRefused), errors.Is(err, ErrTooLarge):
		return refuse(err)
	case err == nil && got.Status == Conflicted:
		var more []string
		for _, f := range got.Files {
			if !slices.ContainsFunc(req.Ops, func(o Op) bool { return o.Path == f.Path }) {
				more = append(more, f.Path)
			}
		}
		return refuse(&RemoteError{Op: "git.commit", Kind: ErrRefused, Message: "the merge also asks about " + strings.Join(more, ", ")})
	case err == nil && got.Status == Committed:
		e.st.MainConflicts = map[string]*mainConflict{}
	}
	return false, err // or something moved; the next round sees what
}

// commitWith makes a commit of the draft that brings files which have to go again (Removals).
func (e *Engine) commitWith(ctx context.Context, req CommitRequest, removals map[string]string) (got CommitAnswer, err error) {
	// They are known before the commit brings them: its answer, or what follows it, may be
	// lost. They count once it is known to have got through.
	s := &send{Draft: e.st.Draft, Head: e.st.Head, Own: e.st.At != "", Merge: removals}
	if req.Message, err = e.asked(ctx, s, req.Message); err != nil {
		return got, err
	}
	got, err = e.cfg.Remote.Commit(ctx, req)
	e.answered(s, got, err)
	if err == nil && got.Status == Committed {
		maps.Copy(e.st.Removals, removals)
	}
	return got, err
}

// putBack makes room for a merge that no commit can settle: both sides have moved a file away,
// to different places, and the main version has a file now where the old place has a folder.
// git asks about the old place, and nothing can be written there. With the file as both had it
// back in the draft, the main version has just deleted it, and git asks no more.
//
// It reports whether the draft has it back. The Removals say that it has to go again, should
// the merge not come.
func (e *Engine) putBack(ctx context.Context, files []MainConflict, draft, main map[string]string) (bool, error) {
	back := map[string]string{}
	for _, f := range files {
		if _, why := nameClash(f.Path, draft, main); why != "" {
			return false, nil // the person has to do something first
		}
		if f.Draft != "" || f.Main != "" {
			continue
		}
		mine, _ := noRoom(f.Path, Theirs, draft, main)
		theirs, _ := noRoom(f.Path, Mine, draft, main)
		if mine == "" && theirs != "" {
			back[f.Path] = f.Base
		}
	}
	if len(back) == 0 {
		return false, nil
	}
	req := CommitRequest{Draft: e.st.Draft, ExpectHead: e.st.Head, Message: "Put back what both have moved, to merge the main version"}
	content := map[string][]byte{}
	if err := readAll(ctx, e.cfg.Remote, slices.Collect(maps.Values(back)), func(c Contents) error {
		maps.Copy(content, c.Files)
		return nil
	}); err != nil {
		return false, err
	}
	for _, p := range sortedKeys(back) {
		b, ok := content[back[p]]
		if !ok {
			return false, &UnsentError{Files: []FileNote{{p, whyLarge}}}
		}
		req.Ops = append(req.Ops, Op{Path: p, Content: b})
	}
	got, err := e.commitWith(ctx, req, back)
	if err != nil || got.Status != Committed {
		return false, err
	}
	e.st.Head = got.Commit
	return true, e.save()
}

// versions are the versions of a listing by path.
func versions(l Listing) map[string]string {
	out := make(map[string]string, len(l.Files))
	for _, f := range l.Files {
		out[f.Path] = f.Version
	}
	return out
}

// nameClash tells whether a conflict at p is a file on one side and a folder of the same name
// on the other: neither the draft nor the main version has p then. git moves the file aside
// and calls the conflict "name~side". No commit can settle that: the merge gives it another
// name the next time, and no file of it is in the draft. It may also have a content that is
// nowhere else, when git has merged the file first. path is the name they share, and why
// says what the person has to do.
func nameClash(p string, draft, main map[string]string) (path, why string) {
	i := strings.LastIndex(p, "~")
	if i <= 0 || draft[p] != "" || main[p] != "" {
		return "", ""
	}
	path = p[:i]
	if draft[path] != "" {
		return path, whyMyFile
	}
	return path, whyTheirFile
}

const (
	whyMyFile    = "the main version has a folder of this name, and this draft has a file. Rename or delete the file here, then publish again"
	whyTheirFile = "the main version has a file of this name, and this draft has a folder. Rename or delete the folder here, then publish again"
	whyBothLeft  = "a folder of this name was moved both in this draft and in the main version, and they cannot be merged while a file here has its name. Rename or delete the file here, then publish again"
)

// noRoom is nameClash for the file that side has at p and the merge has not: whether the
// other side has a file where p has a folder, or a folder at p.
func noRoom(p string, side Side, draft, main map[string]string) (path, why string) {
	other, file, folder := main, whyTheirFile, whyMyFile
	if side == Theirs {
		other, file, folder = draft, whyMyFile, whyTheirFile
	}
	eachFolder(p, func(d string) {
		if other[d] != "" {
			path, why = d, file
		}
	})
	for q := range other {
		if strings.HasPrefix(q, p+"/") {
			return p, folder
		}
	}
	return path, why
}

// finishRemovals takes out of the draft what a merge of the main version brought
// back against the person's choice (state.Removals).
//
// **Ensures:** with nil the draft has none of it at the commit that was looked at. A
// removal is forgotten once it was carried out, and when the file was written here since
// and a pull has compared that with the server's.
// When others changed it, the person is asked.
func (e *Engine) finishRemovals(ctx context.Context) error {
	for range 5 {
		if len(e.rewritten()) > 0 {
			if err := e.pull(ctx, true); err != nil {
				return err // they may be gone again until the next time
			}
			for _, p := range e.rewritten() {
				delete(e.st.Removals, p)
			}
		}
		if len(e.st.Removals) == 0 {
			return nil
		}
		// Without a draft, these are files of other projects that somebody published before
		// they were removed: a new draft removes them.
		if err := e.findNewDraft(ctx); err != nil {
			return err
		}
		l, err := e.cfg.Remote.List(ctx, e.st.Draft, "")
		if err == nil {
			err = e.learnSends(ctx, e.st.Draft, l.Head)
		}
		if errors.Is(err, errMovedOn) {
			continue
		}
		if errors.Is(err, ErrDraftGone) {
			return e.pull(ctx, true) // which finds out what becomes of them
		}
		if err != nil {
			return err
		}
		there := versions(l)
		req := CommitRequest{}
		s := &send{Head: l.Head}
		if e.address(&req, s); e.st.Draft != "" {
			req.ExpectHead = l.Head
		}
		for _, p := range sortedKeys(e.st.Removals) {
			back := e.st.Removals[p]
			if there[p] != back {
				if there[p] != "" && e.removeHere(p, back) {
					e.st.Head = "" // others changed it since: the pull before the next send asks
				}
				delete(e.st.Removals, p)
				continue
			}
			req.Ops = append(req.Ops, Op{Path: p, Remove: true, Base: back})
			s.Remove = append(s.Remove, p)
		}
		if len(req.Ops) == 0 {
			return e.save()
		}
		if req.Message, err = e.asked(ctx, s, "Remove what this draft removed"); err != nil {
			return err
		}
		got, err := e.cfg.Remote.Commit(ctx, req)
		e.answered(s, got, err)
		if err != nil {
			return err
		}
		if got.Status != Committed {
			continue
		}
		if e.st.Draft == "" {
			if ok, err := e.made(ctx, req.NewDraft, got); err != nil {
				return err
			} else if !ok {
				continue
			}
		}
		for _, op := range req.Ops {
			delete(e.st.Removals, op.Path)
		}
		e.st.Head = ""
		return e.save()
	}
	return &RemoteError{Op: "git.commit", Kind: ErrOffline, Message: "the draft changes all the time"}
}

// removeHere makes the removal of a file one of this folder: the deletion of version back,
// which is sent like any other, or asked about if somebody has changed the file since. It
// reports false for a file that is here, or outside the project.
func (e *Engine) removeHere(p, back string) bool {
	if v, known := e.disk.version(p); !known || v != "" || !e.disk.scope.has(p) {
		return false
	}
	*e.fileOf(p) = fileState{Base: back, Gone: true}
	return true
}

// rewritten are the Removals of files that are here again: the person wrote them, as the
// engine loads none of these.
func (e *Engine) rewritten() []string {
	var out []string
	for p := range e.st.Removals {
		if v, known := e.disk.version(p); e.disk.scope.has(p) && (!known || v != "") {
			out = append(out, p)
		}
	}
	return out
}

// Resolve ends a conflict: the file becomes what it is here (Mine), or what the
// server has (Theirs) and what is here at the time of the call is given up; what
// is saved after it is not. With Conflict.Main it is the
// draft's version or the main version's, and counts at the next Publish. It
// blocks.
//
// seen is the Comparison.Seen of what the person chose from: nobody can give up a
// version they were not shown.
//
// The choice stands once made, also when an error of the server follows.
//
// **On error:** the choice was not made with ErrChangedAgain (either side is another
// version now), ErrNoConflict, or a *BusyError: Theirs would replace a file with
// unsaved edits, or the file is being written. Else it is the Remote's.
func (e *Engine) Resolve(ctx context.Context, path string, side Side, seen string) error {
	return e.do(ctx, PhaseSending, func(ctx context.Context) error {
		if side != Mine && side != Theirs {
			return fmt.Errorf("projectsync: no such side: %q", side)
		}
		if err := e.settle(ctx); err != nil {
			return err
		}
		c, err := e.standoff(path)
		if err != nil {
			return err
		}
		if c.seen() != seen {
			return ErrChangedAgain
		}
		if c.main != nil {
			c.main.Pick = side
			return nil
		}
		if side == Theirs && e.cfg.Busy(path) {
			return &BusyError{Paths: []string{path}}
		}
		f, v := e.st.Files[path], c.mine
		if side == Mine {
			// What is here replaces exactly the version the person saw.
			*f = fileState{Base: f.Conflict.Theirs, Gone: v == ""}
		} else {
			*f = fileState{Base: f.Base, Drop: &v}
		}
		e.st.Head = ""
		if err := e.save(); err != nil {
			return err
		}
		if err := e.pull(ctx, true); err != nil {
			return err
		}
		return e.sendAll(ctx)
	})
}

// standoff is a conflict as it is now, by the versions of the file.
type standoff struct {
	path               string
	base, mine, theirs string
	main               *mainConflict // nil for one with the draft
}

// standoff looks a conflict up.
//
// **Requires:** the folder was scanned just now.
// **On error:** ErrNoConflict, or a *BusyError while the file is being written.
func (e *Engine) standoff(path string) (standoff, error) {
	if f := e.st.Files[path]; f != nil && f.Conflict != nil {
		v, known := e.disk.version(path)
		if !known {
			return standoff{}, &BusyError{Paths: []string{path}}
		}
		return standoff{path: path, base: f.Base, mine: v, theirs: f.Conflict.Theirs}, nil
	}
	if m := e.st.MainConflicts[path]; m != nil {
		return standoff{path, m.Base, m.Draft, m.Main, m}, nil
	}
	return standoff{}, ErrNoConflict
}

// seen is Comparison.Seen.
func (c standoff) seen() string {
	return Version(fmt.Appendf(nil, "%v %q %q %q %q", c.main != nil, c.path, c.base, c.mine, c.theirs))
}

// Comparison is a conflict to choose a side in: where both started, mine and
// theirs. A nil Mine or Theirs is a deleted file, unless it is Hidden; a nil Base is
// one that was not there or cannot be had.
type Comparison struct {
	Base, Mine, Theirs []byte
	// The side exists and cannot be shown: it is too large, or the server does not
	// have its content. A person who picks the other side replaces it unseen, and has
	// to be told so.
	MineHidden, TheirsHidden bool
	// Seen stands for exactly these versions. It is what Resolve wants. It is set with
	// a hidden side too.
	Seen string
}

// Compare returns what a conflict is about, to be shown before Resolve. It blocks.
//
// **On error:** ErrNoConflict, a *BusyError while the file is being written, or the
// Remote's.
func (e *Engine) Compare(ctx context.Context, path string) (Comparison, error) {
	var out Comparison
	err := e.do(ctx, phaseLooking, func(ctx context.Context) error {
		if err := e.settle(ctx); err != nil {
			return err
		}
		c, err := e.standoff(path)
		if err != nil {
			return err
		}
		out.Seen = c.seen()
		need := map[string]bool{c.base: true, c.theirs: true}
		if c.main != nil {
			need[c.mine] = true
		} else if c.mine != "" {
			b, same := e.disk.read(path, c.mine)
			if !same {
				return &BusyError{Paths: []string{path}}
			}
			out.Mine = b
		}
		delete(need, "")
		out.MineHidden, out.TheirsHidden = c.main != nil && c.mine != "", c.theirs != ""
		return readAll(ctx, e.cfg.Remote, sortedKeys(need), func(got Contents) error {
			for v, b := range got.Files {
				if v == c.base {
					out.Base = b
				}
				if v == c.theirs {
					out.Theirs, out.TheirsHidden = b, false
				}
				if c.main != nil && v == c.mine {
					out.Mine, out.MineHidden = b, false
				}
			}
			return nil
		})
	})
	if err != nil {
		return Comparison{}, err
	}
	return out, nil
}

// ResolveMissing answers for files of Status.Missing: with deleted they are deleted
// on the server too, else they are loaded again. Of paths, those the person was
// shown, it leaves out what is no longer missing; what else is missing still waits
// for an answer. A file that others changed since is not deleted but becomes a
// conflict. It blocks.
func (e *Engine) ResolveMissing(ctx context.Context, paths []string, deleted bool) error {
	return e.do(ctx, PhaseSending, func(ctx context.Context) error {
		if err := e.settle(ctx); err != nil {
			return err
		}
		for _, p := range e.changes().missing {
			if !slices.Contains(paths, p) {
				continue
			}
			f := e.fileOf(p)
			if f.Lost = false; deleted {
				f.Gone = true
			} else {
				none := ""
				f.Drop = &none
			}
		}
		e.st.Head = ""
		if err := e.save(); err != nil {
			return err
		}
		if err := e.pull(ctx, true); err != nil {
			return err
		}
		return e.sendAll(ctx)
	})
}

// SwitchDraft sends every change, as Flush, and makes the folder follow another draft, ""
// for the main version. It blocks.
//
// **On error:** nothing was switched when it is an *UnsentError, a *BusyError
// (any file with unsaved edits; save or close it first), ErrDraftGone (no such
// draft) or ErrDenied. After another error of the Remote's, Status.Draft tells;
// if it is the new one, the files still missing come with the next Pull.
func (e *Engine) SwitchDraft(ctx context.Context, draft string) error {
	return e.do(ctx, PhaseFetching, func(ctx context.Context) error {
		if draft == e.st.Draft {
			return nil
		}
		if err := e.noneBusy(); err != nil {
			return err
		}
		if err := e.flush(ctx); err != nil {
			return err
		}
		if err := e.prove(ctx); err != nil {
			return err
		}
		if _, err := e.cfg.Remote.List(ctx, draft, "go."); err != nil {
			return err
		}
		e.follow(draft)
		e.st.Removals = map[string]string{}
		if err := e.save(); err != nil {
			return err
		}
		return e.pull(ctx, true)
	})
}

// Discard is what DiscardDraft gives up.
type Discard struct {
	Draft string // which is deleted for everybody; "" for none
	// Files have changes that are given up, in the draft or only here, by path.
	Files []string
	// Seen stands for exactly these changes. It is what DiscardDraft wants.
	Seen string
}

// PreviewDiscard tells what DiscardDraft gives up now, to be shown before it. It
// blocks.
//
// **On error:** the Remote's.
func (e *Engine) PreviewDiscard(ctx context.Context) (Discard, error) {
	var out Discard
	err := e.do(ctx, phaseLooking, func(ctx context.Context) (err error) {
		out, _, err = e.toDiscard(ctx)
		return err
	})
	return out, err
}

// toDiscard is PreviewDiscard, with the draft's commit. A draft that is gone already
// is left first: its changes are ones of this folder then.
//
// **Ensures:** Seen names the changes by what they make of each file, and not whether
// they have been sent: a change that this engine sends meanwhile is still the one
// that was shown.
func (e *Engine) toDiscard(ctx context.Context) (Discard, string, error) {
	if err := e.findNewDraft(ctx); err != nil {
		return Discard{}, "", err
	}
	head := ""
	drafted := map[string]string{}
	for try := 0; e.st.Draft != ""; try++ {
		l, err := e.cfg.Remote.List(ctx, e.st.Draft, "go.")
		var cs []DraftChange
		if err == nil && l.Head == head {
			break // drafted is what this commit changed
		}
		if err == nil && try == 5 {
			err = &RemoteError{Op: "git.ls", Kind: ErrOffline, Message: "the draft changes all the time"}
		}
		if err == nil {
			cs, err = e.cfg.Remote.Changes(ctx, e.st.Draft)
		}
		if errors.Is(err, ErrDraftGone) {
			head, drafted = "", map[string]string{}
			err = e.scan()
			if err == nil {
				err = e.draftGone(ctx, ErrDraftGone)
			}
		}
		if err != nil {
			return Discard{}, "", err
		}
		if e.st.Draft == "" {
			break
		}
		head, drafted = l.Head, map[string]string{}
		for _, c := range cs {
			drafted[c.Path] = c.New
		}
	}
	// The calls took their time; what was saved meanwhile is one of the changes.
	if err := e.settle(ctx); err != nil {
		return Discard{}, "", err
	}
	made := maps.Clone(drafted)
	for _, p := range e.changes().waiting {
		v, known := e.disk.version(p)
		if !known {
			continue // it stays
		}
		if theirs, ok := drafted[p]; ok && theirs != e.fileOf(p).Base && theirs != v {
			v += " " + theirs // two changes
		}
		made[p] = v
	}
	var sb strings.Builder
	for _, p := range sortedKeys(made) {
		fmt.Fprintf(&sb, "%q %q\n", p, made[p])
	}
	return Discard{Draft: e.st.Draft, Files: sortedKeys(made), Seen: Version([]byte(sb.String())) + " " + e.st.Draft}, head, nil
}

// DiscardDraft deletes the draft on the server and makes the folder the main
// version again. All of the draft's changes and those not sent yet are given up,
// except files saved after the call began. Without a draft it gives up what was
// not sent. Files a .gitignore excludes stay. It blocks.
//
// seen is the Discard.Seen of what the person agreed to lose.
//
// **On error:** nothing was given up with ErrChangedAgain (there are other changes
// now, of this person's or of somebody else's) or a *BusyError. Else it is the
// Remote's: when the draft could not be deleted nothing changed here. When only the
// answer was lost, the draft turns out gone and its changes are held; discard again
// to give them up.
func (e *Engine) DiscardDraft(ctx context.Context, seen string) error {
	return e.do(ctx, PhaseFetching, func(ctx context.Context) error {
		if err := e.noneBusy(); err != nil {
			return err
		}
		now, head, err := e.toDiscard(ctx)
		if err != nil {
			return err
		}
		what, draft, _ := strings.Cut(seen, " ")
		if !strings.HasPrefix(now.Seen, what+" ") || what == "" || now.Draft != "" && now.Draft != draft {
			return ErrChangedAgain
		}
		if err := e.noneBusy(); err != nil {
			return err
		}
		if now.Draft == "" {
			// Is the server there? Else the old files could not be had back.
			if _, err := e.cfg.Remote.List(ctx, "", "go."); err != nil {
				return err
			}
		} else if err := e.cfg.Remote.DeleteDraft(ctx, now.Draft, head); err != nil && !errors.Is(err, ErrDraftGone) {
			return err
		}
		for _, p := range e.paths(nil) {
			v, known := e.disk.version(p)
			f := e.fileOf(p)
			if !known || f.Large || v != "" && f.Base == "" && e.disk.ignore.ignored(p) {
				continue
			}
			*f = fileState{Base: f.Base, Drop: &v}
		}
		e.follow("")
		e.st.Removals = map[string]string{}
		if err := e.save(); err != nil {
			return err
		}
		return e.pull(ctx, true)
	})
}

// noneBusy is a *BusyError when the app holds unsaved edits for any file.
func (e *Engine) noneBusy() error {
	var busy []string
	for _, p := range e.paths(nil) {
		if e.cfg.Busy(p) {
			busy = append(busy, p)
		}
	}
	if len(busy) > 0 {
		return &BusyError{Paths: busy}
	}
	return nil
}
