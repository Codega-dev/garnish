package gqlsource

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/ricochet2200/glimmer/inputs"
)

// fakeBackend records mutations and serves fetch data, with per-key
// error injection. All methods are mutex-guarded: Flush calls them from
// its own goroutine while tests drive staging from the test goroutine.
type fakeBackend struct {
	mu      sync.Mutex
	creates []map[string]any
	updates []fakeUpdate
	deletes []string
	fetches int
	errOn   map[string]error
	data    map[string]map[string]any
	created []string
}

type fakeUpdate struct {
	id     string
	fields map[string]any
}

func newFakeBackend() *fakeBackend {
	return &fakeBackend{errOn: map[string]error{}, data: map[string]map[string]any{}}
}

func (f *fakeBackend) Create(ctx context.Context, fields map[string]any) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	cp := map[string]any{}
	for k, v := range fields {
		cp[k] = v
	}
	f.creates = append(f.creates, cp)
	id := fmt.Sprintf("srv-%d", len(f.created))
	f.created = append(f.created, id)
	return id, nil
}

func (f *fakeBackend) Update(ctx context.Context, id string, fields map[string]any) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err, ok := f.errOn["update:"+id]; ok {
		return err
	}
	cp := map[string]any{}
	for k, v := range fields {
		cp[k] = v
	}
	f.updates = append(f.updates, fakeUpdate{id: id, fields: cp})
	if f.data[id] == nil {
		f.data[id] = map[string]any{}
	}
	for k, v := range fields {
		f.data[id][k] = v
	}
	return nil
}

func (f *fakeBackend) Delete(ctx context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err, ok := f.errOn["delete:"+id]; ok {
		return err
	}
	f.deletes = append(f.deletes, id)
	return nil
}

func (f *fakeBackend) Fetch(ctx context.Context) (map[string]map[string]any, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.fetches++
	if err, ok := f.errOn["fetch"]; ok {
		return nil, err
	}
	out := map[string]map[string]any{}
	for k, row := range f.data {
		cp := map[string]any{}
		for f2, v := range row {
			cp[f2] = v
		}
		out[k] = cp
	}
	return out, nil
}

func (f *fakeBackend) counts() (creates, updates, deletes int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.creates), len(f.updates), len(f.deletes)
}

// testDeps wires staging to a fake backend: columns name/role, keys by
// node label (proving KeyOf injectability — production binds RowKeyOf).
func testDeps(be *fakeBackend) Deps {
	return Deps{
		Fields: []string{"name", "role"},
		KeyOf:  func(n *inputs.TreeNode) string { return n.Label },
		Create: be.Create,
		Update: be.Update,
		Delete: be.Delete,
		Fetch:  be.Fetch,
	}
}

func testNode(key string, texts []string, record map[string]any) *inputs.TreeNode {
	return &inputs.TreeNode{Label: key, Texts: texts, Record: record}
}

func flushSync(t *testing.T, s *Staging) FlushResult {
	t.Helper()
	ch := make(chan FlushResult, 1)
	s.Flush(context.Background(), func(r FlushResult) { ch <- r })
	select {
	case res := <-ch:
		return res
	case <-time.After(10 * time.Second):
		t.Fatal("flush hung")
		return FlushResult{}
	}
}

// Updates merge per row: two edits to one row are one intent, and the
// optimistic patch lands on record and visible text together.
func TestStagingUpdateMerges(t *testing.T) {
	be := newFakeBackend()
	s := NewStaging(testDeps(be))
	n := testNode("r1", []string{"r1", "dev"}, map[string]any{"name": "r1", "role": "dev"})
	s.UpdateCell(n, 1, "ops")
	s.UpdateCell(n, 0, "r1x")
	if !s.HasPending() || s.PendingCount() != 1 {
		t.Fatalf("pending = %v/%d, want one merged intent", s.HasPending(), s.PendingCount())
	}
	if !s.IsDirty("r1") || !s.FieldDirty("r1", "role") || !s.FieldDirty("r1", "name") {
		t.Error("dirty queries miss staged fields")
	}
	if s.FieldDirty("r1", "nope") || s.IsDirty("r2") {
		t.Error("dirty queries report unstaged rows/fields")
	}
	if n.Record["role"] != "ops" || n.Texts[1] != "ops" || n.Label != "r1x" {
		t.Errorf("optimistic patch missing: record=%v texts=%v label=%q", n.Record, n.Texts, n.Label)
	}
	if c, u, d := be.counts(); c+u+d != 0 {
		t.Errorf("staging fired %d mutations, want none", c+u+d)
	}
	if op, ok := s.IntentOp("r1"); !ok || op != OpUpdate {
		t.Errorf("intent op = %v, %v; want update", op, ok)
	}
	if _, ok := s.IntentOp("ghost"); ok {
		t.Error("unstaged row reports an intent")
	}
}

// OnChange fires synchronously after every staging op.
func TestStagingOnChange(t *testing.T) {
	be := newFakeBackend()
	ticks := 0
	d := testDeps(be)
	d.OnChange = func() { ticks++ }
	s := NewStaging(d)
	n := testNode("r1", []string{"r1", "x"}, map[string]any{"name": "r1"})
	s.UpdateCell(n, 1, "y")
	s.InsertRow([]string{"a", "b"}, nil)
	s.DeleteRow(testNode("r2", nil, nil))
	if ticks != 3 {
		t.Errorf("ticks = %d, want 3 (update, insert, delete)", ticks)
	}
	s.Discard()
	if ticks != 4 {
		t.Errorf("ticks = %d, want discard to tick", ticks)
	}
}

// Guard rails mirror the emitted immediate Mutator: bad columns,
// unmapped fields, nil nodes, and blank drafts never stage.
func TestStagingIgnoredEdits(t *testing.T) {
	be := newFakeBackend()
	d := testDeps(be)
	d.Fields = []string{"name", ""}
	s := NewStaging(d)
	n := testNode("r1", []string{"r1"}, map[string]any{"name": "r1"})
	s.UpdateCell(nil, 0, "x")
	s.UpdateCell(n, -1, "x")
	s.UpdateCell(n, 5, "x")
	s.UpdateCell(n, 1, "x") // unmapped field
	if s.HasPending() {
		t.Error("guarded edits staged intents")
	}
	fired := false
	s.InsertRow([]string{"", "  "}, func(ok bool) { fired = true })
	if !fired {
		t.Error("blank draft did not fail fast")
	}
	if s.HasPending() {
		t.Error("blank draft staged an intent")
	}
}

// Without KeyOf every key is "" and edits have nowhere to fold: they
// are ignored, documenting that KeyOf is required for updates.
func TestStagingNeedsKeyOf(t *testing.T) {
	be := newFakeBackend()
	d := testDeps(be)
	d.KeyOf = nil
	s := NewStaging(d)
	s.UpdateCell(testNode("r1", []string{"r1"}, nil), 0, "x")
	if s.HasPending() {
		t.Error("keyless update staged without KeyOf")
	}
}

// Keyless nodes fold into the single open create (fixing a typo in a
// just-typed draft); with zero or several open creates they are dropped.
func TestStagingKeylessFoldsIntoSingleCreate(t *testing.T) {
	be := newFakeBackend()
	s := NewStaging(testDeps(be))
	s.InsertRow([]string{"n1", "r1"}, nil)
	s.UpdateCell(testNode("", nil, nil), 1, "r2")
	if s.PendingCount() != 1 {
		t.Fatalf("pending = %d, want the folded single intent", s.PendingCount())
	}
	res := flushSync(t, s)
	if len(res.Applied) != 1 {
		t.Fatalf("applied = %v, want the merged create", res.Applied)
	}
	be.mu.Lock()
	got := be.creates[0]["role"]
	be.mu.Unlock()
	if got != "r2" {
		t.Errorf("created role = %v, want folded r2", got)
	}

	s2 := NewStaging(testDeps(newFakeBackend()))
	s2.InsertRow([]string{"a", "b"}, nil)
	s2.InsertRow([]string{"c", "d"}, nil)
	s2.UpdateCell(testNode("", nil, nil), 0, "x")
	if s2.PendingCount() != 2 {
		t.Errorf("ambiguous keyless edit folded: pending = %d, want 2", s2.PendingCount())
	}
}

// Update onto a staged delete is moot; delete wins and stays.
func TestStagingUpdateOntoDeleteDropped(t *testing.T) {
	be := newFakeBackend()
	s := NewStaging(testDeps(be))
	n := testNode("r1", []string{"r1", "x"}, map[string]any{"name": "r1"})
	s.DeleteRow(n)
	s.UpdateCell(n, 1, "y")
	if op, _ := s.IntentOp("r1"); op != OpDelete {
		t.Errorf("op = %v, want delete to win", op)
	}
	res := flushSync(t, s)
	if len(res.Applied) != 1 {
		t.Errorf("applied = %v, want just the delete", res.Applied)
	}
	if c, u, d := be.counts(); u != 0 || d != 1 || c != 0 {
		t.Errorf("mutations c/u/d = %d/%d/%d, want 0/0/1", c, u, d)
	}
}

// Create+delete cancels out entirely: nothing fires, done fails fast so
// the Tree drops its optimistic row.
func TestStagingCreateDeleteCancels(t *testing.T) {
	be := newFakeBackend()
	s := NewStaging(testDeps(be))
	fired := make(chan bool, 1)
	s.InsertRow([]string{"n1", "r1"}, func(ok bool) { fired <- ok })
	if !s.HasPending() {
		t.Fatal("create did not stage")
	}
	// Cancel through a keyless node, as a page resolving a draft label
	// would: the single open create folds away.
	s.StageDelete(testNode("", nil, nil))
	select {
	case ok := <-fired:
		if ok {
			t.Error("cancelled create reported success")
		}
	default:
		t.Fatal("cancel did not release the held done")
	}
	if s.HasPending() {
		t.Fatal("cancelled create left buffered")
	}
	res := flushSync(t, s)
	if len(res.Applied) != 0 {
		t.Errorf("applied = %v, want nothing sent", res.Applied)
	}
	if c, u, d := be.counts(); c+u+d != 0 {
		t.Errorf("fired %d mutations for a cancelled create", c+u+d)
	}
}

// InsertRow holds done until flush (true) or discard (false): the Tree
// keeps its optimistic pending row meanwhile.
func TestStagingInsertHoldsDone(t *testing.T) {
	be := newFakeBackend()
	s := NewStaging(testDeps(be))
	doneCh := make(chan bool, 1)
	s.InsertRow([]string{"n1", "dev"}, func(ok bool) { doneCh <- ok })
	select {
	case <-doneCh:
		t.Fatal("done fired at stage time; must hold until flush/discard")
	default:
	}
	if len(s.PendingCreates()) != 1 || !IsTempKey(s.PendingCreates()[0]) {
		t.Errorf("pending creates = %v, want one temp key", s.PendingCreates())
	}
	res := flushSync(t, s)
	select {
	case ok := <-doneCh:
		if !ok {
			t.Error("done fired false on successful flush")
		}
	default:
		t.Fatal("done not fired by flush")
	}
	if len(res.Created) != 1 {
		t.Fatalf("created = %v, want the temp→real mapping", res.Created)
	}
	for temp, real := range res.Created {
		if !IsTempKey(temp) || real == "" {
			t.Errorf("mapping %q→%q malformed", temp, real)
		}
	}
	if s.HasPending() {
		t.Error("buffer not cleared after successful flush")
	}
	if c, _, _ := be.counts(); c != 1 {
		t.Errorf("creates = %d, want 1", c)
	}
	be.mu.Lock()
	fields := be.creates[0]
	be.mu.Unlock()
	if fields["name"] != "n1" || fields["role"] != "dev" {
		t.Errorf("created fields = %v, want name/role", fields)
	}
}

// Flush is sequential and stops on first error: later intents stay
// buffered with their dones un-fired, and the failure is named.
func TestStagingFlushStopsOnError(t *testing.T) {
	be := newFakeBackend()
	be.errOn["update:b"] = errors.New("boom")
	// Revalidation must pass for the error path to exercise mutations:
	// seed server state at the staged bases.
	be.data["a"] = map[string]any{"name": "a", "role": "x"}
	be.data["b"] = map[string]any{"name": "b", "role": "x"}
	be.data["c"] = map[string]any{"name": "c", "role": "x"}
	s := NewStaging(testDeps(be))
	s.UpdateCell(testNode("a", []string{"a", "x"}, map[string]any{"name": "a"}), 1, "y")
	s.UpdateCell(testNode("b", []string{"b", "x"}, map[string]any{"name": "b"}), 1, "y")
	s.UpdateCell(testNode("c", []string{"c", "x"}, map[string]any{"name": "c"}), 1, "y")
	res := flushSync(t, s)
	if res.FailedKey != "b" || res.FailedErr == nil {
		t.Errorf("failure = %q/%v, want b/boom", res.FailedKey, res.FailedErr)
	}
	if len(res.Applied) != 1 || res.Applied[0] != "a" {
		t.Errorf("applied = %v, want just a", res.Applied)
	}
	be.mu.Lock()
	updated := map[string]bool{}
	for _, u := range be.updates {
		updated[u.id] = true
	}
	be.mu.Unlock()
	if !updated["a"] || updated["c"] {
		t.Errorf("sent = %v, want only a attempted", updated)
	}
	if s.PendingCount() != 2 {
		t.Errorf("pending = %d, want b and c kept", s.PendingCount())
	}
}

// A fetch failure aborts before anything is sent; the buffer is intact.
func TestStagingFetchErrorAborts(t *testing.T) {
	be := newFakeBackend()
	be.errOn["fetch"] = errors.New("down")
	s := NewStaging(testDeps(be))
	s.UpdateCell(testNode("a", []string{"a", "x"}, map[string]any{"name": "a"}), 1, "y")
	res := flushSync(t, s)
	if res.FailedErr == nil || res.FailedKey != "" {
		t.Errorf("result = %+v, want fetch error with empty key", res)
	}
	if len(res.Applied) != 0 {
		t.Errorf("applied = %v, want nothing sent", res.Applied)
	}
	if !s.HasPending() {
		t.Error("buffer cleared by aborted flush")
	}
	if c, u, d := be.counts(); c+u+d != 0 {
		t.Errorf("fired %d mutations despite fetch failure", c+u+d)
	}
}

// Revalidation: disjoint fields merge, moved fields skip with a surfaced
// conflict, already-applied fields count silently.
func TestStagingConflicts(t *testing.T) {
	be := newFakeBackend()
	// Server moved role (dev→lead) after staging; title untouched.
	// Separate name and label here: renaming col 0 would move a
	// label-derived key, so the third field carries the merge case.
	be.data["r1"] = map[string]any{"name": "r1", "role": "lead", "title": "t0"}
	d := testDeps(be)
	d.Fields = []string{"name", "role", "title"}
	s := NewStaging(d)
	n := testNode("r1", []string{"r1", "dev", "t0"}, map[string]any{"name": "r1", "role": "dev", "title": "t0"})
	s.UpdateCell(n, 1, "ops") // moved underneath: conflict
	s.UpdateCell(n, 2, "t2")  // unmoved: merges
	res := flushSync(t, s)
	be.mu.Lock()
	var sent map[string]any
	for _, u := range be.updates {
		if u.id == "r1" {
			sent = u.fields
		}
	}
	be.mu.Unlock()
	if len(sent) != 1 || sent["title"] != "t2" {
		t.Errorf("sent = %v, want only the mergeable title", sent)
	}
	if len(res.Skipped) != 1 {
		t.Fatalf("skipped = %+v, want the role conflict", res.Skipped)
	}
	c := res.Skipped[0]
	if c.Key != "r1" || c.Field != "role" || c.Base != "dev" || c.Server != "lead" || c.Staged != "ops" {
		t.Errorf("conflict = %+v, want base dev/server lead/staged ops", c)
	}
	if got := s.Conflicts(); len(got) != 1 {
		t.Errorf("Conflicts() = %v, want the surfaced conflict", got)
	}
	if s.HasPending() {
		t.Error("conflict-spent intent left buffered")
	}

	// Server already equals staged: idempotent win, nothing sent.
	be2 := newFakeBackend()
	be2.data["r2"] = map[string]any{"name": "same"}
	s2 := NewStaging(testDeps(be2))
	n2 := testNode("r2", []string{"old"}, map[string]any{"name": "old"})
	s2.UpdateCell(n2, 0, "same")
	res2 := flushSync(t, s2)
	if len(res2.Applied) != 1 || len(res2.Skipped) != 0 {
		t.Errorf("idempotent result = %+v, want applied, no skips", res2)
	}
	if _, u, _ := be2.counts(); u != 0 {
		t.Error("mutation sent for an already-applied value")
	}
}

// Without Fetch there is no revalidation: everything sends, same as
// immediate mode batched.
func TestStagingNoFetchSendsAll(t *testing.T) {
	be := newFakeBackend()
	d := testDeps(be)
	d.Fetch = nil
	s := NewStaging(d)
	s.UpdateCell(testNode("r1", []string{"r1", "x"}, map[string]any{"name": "r1"}), 1, "y")
	res := flushSync(t, s)
	if len(res.Applied) != 1 || len(res.Skipped) != 0 {
		t.Errorf("result = %+v, want applied, no skips", res)
	}
	if _, u, _ := be.counts(); u != 1 {
		t.Error("update not sent without fetch")
	}
}

// Missing mutation funcs fail gracefully at flush, never panic.
func TestStagingMissingFuncs(t *testing.T) {
	d := testDeps(newFakeBackend())
	d.Create, d.Update, d.Delete = nil, nil, nil
	d.Fetch = nil
	s := NewStaging(d)
	s.InsertRow([]string{"a", "b"}, nil)
	s.UpdateCell(testNode("r1", []string{"r1"}, nil), 0, "x")
	s.DeleteRow(testNode("r2", nil, nil))
	res := flushSync(t, s)
	if res.FailedErr == nil || res.FailedKey == "" {
		t.Errorf("result = %+v, want a named failure", res)
	}
}

// Discard clears the buffer, fails held dones (Tree drops optimistic
// rows), and ticks. Reload-after is the page's job.
func TestStagingDiscard(t *testing.T) {
	be := newFakeBackend()
	ticks := 0
	d := testDeps(be)
	d.OnChange = func() { ticks++ }
	s := NewStaging(d)
	fired := false
	s.InsertRow([]string{"a", "b"}, func(ok bool) { fired = ok })
	s.UpdateCell(testNode("r1", []string{"r1"}, nil), 0, "x")
	if !s.HasPending() || s.PendingCount() != 2 {
		t.Fatal("setup did not stage")
	}
	s.Discard()
	if s.HasPending() || s.PendingCount() != 0 || s.IsDirty("r1") {
		t.Error("discard left buffered state")
	}
	if fired {
		t.Error("discarded done fired true")
	}
	// fired is false only if the callback ran; check it ran at all via tick.
	if ticks != 3 {
		t.Errorf("ticks = %d, want 2 stages + discard", ticks)
	}
	if c, u, _ := be.counts(); c+u != 0 {
		t.Errorf("discard fired %d mutations", c+u)
	}
	if len(s.Conflicts()) != 0 {
		t.Errorf("Conflicts() = %v, want empty", s.Conflicts())
	}
}

// Reapply re-patches staged values over reloaded nodes without moving
// the baseline: a server move after staging still conflicts against the
// original base, not the refresh.
func TestStagingReapply(t *testing.T) {
	be := newFakeBackend()
	be.data["r1"] = map[string]any{"name": "r1", "role": "lead"}
	s := NewStaging(testDeps(be))
	n := testNode("r1", []string{"r1", "dev"}, map[string]any{"name": "r1", "role": "dev"})
	s.UpdateCell(n, 1, "ops")

	tree := inputs.NewTree("t")
	fresh := testNode("r1", []string{"r1", "lead"}, map[string]any{"name": "r1", "role": "lead"})
	tree.SetRoot(&inputs.TreeNode{Label: "root", Expanded: true, Children: []*inputs.TreeNode{fresh}})
	s.Reapply(tree)
	if fresh.Texts[1] != "ops" || fresh.Record["role"] != "ops" {
		t.Errorf("reapply missed: texts=%v record=%v", fresh.Texts, fresh.Record)
	}
	// The server moved role dev→lead after staging: conflict stands
	// against the original dev base.
	res := flushSync(t, s)
	if len(res.Skipped) != 1 || res.Skipped[0].Base != "dev" || res.Skipped[0].Server != "lead" {
		t.Errorf("skipped = %+v, want the dev/lead conflict", res.Skipped)
	}
}

// Reapply on a tree without staged keys is a no-op, and nil-safe.
func TestStagingReapplyNoop(t *testing.T) {
	s := NewStaging(testDeps(newFakeBackend()))
	s.Reapply(nil)
	tree := inputs.NewTree("t2")
	tree.SetRoot(&inputs.TreeNode{Label: "root", Children: []*inputs.TreeNode{testNode("r9", []string{"r9"}, nil)}})
	s.Reapply(tree) // no intent: nothing patched, no crash
	if len(s.Conflicts()) != 0 {
		t.Error("noop reapply recorded conflicts")
	}
}

// Temp keys are unique per insert and recognizable.
func TestStagingTempKeys(t *testing.T) {
	s := NewStaging(testDeps(newFakeBackend()))
	s.InsertRow([]string{"a", "b"}, nil)
	s.InsertRow([]string{"c", "d"}, nil)
	keys := s.PendingCreates()
	if len(keys) != 2 || keys[0] == keys[1] {
		t.Fatalf("temp keys = %v, want two distinct", keys)
	}
	for _, k := range keys {
		if !IsTempKey(k) || IsTempKey("srv-1") {
			t.Errorf("IsTempKey(%q) wrong", k)
		}
	}
	if op, ok := s.IntentOp(keys[0]); !ok || op != OpCreate {
		t.Errorf("intent op = %v, %v; want create", op, ok)
	}
}

// Empty flush resolves immediately with nothing applied.
func TestStagingFlushEmpty(t *testing.T) {
	be := newFakeBackend()
	s := NewStaging(testDeps(be))
	res := flushSync(t, s)
	if len(res.Applied) != 0 || len(res.Created) != 0 || res.FailedErr != nil {
		t.Errorf("empty flush = %+v, want clean empty", res)
	}
	if c, u, d := be.counts(); c+u+d != 0 {
		t.Error("empty flush fired mutations")
	}
}

// A second Flush while one is in flight is rejected, not queued.
func TestStagingFlushConcurrentRejected(t *testing.T) {
	release := make(chan struct{})
	firstStarted := make(chan struct{})
	be := newFakeBackend()
	d := testDeps(be)
	origCreate := be.Create
	d.Create = func(ctx context.Context, fields map[string]any) (string, error) {
		close(firstStarted)
		<-release
		return origCreate(ctx, fields)
	}
	s := NewStaging(d)
	s.InsertRow([]string{"a", "b"}, nil)
	resCh := make(chan FlushResult, 1)
	s.Flush(context.Background(), func(r FlushResult) { resCh <- r })
	<-firstStarted
	second := flushSync(t, s)
	if second.FailedErr == nil {
		t.Error("concurrent flush accepted; want rejection")
	}
	close(release)
	select {
	case res := <-resCh:
		if len(res.Applied) != 1 {
			t.Errorf("first flush applied = %v, want the create", res.Applied)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("first flush hung")
	}
}

// Delete flushes through Remove and clears the intent.
func TestStagingDeleteFlush(t *testing.T) {
	be := newFakeBackend()
	s := NewStaging(testDeps(be))
	s.DeleteRow(testNode("r1", nil, nil))
	if op, ok := s.IntentOp("r1"); !ok || op != OpDelete {
		t.Fatalf("intent = %v, %v; want delete", op, ok)
	}
	if s.FieldDirty("r1", "name") {
		t.Error("delete intent reports field dirt")
	}
	res := flushSync(t, s)
	be.mu.Lock()
	deleted := append([]string(nil), be.deletes...)
	be.mu.Unlock()
	if len(deleted) != 1 || deleted[0] != "r1" {
		t.Errorf("deleted = %v, want [r1]", deleted)
	}
	if len(res.Applied) != 1 || s.HasPending() {
		t.Errorf("result = %+v, pending = %v; want applied and clear", res, s.HasPending())
	}
}

// Positional trees (nil Record) stage against visible text: base from
// Texts, patch grows Texts.
func TestStagingPositionalTree(t *testing.T) {
	be := newFakeBackend()
	s := NewStaging(testDeps(be))
	n := testNode("r1", []string{"r1"}, nil)
	s.UpdateCell(n, 1, "zzz")
	if !s.FieldDirty("r1", "role") {
		t.Fatal("positional edit did not stage")
	}
	if len(n.Texts) != 2 || n.Texts[1] != "zzz" {
		t.Errorf("texts = %v, want grown with zzz", n.Texts)
	}
	be.data["r1"] = map[string]any{"role": "zzz"}
	res := flushSync(t, s)
	if len(res.Applied) != 1 {
		t.Errorf("applied = %v, want idempotent win", res.Applied)
	}
}

// RowMutator conformance: the whole point is tree.Mutator = staging with
// no adapter and no Tree changes. Drive it through the interface.
func TestStagingRowMutatorConformance(t *testing.T) {
	be := newFakeBackend()
	s := NewStaging(testDeps(be))
	var m interface {
		InsertRow(cells []string, done func(ok bool))
		UpdateCell(node *inputs.TreeNode, col int, text string)
		DeleteRow(node *inputs.TreeNode)
	} = s
	n := testNode("r1", []string{"r1", "x"}, map[string]any{"name": "r1"})
	m.UpdateCell(n, 1, "y")
	m.DeleteRow(n)
	if op, _ := s.IntentOp("r1"); op != OpDelete {
		t.Errorf("op = %v, want delete to win over the staged update", op)
	}
	done := make(chan bool, 1)
	m.InsertRow([]string{"a", "b"}, func(ok bool) { done <- ok })
	res := flushSync(t, s)
	if len(res.Applied) != 2 {
		t.Errorf("applied = %v, want delete + create", res.Applied)
	}
	select {
	case ok := <-done:
		if !ok {
			t.Error("create done false on success")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("create done hung")
	}
}
