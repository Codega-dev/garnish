package gqlsource

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/ricochet2200/glimmer/inputs"
)

// Staging buffers row edits as intents instead of firing mutations, so a
// bound tree can collect N changes for review and commit or discard them
// together. It implements inputs.RowMutator with the same three methods,
// so a page opts in by assigning it as the tree's Mutator — the Tree needs
// no changes.
//
// What it does, method by method:
//
//   - UpdateCell stages (key, field, value) and patches the node
//     optimistically (record plus visible text), mirroring the emitted
//     immediate Mutator minus the mutation. No done callback exists on
//     the interface; nothing fires.
//   - InsertRow stages a create under a temp key and HOLDS done: the
//     Tree shows its own optimistic pending row until done fires, which
//     happens at flush (true) or discard (false) — never at stage time.
//   - DeleteRow / StageDelete stages a delete. The row stays visible;
//     pages mark it through IntentOp. (The emitted pattern already routes
//     deletes through tree.OnDelete, which a staged page points here.)
//   - Flush revalidates staged fields against a fresh fetch, folds and
//     sends mutations sequentially, and reports per-row outcomes.
//   - Discard drops the buffer and releases held dones as failures.
//   - Reapply re-patches staged values over freshly reloaded nodes;
//     pages call it after reloads because Watch and Reload rebuild nodes
//     out from under staged edits.
//
// Fold rules (one intent per row, merged eagerly): update+update merges
// fields; update onto a staged create folds into it; update onto a staged
// delete is dropped (the row is going away); create+delete cancels out
// entirely; delete wins over everything else.
//
// Flush semantics: sequential, stop on first mutation error, buffer kept
// for the failed and remaining intents. Conflicts are NOT errors: a field
// the server moved since staging is skipped and surfaced in
// FlushResult.Skipped, disjoint fields merge, and a field already equal
// to the staged value counts as applied. A nil Fetch skips revalidation
// (same exposure as immediate mode, batched).
//
// Threading: the buffer is mutex-guarded, but callers must stage on the
// UI goroutine (node patching touches widgets). Flush runs mutations on
// its own goroutine and fires done there — marshal back to the UI thread
// (pendingUI) before touching widgets, exactly like Insert's async done.
// A second Flush while one is in flight is rejected; Discard bumps the
// generation so an in-flight flush stops after its current mutation
// (already-fired mutations stand — disclosed, see Discard).
//
// Display contract (page recipe): assign tree.Mutator = staging;
// wire tree.OnDelete to staging.DeleteRow; wash dirty rows through
// IsDirty/IntentOp in CellStyleFor; Commit calls Flush then Reload;
// Discard calls staging.Discard then Reload; call Reapply after reloads.
// Temp keys (TempKeyPrefix) never reach the server.
type Staging struct {
	mu sync.Mutex

	fields []string
	keyOf  func(*inputs.TreeNode) string
	create func(ctx context.Context, fields map[string]any) (string, error)
	update func(ctx context.Context, id string, fields map[string]any) error
	remove func(ctx context.Context, id string) error
	fetch  func(ctx context.Context) (map[string]map[string]any, error)
	onTick func()

	order []string
	items map[string]*stagedIntent
	dones map[string][]func(bool)

	conflicts []Conflict
	flushing  bool
	gen       uint64
	temps     uint64
}

// TempKeyPrefix marks client-side keys for not-yet-created rows. Temp
// keys never reach the server; FlushResult.Created maps them to real ids.
const TempKeyPrefix = "staged:new-"

// OpKind is the staged operation for one row.
type OpKind int

const (
	// OpCreate stages an insert under a temp key.
	OpCreate OpKind = iota
	// OpUpdate stages field writes onto a server row.
	OpUpdate
	// OpDelete stages removal of a server row.
	OpDelete
)

// String names the op for washes, logs, and tests.
func (o OpKind) String() string {
	switch o {
	case OpCreate:
		return "create"
	case OpUpdate:
		return "update"
	case OpDelete:
		return "delete"
	default:
		return "unknown"
	}
}

// stagedIntent is one row's folded pending work.
type stagedIntent struct {
	op     OpKind
	fields map[string]any
	// base holds server values as first seen, per staged field — the
	// revalidation baseline. Never re-snapshotted (not on reapply, not
	// across reloads): conflicts are always measured against what the
	// server said when the edit was staged.
	base map[string]any
}

// Conflict is a staged field the server moved first: base is what the
// server said at stage time, server what it says now, staged what was
// asked for. Server wins; the conflict is surfaced, never silent.
type Conflict struct {
	Key    string
	Field  string
	Base   string
	Server string
	Staged string
}

// FlushResult reports one flush. Applied holds keys (or temp keys) fully
// written; Created maps temp keys to new server ids; Skipped holds
// conflict-skipped fields; FailedKey/FailedErr name a mutation failure
// (empty key with an error means the revalidation fetch itself failed —
// nothing was sent, the buffer is intact).
type FlushResult struct {
	Applied   []string
	Created   map[string]string
	Skipped   []Conflict
	FailedKey string
	FailedErr error
}

// Deps wires a Staging to one binding. Fields is the write field per
// column (same order as the emitted writeFields); KeyOf resolves a node's
// server key (usually tree.RowKeyOf bound) and MUST be stable across
// edits — keys from display labels move when col 0 is renamed, splitting
// one row's intents across two keys. Server row ids do not move: use
// them. Create/Update/Delete are the
// source mutations used only at flush; Fetch returns current server
// state keyed by row key for revalidation (nil skips it); OnChange fires
// synchronously after every staging op for repaints (nil skips it).
type Deps struct {
	Fields   []string
	KeyOf    func(*inputs.TreeNode) string
	Create   func(ctx context.Context, fields map[string]any) (string, error)
	Update   func(ctx context.Context, id string, fields map[string]any) error
	Delete   func(ctx context.Context, id string) error
	Fetch    func(ctx context.Context) (map[string]map[string]any, error)
	OnChange func()
}

// NewStaging builds an empty session. Nil Create/Update/Delete fail only
// if flush reaches them (a recorded flush error, never a panic); nil
// Fetch skips revalidation; nil KeyOf keys everything "" (all edits fold
// together — pass a real one).
func NewStaging(d Deps) *Staging {
	if d.KeyOf == nil {
		d.KeyOf = func(*inputs.TreeNode) string { return "" }
	}
	return &Staging{
		fields: d.Fields,
		keyOf:  d.KeyOf,
		create: d.Create,
		update: d.Update,
		remove: d.Delete,
		fetch:  d.Fetch,
		onTick: d.OnChange,
		items:  map[string]*stagedIntent{},
		dones:  map[string][]func(bool){},
	}
}

// var _ inputs.RowMutator = (*Staging)(nil) — assign tree.Mutator = staging
// directly; no adapter, no Tree changes.
var _ inputs.RowMutator = (*Staging)(nil)

// IsTempKey reports whether key is a client-side staged-create key.
func IsTempKey(key string) bool {
	return strings.HasPrefix(key, TempKeyPrefix)
}

// InsertRow stages a create and holds done until flush or discard: the
// Tree keeps showing its own optimistic pending row meanwhile. All-blank
// cells fail fast (done(false), nothing staged), mirroring the Tree's
// own empty-draft guard.
func (s *Staging) InsertRow(cells []string, done func(ok bool)) {
	if emptyStagedCells(cells) {
		if done != nil {
			done(false)
		}
		return
	}
	s.mu.Lock()
	key := fmt.Sprintf("%s%d", TempKeyPrefix, s.temps)
	s.temps++
	fields := map[string]any{}
	for i, f := range s.fields {
		if i < len(cells) && f != "" {
			fields[f] = cells[i]
		}
	}
	s.items[key] = &stagedIntent{op: OpCreate, fields: fields, base: map[string]any{}}
	s.order = append(s.order, key)
	if done != nil {
		s.dones[key] = append(s.dones[key], done)
	}
	tick := s.onTick
	s.mu.Unlock()
	if tick != nil {
		tick()
	}
}

// UpdateCell stages one cell edit and patches the node optimistically
// (record plus visible text, mirroring the immediate Mutator minus the
// mutation). Out-of-range columns and unmapped fields are ignored, same
// as the emitted guards. Keyless nodes fold into the single open create
// when unambiguous (fixing a typo in a just-typed draft row); with zero
// or several open creates the edit is dropped.
func (s *Staging) UpdateCell(node *inputs.TreeNode, col int, text string) {
	if col < 0 || col >= len(s.fields) || s.fields[col] == "" {
		return
	}
	s.UpdateField(node, s.fields[col], text)
}

// UpdateField is the Field-keyed UpdateCell (inputs.FieldUpdater): it stages
// one edit to the named field, whichever column currently shows it. A field
// the staging does not map is ignored. UpdateCell resolves its column to the
// field and calls this.
func (s *Staging) UpdateField(node *inputs.TreeNode, field, text string) {
	col := -1
	for i, f := range s.fields {
		if f == field {
			col = i
			break
		}
	}
	if node == nil || field == "" || col < 0 {
		return
	}
	s.mu.Lock()
	key := s.keyOf(node)
	if key == "" {
		key = s.singleCreateLocked()
		if key == "" {
			s.mu.Unlock()
			return
		}
	}
	it, ok := s.items[key]
	switch {
	case ok && it.op == OpDelete:
		// Update onto a staged delete is moot — the row is going away.
		s.mu.Unlock()
		return
	case !ok && IsTempKey(key):
		// Unknown temp key: folds only into a live create, and there
		// is none.
		s.mu.Unlock()
		return
	case !ok:
		it = &stagedIntent{op: OpUpdate, fields: map[string]any{}, base: map[string]any{}}
		s.items[key] = it
		s.order = append(s.order, key)
	}
	if _, seen := it.base[field]; !seen {
		it.base[field] = readNodeValue(node, field, col)
	}
	it.fields[field] = text
	patchNode(node, field, col, text)
	tick := s.onTick
	s.mu.Unlock()
	if tick != nil {
		tick()
	}
}

// DeleteRow stages a removal; use it as tree.OnDelete (the emitted
// pattern already routes deletes there, not through the Mutator). A
// staged create cancelled this way also releases its held done as
// failure so the Tree drops its optimistic row. Keyless nodes cancel the
// single open create when unambiguous, else ignored.
func (s *Staging) DeleteRow(node *inputs.TreeNode) {
	s.StageDelete(node)
}

// StageDelete is DeleteRow under its explicit name for OnDelete wiring:
// tree.OnDelete = staging.StageDelete has a matching signature.
func (s *Staging) StageDelete(node *inputs.TreeNode) {
	if node == nil {
		return
	}
	s.mu.Lock()
	key := s.keyOf(node)
	if key == "" {
		key = s.singleCreateLocked()
		if key == "" {
			s.mu.Unlock()
			return
		}
	}
	if it, ok := s.items[key]; ok && it.op == OpCreate {
		// Create+delete cancels out entirely.
		delete(s.items, key)
		s.order = removeKey(s.order, key)
		dones := s.dones[key]
		delete(s.dones, key)
		s.mu.Unlock()
		for _, done := range dones {
			if done != nil {
				done(false)
			}
		}
		if tick := s.onTick; tick != nil {
			tick()
		}
		return
	}
	s.items[key] = &stagedIntent{op: OpDelete, fields: map[string]any{}, base: map[string]any{}}
	s.order = appendKeyOnce(s.order, key)
	tick := s.onTick
	s.mu.Unlock()
	if tick != nil {
		tick()
	}
}

// singleCreateLocked returns the only open create key, or "" unless there
// is exactly one. Caller holds s.mu.
func (s *Staging) singleCreateLocked() string {
	found := ""
	for _, key := range s.order {
		if it, ok := s.items[key]; ok && it.op == OpCreate {
			if found != "" {
				return ""
			}
			found = key
		}
	}
	return found
}

// Flush sends staged intents sequentially on a background goroutine and
// reports via done (marshal back to the UI thread before touching
// widgets). A second Flush while one is in flight is rejected; Discard
// bumps the generation so an in-flight flush stops after its current
// mutation.
func (s *Staging) Flush(ctx context.Context, done func(FlushResult)) {
	s.mu.Lock()
	if s.flushing {
		s.mu.Unlock()
		if done != nil {
			done(FlushResult{FailedErr: fmt.Errorf("flush already in progress")})
		}
		return
	}
	if len(s.order) == 0 {
		s.mu.Unlock()
		if done != nil {
			done(FlushResult{Created: map[string]string{}})
		}
		return
	}
	s.flushing = true
	gen := s.gen
	type work struct {
		key string
		it  *stagedIntent
	}
	batch := make([]work, 0, len(s.order))
	for _, key := range s.order {
		if it, ok := s.items[key]; ok {
			fields := make(map[string]any, len(it.fields))
			for f, v := range it.fields {
				fields[f] = v
			}
			base := make(map[string]any, len(it.base))
			for f, v := range it.base {
				base[f] = v
			}
			batch = append(batch, work{key: key, it: &stagedIntent{op: it.op, fields: fields, base: base}})
		}
	}
	s.conflicts = nil
	s.mu.Unlock()

	go func() {
		res := FlushResult{Created: map[string]string{}}
		var current map[string]map[string]any
		if s.fetch != nil {
			var err error
			current, err = s.fetch(ctx)
			if err != nil {
				s.mu.Lock()
				s.flushing = false
				s.mu.Unlock()
				res.FailedErr = fmt.Errorf("revalidation fetch: %w", err)
				if done != nil {
					done(res)
				}
				return
			}
		}
		stopped := false
		for _, w := range batch {
			if stopped {
				break
			}
			s.mu.Lock()
			alive := s.gen == gen
			s.mu.Unlock()
			if !alive {
				break
			}
			switch w.it.op {
			case OpCreate:
				stopped = s.flushCreate(ctx, w.key, w.it.fields, &res)
			case OpUpdate:
				stopped = s.flushUpdate(ctx, w.key, w.it, current, &res)
			case OpDelete:
				stopped = s.flushDelete(ctx, w.key, &res)
			}
		}
		s.mu.Lock()
		s.flushing = false
		// Fire held dones for intents that left the buffer with a server
		// id (creates that succeeded). Failed and remaining intents stay
		// buffered with their dones un-fired — their pending rows stay up.
		fired := map[string][]func(bool){}
		for key, dones := range s.dones {
			stillBuffered := false
			for _, k := range s.order {
				if k == key {
					stillBuffered = true
					break
				}
			}
			if !stillBuffered {
				if _, created := res.Created[key]; created {
					fired[key] = dones
				}
				delete(s.dones, key)
			}
		}
		s.conflicts = append([]Conflict(nil), res.Skipped...)
		s.mu.Unlock()
		for _, dones := range fired {
			for _, doneFn := range dones {
				if doneFn != nil {
					doneFn(true)
				}
			}
		}
		if done != nil {
			done(res)
		}
	}()
}

// flushCreate sends one staged insert. Returns whether to stop.
func (s *Staging) flushCreate(ctx context.Context, key string, fields map[string]any, res *FlushResult) bool {
	if s.create == nil {
		res.FailedKey, res.FailedErr = key, fmt.Errorf("no Create configured")
		return true
	}
	id, err := s.create(ctx, fields)
	if err != nil {
		res.FailedKey, res.FailedErr = key, err
		return true
	}
	res.Applied = append(res.Applied, key)
	res.Created[key] = id
	s.mu.Lock()
	delete(s.items, key)
	s.order = removeKey(s.order, key)
	s.mu.Unlock()
	return false
}

// flushUpdate revalidates staged fields against the fetch, sends the
// mergeable remainder, and records conflicts. Returns stop.
func (s *Staging) flushUpdate(ctx context.Context, key string, it *stagedIntent, current map[string]map[string]any, res *FlushResult) bool {
	send := map[string]any{}
	for f, v := range it.fields {
		want := normVal(v)
		if current == nil {
			send[f] = v
			continue
		}
		cur := ""
		if row, ok := current[key]; ok {
			cur, _ = lookupField(row, f)
		}
		base := normVal(it.base[f])
		switch {
		case cur == want:
			// Already applied (a previous attempt or another writer
			// made the same edit) — idempotent win, nothing to send.
		case cur == base:
			send[f] = v
		default:
			res.Skipped = append(res.Skipped, Conflict{Key: key, Field: f, Base: base, Server: cur, Staged: want})
		}
	}
	if len(send) == 0 {
		// Nothing sendable: either all conflict-skipped (surfaced
		// above) or all already applied. Either way the intent is spent.
		s.mu.Lock()
		delete(s.items, key)
		s.order = removeKey(s.order, key)
		s.mu.Unlock()
		res.Applied = append(res.Applied, key)
		return false
	}
	if s.update == nil {
		res.FailedKey, res.FailedErr = key, fmt.Errorf("no Update configured")
		return true
	}
	if err := s.update(ctx, key, send); err != nil {
		res.FailedKey, res.FailedErr = key, err
		return true
	}
	s.mu.Lock()
	delete(s.items, key)
	s.order = removeKey(s.order, key)
	s.mu.Unlock()
	res.Applied = append(res.Applied, key)
	return false
}

// flushDelete sends one staged removal. Returns stop.
func (s *Staging) flushDelete(ctx context.Context, key string, res *FlushResult) bool {
	if s.remove == nil {
		res.FailedKey, res.FailedErr = key, fmt.Errorf("no Delete configured")
		return true
	}
	if err := s.remove(ctx, key); err != nil {
		res.FailedKey, res.FailedErr = key, err
		return true
	}
	s.mu.Lock()
	delete(s.items, key)
	s.order = removeKey(s.order, key)
	s.mu.Unlock()
	res.Applied = append(res.Applied, key)
	return false
}

// Discard drops every staged intent and releases held dones as failures
// (the Tree drops its optimistic rows). Callers reload afterwards to
// restore server state — Discard itself only clears the buffer. In-flight
// flushes observe the bumped generation and stop after their current
// mutation; already-fired mutations stand.
func (s *Staging) Discard() {
	s.mu.Lock()
	s.items = map[string]*stagedIntent{}
	s.order = nil
	dones := s.dones
	s.dones = map[string][]func(bool){}
	s.gen++
	tick := s.onTick
	s.mu.Unlock()
	for _, fns := range dones {
		for _, done := range fns {
			if done != nil {
				done(false)
			}
		}
	}
	if tick != nil {
		tick()
	}
}

// Reapply re-patches staged values over freshly reloaded nodes: Watch
// and Reload rebuild node objects out from under staged edits, so pages
// call this after reloads to keep the display staged. Base snapshots are
// untouched — conflicts stay measured against what the server said when
// the edit was staged, not against the refresh.
func (s *Staging) Reapply(tt *inputs.Tree) {
	if tt == nil || tt.Root() == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var walk func(n *inputs.TreeNode)
	walk = func(n *inputs.TreeNode) {
		if n == nil {
			return
		}
		if it, ok := s.items[s.keyOf(n)]; ok && it.op == OpUpdate {
			for f, v := range it.fields {
				if text, isStr := v.(string); isStr {
					patchNode(n, f, colOf(s.fields, f), text)
				}
			}
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(tt.Root())
}

// HasPending reports whether any intent is buffered.
func (s *Staging) HasPending() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.order) > 0
}

// PendingCount counts buffered row intents.
func (s *Staging) PendingCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.order)
}

// IsDirty reports whether key has any staged intent.
func (s *Staging) IsDirty(key string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.items[key]
	return ok
}

// FieldDirty reports whether key has a staged write for field — the
// predicate a CellStyleFor wash closes over (resolving node→key and
// column→write-field page-side). Deletes carry no field writes.
func (s *Staging) FieldDirty(key, field string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	it, ok := s.items[key]
	if !ok || it.op == OpDelete {
		return false
	}
	_, ok = it.fields[field]
	return ok
}

// IntentOp returns the staged op for key — lets washes distinguish
// created/updated/deleted rows.
func (s *Staging) IntentOp(key string) (OpKind, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	it, ok := s.items[key]
	if !ok {
		return OpUpdate, false
	}
	return it.op, true
}

// PendingCreates lists temp keys of buffered inserts, for pages that
// render their own draft rows and need to reconcile them.
func (s *Staging) PendingCreates() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for _, key := range s.order {
		if it, ok := s.items[key]; ok && it.op == OpCreate {
			out = append(out, key)
		}
	}
	return out
}

// Conflicts returns the last flush's surfaced conflicts (server-wins
// skips). Cleared when the next flush starts.
func (s *Staging) Conflicts() []Conflict {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Conflict(nil), s.conflicts...)
}

// patchNode applies one staged write to a node, visibly and on the
// record: col 0 renders from Label, other columns from Texts, and the
// record mirrors the immediate Mutator's optimistic patch so rebuilt
// cells read staged values.
func patchNode(n *inputs.TreeNode, field string, col int, text string) {
	SetRecordValue(n.Record, field, text)
	if col == 0 {
		n.Label = text
		return
	}
	for len(n.Texts) <= col {
		n.Texts = append(n.Texts, "")
	}
	n.Texts[col] = text
}

// readNodeValue snapshots one field for the revalidation baseline:
// record first (nil-safe), else the visible cell for the column that
// carries the field.
func readNodeValue(n *inputs.TreeNode, field string, col int) any {
	if n.Record != nil {
		if v, ok := lookupField(n.Record, field); ok {
			return v
		}
	}
	if col == 0 {
		return n.Label
	}
	if col >= 0 && col < len(n.Texts) {
		return n.Texts[col]
	}
	return nil
}

// lookupField reads a possibly-dotted field path from a record map.
func lookupField(record map[string]any, path string) (string, bool) {
	if record == nil || path == "" {
		return "", false
	}
	cur := any(record)
	for _, part := range strings.Split(path, ".") {
		m, ok := cur.(map[string]any)
		if !ok {
			return "", false
		}
		cur, ok = m[part]
		if !ok {
			return "", false
		}
	}
	if cur == nil {
		return "", false
	}
	return normVal(cur), true
}

// normVal renders a value for conflict comparison: server numbers and
// staged strings meet as text ("25" == 25), nil reads empty.
func normVal(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprintf("%v", v)
}

// colOf returns the first column mapped to field, or -1.
func colOf(fields []string, field string) int {
	for i, f := range fields {
		if f == field {
			return i
		}
	}
	return -1
}

// emptyStagedCells reports an all-blank draft, mirroring the Tree's own
// empty-draft guard.
func emptyStagedCells(cells []string) bool {
	for _, c := range cells {
		if strings.TrimSpace(c) != "" {
			return false
		}
	}
	return true
}

func appendKeyOnce(order []string, key string) []string {
	for _, k := range order {
		if k == key {
			return order
		}
	}
	return append(order, key)
}

func removeKey(order []string, key string) []string {
	out := order[:0]
	for _, k := range order {
		if k != key {
			out = append(out, k)
		}
	}
	return out
}
