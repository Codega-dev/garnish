package projectsync

import (
	"context"
	"errors"
	"fmt"
	"maps"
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
		had := e.st.Draft
		for range 10 {
			if err := e.flush(ctx); err != nil {
				return err
			}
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
			ans, err := e.cfg.Remote.Publish(ctx, e.st.Draft, e.st.Head, message)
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
				if err := e.save(); err != nil {
					return err
				}
				if err := e.pull(ctx, true); err != nil {
					e.note(err) // it is published; the rest comes with the next pull
				}
				return nil
			case Conflicted:
				if err := e.mergeMain(ctx, ans); err != nil {
					return err
				}
			}
			e.st.Head = ""
		}
		return &RemoteError{Op: "git.publish", Kind: ErrOffline, Message: "the draft changes all the time"}
	})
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
// **On error:** an *UnsentError while some file waits for a pick; nothing was
// written then.
func (e *Engine) mergeMain(ctx context.Context, ans PublishAnswer) error {
	need := map[string]bool{}
	for _, f := range ans.Files {
		for _, v := range []string{f.Base, f.Draft, f.Main} {
			if v != "" {
				need[v] = true
			}
		}
	}
	// git follows renames: a file main moved conflicts under its new name, where
	// the draft has nothing yet. So what is replaced is looked up.
	l, err := e.cfg.Remote.List(ctx, e.st.Draft, "")
	if err != nil {
		return err
	}
	if l.Head != e.st.Head {
		return nil // the next round sees what is new
	}
	there := map[string]string{}
	for _, f := range l.Files {
		there[f.Path] = f.Version
	}
	content := map[string][]byte{}
	err = readAll(ctx, e.cfg.Remote, sortedKeys(need), func(c Contents) error {
		for v, b := range c.Files {
			content[v] = b
		}
		return nil
	})
	if err != nil {
		return err
	}
	req := CommitRequest{Draft: e.st.Draft, ExpectHead: e.st.Head, MergeTrunk: ans.Trunk,
		Message: "Merge the main version"}
	open := &UnsentError{}
	conflicts := map[string]*mainConflict{}
	var gone []Op
	size := int64(2000)
	for _, f := range ans.Files {
		mc := &mainConflict{Base: f.Base, Draft: f.Draft, Main: f.Main}
		conflicts[f.Path] = mc
		if was := e.st.MainConflicts[f.Path]; was != nil && was.Draft == f.Draft && was.Main == f.Main {
			mc.Pick = was.Pick
		}
		_, haveDraft := content[f.Draft]
		_, haveMain := content[f.Main]
		op := Op{Path: f.Path, Base: there[f.Path]}
		switch {
		case f.Draft == "" && f.Main == "":
			// Both moved it away, to different names, which are conflicts of their
			// own. See the next case for why it is written.
			op.Content = content[f.Base]
			gone = append(gone, Op{Path: f.Path, Remove: true, Base: f.Base})
		case mc.Pick == Mine && f.Draft == "":
			// The server's merge cannot leave out a file that is gone in the draft,
			// so it comes back with the merge and is removed after it.
			op.Content = content[f.Main]
			gone = append(gone, Op{Path: f.Path, Remove: true, Base: f.Main})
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
			op.Content, mc.Why = merge(f.Path, base, content[f.Draft], content[f.Main])
		}
		if mc.Why != "" {
			open.Files = append(open.Files, FileNote{f.Path, mc.Why + " (in this draft and in the main version)"})
			continue
		}
		size += wireSize(change{path: f.Path, size: int64(len(op.Content))})
		req.Ops = append(req.Ops, op)
	}
	if len(open.Files) > 0 {
		maps.DeleteFunc(conflicts, func(_ string, c *mainConflict) bool { return c.Why == "" && c.Pick == "" })
		e.st.MainConflicts = conflicts
		return open
	}
	if size > e.cfg.MaxSend {
		return &RemoteError{Op: "git.commit", Kind: ErrRefused,
			Message: fmt.Sprintf("the %d files changed both in the draft and in the main version are too large to merge in one step", len(req.Ops))}
	}
	got, err := e.cfg.Remote.Commit(ctx, req)
	if err != nil {
		return err
	}
	if got.Status != Committed {
		return nil // something moved; the next round sees what
	}
	e.st.MainConflicts = map[string]*mainConflict{}
	var outside []Op
	for _, op := range gone {
		if e.disk.scope.has(op.Path) {
			// A deletion like any other, which the next flush sends.
			*e.fileOf(op.Path) = fileState{Base: op.Base, Gone: true}
		} else {
			outside = append(outside, op)
		}
	}
	if err := e.save(); err != nil || len(outside) == 0 {
		return err
	}
	_, err = e.cfg.Remote.Commit(ctx, CommitRequest{Draft: e.st.Draft, Ops: outside, Message: "Remove what this draft removed"})
	return err
}

// Resolve ends a conflict: the file becomes what it is here (Mine), or what the
// server has (Theirs) and what is here at the time of the call is given up; what
// is saved after it is not. With Conflict.Main it is the
// draft's version or the main version's, and counts at the next Publish. It
// blocks.
//
// The choice stands once made, also when an error of the server follows.
//
// **On error:** ErrNoConflict, a *BusyError when Theirs would replace a file with
// unsaved edits, or the Remote's.
func (e *Engine) Resolve(ctx context.Context, path string, side Side) error {
	return e.do(ctx, PhaseSending, func(ctx context.Context) error {
		if side != Mine && side != Theirs {
			return fmt.Errorf("projectsync: no such side: %q", side)
		}
		if err := e.settle(ctx); err != nil {
			return err
		}
		f := e.st.Files[path]
		if f == nil || f.Conflict == nil {
			m := e.st.MainConflicts[path]
			if m == nil {
				return ErrNoConflict
			}
			m.Pick = side
			return nil
		}
		v, known := e.disk.version(path)
		if !known || side == Theirs && e.cfg.Busy(path) {
			return &BusyError{Paths: []string{path}}
		}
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

// Compare returns the contents a conflict is about: where both started, mine and
// theirs, nil for a file that is not there. It blocks.
//
// **On error:** ErrNoConflict, or the Remote's.
func (e *Engine) Compare(ctx context.Context, path string) (base, mine, theirs []byte, err error) {
	err = e.do(ctx, phaseLooking, func(ctx context.Context) error {
		var vb, vm, vt string
		if f := e.st.Files[path]; f != nil && f.Conflict != nil {
			vb, vt = f.Base, f.Conflict.Theirs
			if v, _ := e.disk.version(path); v != "" {
				mine, _ = e.disk.read(path, v)
			}
		} else if m := e.st.MainConflicts[path]; m != nil {
			vb, vm, vt = m.Base, m.Draft, m.Main
		} else {
			return ErrNoConflict
		}
		var ask []string
		for _, v := range []string{vb, vm, vt} {
			if v != "" {
				ask = append(ask, v)
			}
		}
		return readAll(ctx, e.cfg.Remote, ask, func(c Contents) error {
			for v, b := range c.Files {
				if v == vb {
					base = b
				}
				if v == vm {
					mine = b
				}
				if v == vt {
					theirs = b
				}
			}
			return nil
		})
	})
	return base, mine, theirs, err
}

// ResolveMissing answers for the files in Status.Missing: with deleted they are
// deleted on the server too, else they are loaded again. It blocks.
func (e *Engine) ResolveMissing(ctx context.Context, deleted bool) error {
	return e.do(ctx, PhaseSending, func(ctx context.Context) error {
		if err := e.settle(ctx); err != nil {
			return err
		}
		for _, p := range e.changes().missing {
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

// SwitchDraft sends every change and makes the folder follow another draft, ""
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
		if _, err := e.cfg.Remote.List(ctx, draft, "go."); err != nil {
			return err
		}
		e.follow(draft)
		if err := e.save(); err != nil {
			return err
		}
		return e.pull(ctx, true)
	})
}

// DiscardDraft deletes the draft on the server and makes the folder the main
// version again. All of the draft's changes and those not sent yet are given up,
// except files saved after the call began. Without a draft it gives up what was
// not sent. Files a .gitignore excludes stay. It blocks.
//
// **On error:** a *BusyError, or the Remote's: when the draft could not be
// deleted nothing changed here. When only the answer was lost, the draft turns
// out gone and its changes are held; discard again to give them up.
func (e *Engine) DiscardDraft(ctx context.Context) error {
	return e.do(ctx, PhaseFetching, func(ctx context.Context) error {
		if err := e.settle(ctx); err != nil {
			return err
		}
		if err := e.noneBusy(); err != nil {
			return err
		}
		if err := e.findNewDraft(ctx); err != nil {
			return err
		}
		if e.st.Draft == "" {
			// Is the server there? Else the old files could not be had back.
			if _, err := e.cfg.Remote.List(ctx, "", "go."); err != nil {
				return err
			}
		} else if err := e.cfg.Remote.DeleteDraft(ctx, e.st.Draft); err != nil && !errors.Is(err, ErrDraftGone) {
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
