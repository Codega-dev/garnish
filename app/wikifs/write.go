package wikifs

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/ricochet2200/glimmer/files"
)

// writeJob is one save waiting its turn, with the draft, server and known base
// versions of the moment it was called.
type writeJob struct {
	conn    conn
	draft   files.Ref
	ops     []files.BatchOp
	message string
	known   map[string]string // FS path → version; absent = never read
	reviews map[string]ReviewUpdate
	done    func(files.BatchResult, SaveResult)
}

// WriteFile implements files.FS: see WriteBatch.
func (w *WikiFS) WriteFile(p string, data []byte, done func(error)) {
	w.single(files.BatchOp{Kind: files.BatchWrite, Path: p, Data: data}, done)
}

// Remove implements files.FS: see WriteBatch.
func (w *WikiFS) Remove(p string, done func(error)) {
	w.single(files.BatchOp{Kind: files.BatchRemove, Path: p}, done)
}

// Rename implements files.FS: see WriteBatch.
func (w *WikiFS) Rename(oldPath, newPath string, done func(error)) {
	w.single(files.BatchOp{Kind: files.BatchRename, Path: oldPath, NewPath: newPath}, done)
}

func (w *WikiFS) single(op files.BatchOp, done func(error)) {
	w.WriteBatch([]files.BatchOp{op}, func(r files.BatchResult) { done(r.Err) })
}

// WriteBatch implements files.Batcher with one wiki.save_many call into the
// current draft: everything lands or nothing does.
//
// A write is based on the version the host read at that draft; a page it never
// read is sent as a create, so an existing page is refused as stale rather than
// overwritten. A remove is based on the version the host read, and for a page
// it never read on the version read just before the save, so a change landing
// in between is refused. A rename writes the page's latest source at the new
// path and removes the old one; if the host's copy was older than that source,
// the new path keeps the old base, so saving that copy is refused. A folder
// rename or remove covers every page and data file beneath it, folder pages
// included. Only those move: a move that would break an image address is refused with
// ErrImagesNotMoved, one of a signed page with ErrSigned, and other files in a
// moved folder stay where they are. A moved page's comments go with it.
//
// **On error:** ErrNoDraft (nothing sent), ErrNotPage, ErrNotUTF8,
// fs.ErrNotExist, fs.ErrExist, *StaleError, *MovedError, *InvalidError, or a
// transport or *PluginError failure. PathErrs names the ops at fault, when
// known.
func (w *WikiFS) WriteBatch(ops []files.BatchOp, done func(files.BatchResult)) {
	w.writeBatch(w.Draft(), ops, nil, func(r files.BatchResult, _ SaveResult) { done(r) })
}

// writeBatch is WriteBatch into draft, with the changes to the pages' reviews.
func (w *WikiFS) writeBatch(draft files.Ref, ops []files.BatchOp, reviews map[string]ReviewUpdate, done func(files.BatchResult, SaveResult)) {
	ops = slices.Clone(ops)
	for i := range ops {
		ops[i].Data = bytes.Clone(ops[i].Data)
	}
	w.mu.Lock()
	message := w.message
	w.mu.Unlock()
	msg := ""
	if message != nil {
		msg = strings.TrimSpace(message(slices.Clone(ops)))
	}
	if msg == "" {
		msg = defaultMessage(ops)
	}

	w.mu.Lock()
	defer w.mu.Unlock()
	refuse := func(res files.BatchResult) {
		w.queue = append(w.queue, func() {
			if res.Err != nil {
				w.errs.Publish(res.Err)
			}
			done(res, SaveResult{})
		})
	}
	if draft == "" {
		refuse(files.BatchResult{Err: ErrNoDraft})
		return
	}
	for _, op := range ops {
		if err := checkOp(op); err != nil {
			refuse(pathFailure(op.Path, err))
			return
		}
	}
	j := &writeJob{conn: w.conn, draft: draft, ops: ops, message: msg, known: map[string]string{}, reviews: map[string]ReviewUpdate{}, done: done}
	for p, u := range reviews {
		j.reviews[cleanPath(p)] = u
	}
	for k, st := range w.pages {
		if k.ref == draft && st.version != "" {
			j.known[k.path] = st.version
		}
	}
	w.jobs = append(w.jobs, j)
	if !w.writing {
		w.writing = true
		go w.drain()
	}
}

// checkOp refuses what is wrong with an op before any request.
func checkOp(op files.BatchOp) error {
	p := cleanPath(op.Path)
	invalid := &fs.PathError{Op: "save", Path: op.Path, Err: fs.ErrInvalid}
	switch op.Kind {
	case files.BatchWrite:
		if !isFilePath(p) {
			return ErrNotPage
		}
		if !utf8.Valid(op.Data) {
			return ErrNotUTF8
		}
	case files.BatchRemove:
		if p == "/" {
			return invalid
		}
	case files.BatchRename:
		n := cleanPath(op.NewPath)
		if p == "/" || n == "/" || strings.HasPrefix(n, p+"/") {
			return invalid
		}
		if isPagePath(p) && !isPagePath(n) || IsGuidePath(p) && !IsGuidePath(n) || IsDataFile(p) && !IsDataFile(n) {
			return ErrNotPage
		}
	default:
		return invalid
	}
	return nil
}

func isPagePath(p string) bool { return strings.HasSuffix(p, Ext(p)) && fileName(p) != "" }

func pathFailure(p string, err error) files.BatchResult {
	return files.BatchResult{Err: err, PathErrs: map[string]error{p: err}}
}

func defaultMessage(ops []files.BatchOp) string {
	if len(ops) != 1 {
		return fmt.Sprintf("Update wiki pages (%d changes)", len(ops))
	}
	op := ops[0]
	name := strings.TrimPrefix(cleanPath(op.Path), "/")
	switch op.Kind {
	case files.BatchRemove:
		return "Delete " + name
	case files.BatchRename:
		return "Rename " + name + " to " + strings.TrimPrefix(cleanPath(op.NewPath), "/")
	}
	return "Update " + name
}

// drain sends queued saves one after another.
func (w *WikiFS) drain() {
	for {
		w.mu.Lock()
		if len(w.jobs) == 0 {
			w.writing = false
			w.mu.Unlock()
			return
		}
		j := w.jobs[0]
		w.jobs = w.jobs[1:]
		w.mu.Unlock()
		w.run(j)
	}
}

// planned is one page's state once the ops so far are applied.
type planned struct {
	owner string // the BatchOp.Path that last touched it
	data  []byte // nil when removed
	// server says the draft holds the page now; base is then its version.
	server  bool
	removed bool
	base    string
	// unverified marks a create the server has not been asked about: if the
	// op that made it is undone here, the save would never check it.
	unverified bool
	// carried marks a rename target: remember is what to keep for it.
	carried  bool
	remember string
	// movedFrom is the FS path this page had before the batch, for the
	// comments that follow it; "" when it is not a move.
	movedFrom string
}

// plan turns a job's ops into one change per page.
type plan struct {
	w       *WikiFS
	j       *writeJob
	pages   map[string]*planned // by FS path
	moved   []files.BatchOp     // pending-folder renames and removes
	renames bool
}

// read is the draft's current copy of the page at FS path p.
func (pl *plan) read(p string) (pageAnswer, error) {
	return pl.w.readPage(pl.j.conn, pl.j.draft, strings.TrimPrefix(p, "/"))
}

// under lists the pages and data files beneath folder dir as the ops so far leave them, both
// folder pages of a folder that has two included. A tree that does not name
// them all (an older plugin's) is completed by asking for each name.
func (pl *plan) under(dir string) ([]string, error) {
	t, err := pl.w.fetchTree(pl.j.conn, pl.j.draft, "", true)
	if err != nil {
		return nil, err
	}
	found := map[string]bool{}
	for _, pg := range t.pages {
		if strings.HasPrefix(pg.Path, dirPrefix(dir)) {
			found[pg.Path] = true
		}
	}
	for _, p := range t.data {
		if strings.HasPrefix(p, dirPrefix(dir)) {
			found[p] = true
		}
	}
	for d := range t.dirs {
		if d != dir && !strings.HasPrefix(d, dirPrefix(dir)) {
			continue
		}
		if s := t.dirs[d].shadowed; s != "" {
			found[s] = true
		}
		names := []string{"_index.md", "index.md"}
		if t.complete {
			names = nil
		}
		for _, name := range names {
			p := path.Join(d, name)
			if found[p] {
				continue
			}
			switch _, err := pl.read(p); {
			case err == nil:
				found[p] = true
			case !pageMissing(err):
				return nil, err
			}
		}
	}
	for p, st := range pl.pages {
		if strings.HasPrefix(p, dirPrefix(dir)) {
			found[p] = !st.removed
		}
	}
	var out []string
	for p, ok := range found {
		if ok {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return out, nil
}

// pendingUnder reports whether dir is, or holds, a pending folder.
func (pl *plan) pendingUnder(dir string) bool {
	pl.w.mu.Lock()
	defer pl.w.mu.Unlock()
	return slices.ContainsFunc(pl.w.folders[pl.j.draft], func(f string) bool {
		return f == dir || strings.HasPrefix(f, dirPrefix(dir))
	})
}

// targets are the files an op on p covers: p itself, or what is in a folder.
func (pl *plan) targets(p string) ([]string, error) {
	if isFilePath(p) {
		if st := pl.pages[p]; st != nil && st.removed {
			return nil, &fs.PathError{Op: "save", Path: p, Err: fs.ErrNotExist}
		}
		return []string{p}, nil
	}
	list, err := pl.under(p)
	if err == nil && len(list) == 0 && !pl.pendingUnder(p) {
		err = &fs.PathError{Op: "save", Path: p, Err: fs.ErrNotExist}
	}
	return list, err
}

// settle checks a create that this batch is about to drop: if the draft holds
// the page after all, the op that wrote it was blind, and is stale.
func (pl *plan) settle(p string, st *planned) error {
	if !st.unverified {
		return nil
	}
	pg, err := pl.read(p)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		st.unverified = false
		return nil
	case err != nil:
		return err
	}
	return &StaleError{Draft: string(pl.j.draft), Files: []StaleFile{{Path: p, CurrentVersion: pg.Version}}}
}

// remove marks page p removed, reading it first when its base is unknown.
func (pl *plan) remove(p, owner string) error {
	st := pl.pages[p]
	if st == nil {
		base := pl.j.known[p]
		if base == "" {
			pg, err := pl.read(p)
			if err != nil {
				return err
			}
			base = pg.Version
		}
		st = &planned{server: true, base: base}
		pl.pages[p] = st
	}
	if err := pl.settle(p, st); err != nil {
		return err
	}
	st.owner, st.data, st.removed, st.carried, st.movedFrom = owner, nil, true, false, ""
	return nil
}

func (pl *plan) write(p, owner string, data []byte) *planned {
	st := pl.pages[p]
	if st == nil {
		st = &planned{base: pl.j.known[p]}
		st.server = st.base != ""
		st.unverified = !st.server
		pl.pages[p] = st
	}
	st.owner, st.data, st.removed, st.carried = owner, data, false, false
	return st
}

// rename moves one page.
func (pl *plan) rename(from, to, owner string) error {
	var data []byte
	var fresh, remember string
	origin := from
	st := pl.pages[from]
	if st != nil {
		data, remember = st.data, st.remember
		if !st.server {
			origin = st.movedFrom
		}
	}
	if st == nil {
		pg, err := pl.read(from)
		if err != nil {
			return err
		}
		data, fresh = []byte(pg.Source), pg.Version
		if k := pl.j.known[from]; k != "" && k != fresh {
			remember = k
		} else if k != "" {
			remember = answered
		}
	} else {
		if err := pl.settle(from, st); err != nil {
			return err
		}
		if !st.carried {
			remember = answered
		}
	}
	if isPagePath(from) && hasSignedBlock(data) {
		return &fs.PathError{Op: "rename", Path: from, Err: ErrSigned}
	}
	if isPagePath(from) && brokenByMove(string(data), strings.TrimPrefix(from, "/"), strings.TrimPrefix(to, "/")) {
		return &fs.PathError{Op: "rename", Path: from, Err: ErrImagesNotMoved}
	}
	if d := pl.pages[to]; d != nil && !d.removed {
		return &fs.PathError{Op: "rename", Path: to, Err: fs.ErrExist}
	}
	switch {
	case st == nil:
		pl.pages[from] = &planned{owner: owner, server: true, base: fresh, removed: true}
	default:
		st.owner, st.data, st.removed, st.carried, st.movedFrom = owner, nil, true, false, ""
	}
	// A new path is a create (base ""), unless this batch removed it first.
	dst := pl.pages[to]
	if dst == nil {
		dst = &planned{unverified: true}
		pl.pages[to] = dst
	}
	dst.owner, dst.data, dst.removed = owner, data, false
	dst.carried, dst.remember, dst.movedFrom = true, remember, origin
	return nil
}

// answered stands for "remember the version the save answers".
const answered = "*"

func (pl *plan) apply(op files.BatchOp) error {
	p := cleanPath(op.Path)
	switch op.Kind {
	case files.BatchWrite:
		data := op.Data
		if data == nil {
			data = []byte{}
		}
		pl.write(p, op.Path, data)
		return nil
	case files.BatchRemove:
		list, err := pl.targets(p)
		if err != nil {
			return err
		}
		for _, f := range list {
			if err := pl.remove(f, op.Path); err != nil {
				return err
			}
		}
	default:
		n := cleanPath(op.NewPath)
		if n == p {
			return nil
		}
		list, err := pl.targets(p)
		if err != nil {
			return err
		}
		if !isFilePath(p) {
			there, err := pl.under(n)
			if err != nil {
				return err
			}
			if len(there) > 0 || pl.pendingUnder(n) {
				return &fs.PathError{Op: "rename", Path: n, Err: fs.ErrExist}
			}
		}
		pl.renames = true
		for _, f := range list {
			if err := pl.rename(f, n+strings.TrimPrefix(f, p), op.Path); err != nil {
				return err
			}
		}
	}
	if !isFilePath(p) {
		pl.moved = append(pl.moved, op)
	}
	return nil
}

type wireFile struct {
	Path   string `json:"path"`
	Source string `json:"source"`
	Base   string `json:"base_version"`
	// MovedFrom makes the page's comments follow it. An older plugin ignores it.
	MovedFrom string `json:"moved_from,omitempty"`
	// Review is a change to the page's comments and suggestions, read at
	// ReviewVersion.
	Review        json.RawMessage `json:"review,omitempty"`
	ReviewVersion string          `json:"review_version,omitempty"`
}

type wireDelete struct {
	Path string `json:"path"`
	Base string `json:"base_version"`
}

type saveAnswer struct {
	Status   string            `json:"status"`
	Draft    string            `json:"draft"`
	Commit   string            `json:"commit"`
	Created  bool              `json:"created"`
	Pushed   bool              `json:"pushed"`
	Versions map[string]string `json:"versions"`
	Stale    []struct {
		Path    string `json:"path"`
		Base    string `json:"base_version"`
		Current string `json:"current_version"`
	} `json:"stale"`
	Head        string                 `json:"head"`
	Reviews     map[string]ReviewState `json:"reviews"`
	ReviewError string                 `json:"review_error"`
	NewErrors   []Finding              `json:"new_errors"`
	Diagnostics []FileFindings         `json:"diagnostics"`
	Counts      Counts                 `json:"counts"`
}

// run performs one job on the worker goroutine.
func (w *WikiFS) run(j *writeJob) {
	pl := &plan{w: w, j: j, pages: map[string]*planned{}}
	for _, op := range j.ops {
		if err := pl.apply(op); err != nil {
			w.fail(j, pathFailure(op.Path, err))
			return
		}
	}
	var writes []wireFile
	var deletes []wireDelete
	for _, p := range slices.Sorted(maps.Keys(pl.pages)) {
		st, rel := pl.pages[p], strings.TrimPrefix(p, "/")
		switch {
		case !st.removed:
			f := wireFile{Path: rel, Source: string(st.data), Base: st.base}
			// The plugin takes only a page that this save deletes.
			if o := pl.pages[st.movedFrom]; o != nil && o.removed && o.server {
				f.MovedFrom = strings.TrimPrefix(st.movedFrom, "/")
			}
			if u, ok := j.reviews[p]; ok {
				f.Review, f.ReviewVersion = u.Review, u.Base
			}
			writes = append(writes, f)
		case st.server:
			deletes = append(deletes, wireDelete{rel, st.base})
		}
	}
	var ans saveAnswer
	if len(writes)+len(deletes) > 0 {
		req := map[string]any{"draft": string(j.draft), "message": j.message, "files": writes, "deletes": deletes}
		if err := w.call(j.conn, "save_many", req, &ans); err != nil {
			w.fail(j, files.BatchResult{Err: err})
			return
		}
		switch ans.Status {
		case "saved":
		case "stale":
			w.fail(j, pl.stale(ans))
			return
		case "moved":
			w.fail(j, files.BatchResult{Err: &MovedError{Draft: ans.Draft, Head: ans.Head}})
			return
		case "invalid":
			w.fail(j, pl.invalid(ans))
			return
		default:
			w.fail(j, files.BatchResult{Err: fmt.Errorf("wiki.save_many: unknown status %q", ans.Status)})
			return
		}
	}
	w.succeed(j, pl, ans)
}

func (w *WikiFS) fail(j *writeJob, res files.BatchResult) {
	w.enqueue(func() {
		w.errs.Publish(res.Err)
		j.done(res, SaveResult{})
	})
}

// opPath is the BatchOp.Path responsible for FS path p, "" when none.
func (pl *plan) opPath(p string) string {
	if st := pl.pages[p]; st != nil {
		return st.owner
	}
	return ""
}

func (pl *plan) stale(ans saveAnswer) files.BatchResult {
	all := &StaleError{Draft: ans.Draft}
	by := map[string]*StaleError{}
	for _, s := range ans.Stale {
		f := StaleFile{Path: "/" + s.Path, BaseVersion: s.Base, CurrentVersion: s.Current}
		all.Files = append(all.Files, f)
		if op := pl.opPath(f.Path); op != "" {
			if by[op] == nil {
				by[op] = &StaleError{Draft: ans.Draft}
			}
			by[op].Files = append(by[op].Files, f)
		}
	}
	res := files.BatchResult{Err: all, PathErrs: map[string]error{}}
	for op, e := range by {
		res.PathErrs[op] = e
	}
	return res
}

func (pl *plan) invalid(ans saveAnswer) files.BatchResult {
	fsPaths(ans.NewErrors, ans.Diagnostics)
	e := &InvalidError{Draft: ans.Draft, Head: ans.Head, NewErrors: ans.NewErrors, Diagnostics: ans.Diagnostics, Counts: ans.Counts}
	by := map[string][]Finding{}
	for _, f := range e.NewErrors {
		if op := pl.opPath(f.Path); op != "" {
			by[op] = append(by[op], f)
			e.ImagesNotMoved = e.ImagesNotMoved || (pl.renames && f.Code == "broken_image")
		}
	}
	res := files.BatchResult{Err: e, PathErrs: map[string]error{}}
	for op, list := range by {
		one := *e
		one.NewErrors = list
		res.PathErrs[op] = &one
	}
	return res
}

// fsPaths turns the answer's repo paths into FS paths.
func fsPaths(errs []Finding, diags []FileFindings) {
	for i := range errs {
		errs[i].Path = "/" + errs[i].Path
	}
	for i := range diags {
		diags[i].Path = "/" + diags[i].Path
		for k := range diags[i].Findings {
			diags[i].Findings[k].Path = diags[i].Path
		}
	}
}

// succeed records an accepted save and announces it. The state changes here, on
// the worker, so the next queued save is based on this one.
func (w *WikiFS) succeed(j *writeJob, pl *plan, ans saveAnswer) {
	result := SaveResult{Draft: ans.Draft, Commit: ans.Commit, Created: ans.Created, Pushed: ans.Pushed,
		Versions: map[string]string{}, Diagnostics: ans.Diagnostics, Counts: ans.Counts, ReviewError: ans.ReviewError, Reviews: map[string]ReviewState{}}
	fsPaths(nil, result.Diagnostics)
	for p, v := range ans.Versions {
		result.Versions["/"+p] = v
	}
	for p, st := range ans.Reviews {
		result.Reviews["/"+p] = st
	}

	w.mu.Lock()
	defer w.mu.Unlock()
	same := j.conn.epoch == w.conn.epoch
	change := files.FSChange{Kind: files.FSChangeReload}
	w.remember(j, pl, ans, result.Versions)
	if same {
		if len(j.ops) == 1 && j.ops[0].Kind == files.BatchWrite {
			p := cleanPath(j.ops[0].Path)
			if st := w.trees[j.draft]; st != nil && st.tree != nil && !IsFolderPage(p) && st.tree.lists(path.Dir(p), p) {
				change = files.FSChange{Kind: files.FSChangeWrite, Path: p}
			}
		}
		w.moveFolders(j.draft, pl)
		w.invalidateLocked(j.draft)
		if len(result.Versions) > 0 {
			w.lastSave = result
		}
	}
	w.queue = append(w.queue, func() {
		if len(result.Versions) > 0 {
			w.saves.Publish(result)
		}
		j.done(files.BatchResult{}, result)
	})
	if same {
		w.publishLocked(j.draft, change)
	}
}

// remember stores the new base of every touched page (unless the server has
// been switched since) and passes it to the saves queued behind this one that
// were based on what this one replaced.
// **Requires:** mu held.
func (w *WikiFS) remember(j *writeJob, pl *plan, ans saveAnswer, versions map[string]string) {
	for p, st := range pl.pages {
		v, touched := versions[p]
		if !touched {
			continue
		}
		keep := v
		if st.carried && st.remember != answered {
			keep = st.remember
		}
		if j.conn.epoch == w.conn.epoch {
			w.seq++
			w.pages[pageKey{j.draft, p}] = &pageState{seq: w.seq, data: st.data, removed: st.removed, version: keep, head: ans.Commit}
		}
		for _, q := range w.jobs {
			if q.conn.epoch != j.conn.epoch || q.draft != j.draft || q.known[p] != j.known[p] {
				continue
			}
			if keep == "" {
				delete(q.known, p)
			} else {
				q.known[p] = keep
			}
		}
	}
}

// moveFolders applies a save to the pending folders: a written page makes its
// folders real, and folder renames and removes carry the pending ones along.
// **Requires:** mu held.
func (w *WikiFS) moveFolders(draft files.Ref, pl *plan) {
	list := w.folders[draft]
	for _, op := range pl.moved {
		p := cleanPath(op.Path)
		var out []string
		for _, f := range list {
			switch {
			case f != p && !strings.HasPrefix(f, p+"/"):
				out = append(out, f)
			case op.Kind == files.BatchRename:
				out = append(out, cleanPath(op.NewPath)+strings.TrimPrefix(f, p))
			}
		}
		list = out
	}
	w.folders[draft] = slices.DeleteFunc(list, func(f string) bool {
		for p, st := range pl.pages {
			if !st.removed && strings.HasPrefix(p, f+"/") {
				return true
			}
		}
		return false
	})
}
