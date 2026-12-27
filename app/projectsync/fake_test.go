package projectsync

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"example.com/garnish/internal/fakeomni"
)

// fakeRepo is the server: git's commits, drafts and merges as far as the git
// plugin shows them, in memory. Two sides that changed one file always conflict
// in it, where git would try to merge the lines. Moved files are followed as git does it.
type fakeRepo struct {
	mu      sync.Mutex
	blobs   map[string][]byte
	commits map[string]*fakeCommit
	trunk   string
	drafts  map[string]string // head by id
	n       int
	born    map[string]int // when a draft was made; their names are random
	budget  int            // bytes one ReadMany answers
	tooBig  int            // files above this are TooLarge in ReadMany
	most    int            // bytes of content one Commit takes, 0 for any number
	calls   map[string]int // by method
	logs    int            // commits one Log answers, 0 for as many as asked
	old     bool           // it serves no git.contains and no guarded delete
	stuck   bool           // a publish could not be taken back, and nobody can publish any more
	// discarded is told of a draft that is deleted, and of all that was in it.
	discarded func(draft, text string)
	norm      func(path string, b []byte) []byte
}

type fakeCommit struct {
	tree    map[string]string
	parents []string
	n       int // newer ones have more
	subject string
}

func newFakeRepo(files map[string]string) *fakeRepo {
	r := &fakeRepo{blobs: map[string][]byte{}, commits: map[string]*fakeCommit{}, drafts: map[string]string{}, born: map[string]int{},
		budget: 1 << 20, tooBig: 1 << 20, calls: map[string]int{}}
	tree := map[string]string{}
	for p, s := range files {
		tree[p] = r.blob([]byte(s))
	}
	r.trunk = r.commit(tree)
	return r
}

func (r *fakeRepo) blob(b []byte) string {
	v := Version(b)
	r.blobs[v] = slices.Clone(b)
	return v
}

func (r *fakeRepo) commit(tree map[string]string, parents ...string) string {
	r.n++
	id := Version([]byte(fmt.Sprint("commit", r.n)))
	r.commits[id] = &fakeCommit{tree: tree, parents: parents, n: r.n, subject: "somebody's"}
	return id
}

func (r *fakeRepo) head(draft string) (string, error) {
	if draft == "" {
		return r.trunk, nil
	}
	h, ok := r.drafts[draft]
	if !ok {
		return "", &RemoteError{Op: "fake", Kind: ErrDraftGone, Message: "unknown worktree " + draft}
	}
	return h, nil
}

// files is the content of a draft.
func (r *fakeRepo) files(draft string) map[string]string {
	r.mu.Lock()
	defer r.mu.Unlock()
	h, err := r.head(draft)
	if err != nil {
		return nil
	}
	out := map[string]string{}
	for p, v := range r.commits[h].tree {
		out[p] = string(r.blobs[v])
	}
	return out
}

// ids are the drafts in the order they were made.
func (r *fakeRepo) ids() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.SortedFunc(maps.Keys(r.drafts), func(a, b string) int { return r.born[a] - r.born[b] })
}

// emptyFile is the content for push that makes an empty file.
const emptyFile = "\x00empty"

// push is a commit by somebody else. An empty content removes the file.
func (r *fakeRepo) push(draft string, files map[string]string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	h, err := r.head(draft)
	if err != nil {
		panic(err)
	}
	tree := maps.Clone(r.commits[h].tree)
	for p, s := range files {
		switch s {
		case "":
			delete(tree, p)
		case emptyFile:
			tree[p] = r.blob(nil)
		default:
			tree[p] = r.blob([]byte(s))
		}
	}
	id := r.commit(tree, h)
	if draft == "" {
		r.trunk = id
	} else {
		r.drafts[draft] = id
	}
}

func (r *fakeRepo) ancestors(id string) map[string]bool {
	out, todo := map[string]bool{}, []string{id}
	for len(todo) > 0 {
		c := todo[0]
		todo = todo[1:]
		if !out[c] {
			out[c] = true
			todo = append(todo, r.commits[c].parents...)
		}
	}
	return out
}

func (r *fakeRepo) mergeBase(a, b string) string {
	of := r.ancestors(a)
	todo := []string{b}
	for len(todo) > 0 {
		if of[todo[0]] {
			return todo[0]
		}
		todo = append(todo[1:], r.commits[todo[0]].parents...)
	}
	panic("no merge base")
}

// merge merges main into draft, or the other way round (publishing).
func (r *fakeRepo) merge(draft, main string, publishing bool) (map[string]string, []MainConflict) {
	b, d, m := r.commits[r.mergeBase(main, draft)].tree, r.commits[draft].tree, r.commits[main].tree
	out, found := fakeomni.Merge(b, d, m, func(v string) []byte { return r.blobs[v] }, r.blob)
	var conflicts []MainConflict
	for _, c := range found {
		conflicts = append(conflicts, MainConflict(c))
	}
	// A file and a folder of one name: git moves the file aside, and names it after the
	// side that it is from as that was called in the command.
	folders := map[string]bool{}
	for p := range out {
		eachFolder(p, func(d string) { folders[d] = true })
	}
	for _, p := range slices.Sorted(maps.Keys(out)) {
		if !folders[p] {
			continue
		}
		c, side := MainConflict{Base: b[p]}, "HEAD"
		if out[p] == m[p] {
			c.Main = m[p]
			if !publishing {
				side = main
			}
		} else {
			c.Draft = d[p]
			if publishing {
				side = "draft"
			}
		}
		c.Path = p + "~" + side
		conflicts = slices.DeleteFunc(conflicts, func(c MainConflict) bool { return c.Path == p })
		conflicts = append(conflicts, c)
		delete(out, p)
	}
	return out, conflicts
}

func (r *fakeRepo) list(draft, prefix string) (Listing, error) {
	h, err := r.head(draft)
	if err != nil {
		return Listing{}, err
	}
	l := Listing{Head: h}
	for _, p := range slices.Sorted(maps.Keys(r.commits[h].tree)) {
		if v := r.commits[h].tree[p]; strings.HasPrefix(p, prefix) {
			l.Files = append(l.Files, ListedFile{Path: p, Version: v, Size: int64(len(r.blobs[v]))})
		}
	}
	return l, nil
}

func (r *fakeRepo) readMany(versions []string) (Contents, error) {
	c := Contents{Files: map[string][]byte{}}
	size := 0
	for i, v := range versions {
		b, ok := r.blobs[v]
		switch {
		case !ok:
			c.Unknown = append(c.Unknown, v)
			continue
		case len(b) > r.tooBig:
			c.TooLarge = append(c.TooLarge, v)
			continue
		}
		if size += len(b); size > r.budget && len(c.Files) > 0 {
			c.Rest = slices.Clone(versions[i:])
			break
		}
		c.Files[v] = slices.Clone(b)
	}
	return c, nil
}

func (r *fakeRepo) doCommit(req CommitRequest) (CommitAnswer, error) {
	size := 0
	for _, op := range req.Ops {
		size += len(op.Content)
	}
	if r.most > 0 && size > r.most {
		return CommitAnswer{}, &RemoteError{Op: "commit", Kind: ErrTooLarge}
	}
	draft := req.Draft
	h, err := r.head(draft)
	if err != nil {
		return CommitAnswer{}, err
	}
	if req.ExpectHead != "" && req.ExpectHead != h {
		return CommitAnswer{Status: Moved}, nil
	}
	tree := maps.Clone(r.commits[h].tree)
	for _, op := range req.Ops {
		if tree[op.Path] != op.Base {
			return CommitAnswer{Status: Stale}, nil
		}
		if op.Remove && op.Base == "" {
			return CommitAnswer{}, &RemoteError{Op: "commit", Kind: ErrRefused, Message: "remove " + op.Path + ": no such file"}
		}
	}
	parents := []string{h}
	if req.MergeTrunk != "" {
		if draft == "" || !r.ancestors(r.trunk)[req.MergeTrunk] {
			return CommitAnswer{Status: TrunkMoved}, nil
		}
		if len(req.Ops) == 0 && r.ancestors(h)[req.MergeTrunk] {
			return CommitAnswer{Status: Committed, Draft: draft, Commit: h}, nil // nothing to merge
		}
		merged, conflicts := r.merge(h, req.MergeTrunk, false)
		for _, c := range conflicts {
			if !slices.ContainsFunc(req.Ops, func(o Op) bool { return o.Path == c.Path }) {
				return CommitAnswer{Status: Conflicted, Trunk: req.MergeTrunk, Files: conflicts}, nil
			}
		}
		tree = merged
		parents = append(parents, req.MergeTrunk)
	}
	if draft == "" {
		if req.NewDraft == "" {
			panic("a draft without a name")
		}
		draft = req.NewDraft
		for i := 2; r.drafts[draft] != ""; i++ {
			draft = fmt.Sprintf("%s-%d", req.NewDraft, i)
		}
	}
	if r.born[draft] == 0 {
		r.born[draft] = r.n
	}
	ans := CommitAnswer{Status: Committed, Draft: draft, Versions: map[string]string{}}
	for _, op := range req.Ops {
		if op.Remove {
			delete(tree, op.Path)
			ans.Versions[op.Path] = ""
			continue
		}
		for p := range tree {
			if strings.HasPrefix(p, op.Path+"/") || strings.HasPrefix(op.Path, p+"/") {
				return CommitAnswer{}, &RemoteError{Op: "commit", Kind: ErrRefused, Message: "write: a file and a folder of one name"}
			}
		}
		b := op.Content
		if r.norm != nil {
			b = r.norm(op.Path, b)
		}
		tree[op.Path] = r.blob(b)
		ans.Versions[op.Path] = tree[op.Path]
	}
	ans.Commit = r.commit(tree, parents...)
	r.commits[ans.Commit].subject = req.Message
	r.drafts[draft] = ans.Commit
	return ans, nil
}

// history is git log -n limit -- path: of a merge that is the same as one side in path,
// only that side is followed.
func (r *fakeRepo) history(draft, path string, limit int) ([]LoggedCommit, error) {
	h, err := r.head(draft)
	if err != nil {
		return nil, err
	}
	at := func(id string) string {
		var sb strings.Builder
		tree := r.commits[id].tree
		for _, p := range slices.Sorted(maps.Keys(tree)) {
			if path == "." || p == path || strings.HasPrefix(p, path+"/") {
				fmt.Fprintln(&sb, p, tree[p])
			}
		}
		return sb.String()
	}
	var out []LoggedCommit
	todo, seen := []string{h}, map[string]bool{}
	for len(todo) > 0 && len(out) < limit {
		id := slices.MaxFunc(todo, func(a, b string) int { return r.commits[a].n - r.commits[b].n })
		todo = slices.DeleteFunc(todo, func(s string) bool { return s == id })
		if seen[id] {
			continue
		}
		seen[id] = true
		c := r.commits[id]
		same := slices.IndexFunc(c.parents, func(p string) bool { return at(p) == at(id) })
		if same >= 0 {
			todo = append(todo, c.parents[same])
			continue
		}
		if todo = append(todo, c.parents...); len(c.parents) > 0 || at(id) != "" {
			out = append(out, LoggedCommit{ID: id, Subject: c.subject})
		}
	}
	return out, nil
}

func (r *fakeRepo) changes(draft string) ([]DraftChange, error) {
	h, err := r.head(draft)
	if err != nil {
		return nil, err
	}
	b, d := r.commits[r.mergeBase(r.trunk, h)].tree, r.commits[h].tree
	all := maps.Clone(b)
	maps.Copy(all, d)
	var out []DraftChange
	for p := range all {
		if b[p] != d[p] {
			out = append(out, DraftChange{Path: p, Old: b[p], New: d[p]})
		}
	}
	return out, nil
}

func (r *fakeRepo) publish(draft, head string) (PublishAnswer, error) {
	h, err := r.head(draft)
	if err != nil {
		return PublishAnswer{}, err
	}
	if h != head {
		return PublishAnswer{Status: Moved}, nil
	}
	if r.stuck {
		return PublishAnswer{}, &RemoteError{Op: "publish", Kind: ErrRefused, Message: "you need to resolve your current index first"}
	}
	tree, conflicts := r.merge(h, r.trunk, true)
	if len(conflicts) > 0 {
		for _, c := range conflicts {
			// As a plugin of before: "git merge --abort" fails when git asks about a file of the
			// draft in a folder that is a file of the main version, and it does not look at that.
			eachFolder(c.Path, func(d string) { r.stuck = r.stuck || c.Draft != "" && r.commits[r.trunk].tree[d] != "" })
		}
		return PublishAnswer{Status: Conflicted, Trunk: r.trunk, Files: conflicts}, nil
	}
	r.trunk = r.commit(tree, r.trunk, h)
	delete(r.drafts, draft)
	return PublishAnswer{Status: Published}, nil
}

// fault is what happens to one call.
type fault int

const (
	fine       fault = iota
	lostAsked        // the request never arrives
	lostAnswer       // it is carried out and the answer never arrives
	denied           // the server says that this person may not
	refused          // the server says that this cannot be done
	hang             // no answer comes before the caller gives up
	lateAsked        // the caller gives up, and it is carried out some calls later
)

// server is where clients meet: a fakeRepo, or a real one (omni_test.go).
type server interface {
	Remote
	files(draft string) map[string]string
	ids() []string // the drafts, oldest first
}

// fakeServer is a fakeRepo as a Remote.
type fakeServer struct{ *fakeRepo }

func locked[T any](r *fakeRepo, method string, fn func() (T, error)) (T, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls[method]++
	return fn()
}

func (r fakeServer) List(_ context.Context, draft, prefix string) (Listing, error) {
	return locked(r.fakeRepo, "List", func() (Listing, error) { return r.list(draft, prefix) })
}

func (r fakeServer) ReadMany(_ context.Context, versions []string) (Contents, error) {
	return locked(r.fakeRepo, "ReadMany", func() (Contents, error) { return r.readMany(versions) })
}

func (r fakeServer) Changes(_ context.Context, draft string) ([]DraftChange, error) {
	return locked(r.fakeRepo, "Changes", func() ([]DraftChange, error) { return r.changes(draft) })
}

func (r fakeServer) Log(_ context.Context, draft, path string, limit int) ([]LoggedCommit, error) {
	return locked(r.fakeRepo, "Log", func() ([]LoggedCommit, error) {
		if r.logs > 0 {
			limit = r.logs
		}
		return r.history(draft, path, limit)
	})
}

func (r fakeServer) Commit(_ context.Context, req CommitRequest) (CommitAnswer, error) {
	return locked(r.fakeRepo, "Commit", func() (CommitAnswer, error) { return r.doCommit(req) })
}

func (r fakeServer) Drafts(context.Context) ([]Draft, error) {
	return locked(r.fakeRepo, "Drafts", func() ([]Draft, error) {
		var out []Draft
		for id := range r.drafts {
			out = append(out, Draft{ID: id, Updated: time.Unix(int64(r.born[id]), 0)})
		}
		return out, nil
	})
}

func (r fakeServer) DeleteDraft(_ context.Context, draft, head string) error {
	_, err := locked(r.fakeRepo, "DeleteDraft", func() (int, error) {
		if r.old {
			return 0, &RemoteError{Op: "fake", Kind: ErrTooOld}
		}
		h, err := r.head(draft)
		if draft == "" {
			err = errors.New("the main version is no draft")
		}
		if err == nil && h != head {
			err = &RemoteError{Op: "fake", Kind: ErrChangedAgain, Message: "it is at " + h}
		}
		if err == nil {
			delete(r.drafts, draft)
			if r.discarded != nil {
				text := ""
				for _, v := range r.commits[h].tree {
					text += string(r.blobs[v]) + "\n"
				}
				r.discarded(draft, text)
			}
		}
		return 0, err
	})
	return err
}

func (r fakeServer) Contains(_ context.Context, commit string) (bool, error) {
	return locked(r.fakeRepo, "Contains", func() (bool, error) {
		if r.old {
			return false, &RemoteError{Op: "fake", Kind: ErrTooOld}
		}
		return r.ancestors(r.trunk)[commit], nil
	})
}

func (r fakeServer) Publish(_ context.Context, draft, head, trunk, _ string) (PublishAnswer, error) {
	return locked(r.fakeRepo, "Publish", func() (PublishAnswer, error) {
		if h, err := r.head(draft); err == nil && h == head && trunk != "" && trunk != r.trunk {
			return PublishAnswer{Status: TrunkMoved, Trunk: r.trunk}, nil
		}
		return r.publish(draft, head)
	})
}

// faulty is one client's way to a Remote.
type faulty struct {
	to       Remote
	fault    func(method string) fault // nil: fine
	during   func(method string)       // runs while a call is out
	hung     func()                    // runs when a call hangs
	err      error                     // answered to everything
	late     []func()
	atDelete func() func() // asked before a draft is deleted; what it answers runs after
	log      func(format string, args ...any)
}

func call[T any](r *faulty, ctx context.Context, method string, fn func(context.Context) (T, error)) (T, error) {
	var zero T
	if ctx.Err() != nil {
		return zero, ctx.Err()
	}
	f := fine
	if r.fault != nil {
		f = r.fault(method)
	}
	if r.err != nil {
		return zero, r.err
	}
	offline := &RemoteError{Op: method, Kind: ErrOffline, Message: "injected"}
	switch f {
	case lostAsked:
		return zero, offline
	case hang:
		if r.hung != nil {
			r.hung()
		}
		<-ctx.Done()
		return zero, ctx.Err()
	case denied:
		return zero, &RemoteError{Op: method, Kind: ErrDenied, Message: "injected"}
	case refused:
		return zero, &RemoteError{Op: method, Kind: ErrRefused, Message: "injected"}
	case lateAsked:
		r.late = append(r.late, func() {
			out, err := fn(context.Background())
			if r.log != nil && method != "List" && method != "ReadMany" {
				r.log("a late %s arrives: %+v, %v", method, out, err)
			}
		})
		return zero, offline
	}
	if r.during != nil {
		r.during(method)
	}
	out, err := fn(ctx)
	if r.during != nil {
		r.during(method)
	}
	if ctx.Err() != nil {
		return zero, ctx.Err()
	}
	if f == lostAnswer {
		return zero, offline
	}
	return out, err
}

// arrive carries out the requests that were late.
func (r *faulty) arrive() {
	late := r.late
	r.late = nil
	for _, fn := range late {
		fn()
	}
}

func (r *faulty) List(ctx context.Context, draft, prefix string) (Listing, error) {
	return call(r, ctx, "List", func(ctx context.Context) (Listing, error) { return r.to.List(ctx, draft, prefix) })
}

func (r *faulty) ReadMany(ctx context.Context, versions []string) (Contents, error) {
	return call(r, ctx, "ReadMany", func(ctx context.Context) (Contents, error) { return r.to.ReadMany(ctx, versions) })
}

func (r *faulty) Changes(ctx context.Context, draft string) ([]DraftChange, error) {
	return call(r, ctx, "Changes", func(ctx context.Context) ([]DraftChange, error) { return r.to.Changes(ctx, draft) })
}

func (r *faulty) Log(ctx context.Context, draft, path string, limit int) ([]LoggedCommit, error) {
	return call(r, ctx, "Log", func(ctx context.Context) ([]LoggedCommit, error) { return r.to.Log(ctx, draft, path, limit) })
}

func (r *faulty) Commit(ctx context.Context, req CommitRequest) (CommitAnswer, error) {
	return call(r, ctx, "Commit", func(ctx context.Context) (CommitAnswer, error) { return r.to.Commit(ctx, req) })
}

func (r *faulty) Drafts(ctx context.Context) ([]Draft, error) {
	return call(r, ctx, "Drafts", func(ctx context.Context) ([]Draft, error) { return r.to.Drafts(ctx) })
}

func (r *faulty) DeleteDraft(ctx context.Context, draft, head string) error {
	deleted := func() {}
	if r.atDelete != nil {
		deleted = r.atDelete()
	}
	_, err := call(r, ctx, "DeleteDraft", func(ctx context.Context) (int, error) {
		err := r.to.DeleteDraft(ctx, draft, head)
		if err == nil {
			deleted()
		}
		return 0, err
	})
	return err
}

func (r *faulty) Contains(ctx context.Context, commit string) (bool, error) {
	return call(r, ctx, "Contains", func(ctx context.Context) (bool, error) { return r.to.Contains(ctx, commit) })
}

func (r *faulty) Publish(ctx context.Context, draft, head, trunk, msg string) (PublishAnswer, error) {
	return call(r, ctx, "Publish", func(ctx context.Context) (PublishAnswer, error) { return r.to.Publish(ctx, draft, head, trunk, msg) })
}
