package cards

import (
	"fmt"
	"strings"

	"example.com/garnish/app/models"
	"example.com/garnish/app/models/dslemit"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/uml"
)

// CardRebuild is invoked whenever a card's structure changes (a row was
// added or removed). garnish wires this to swap the GraphNode.Widget on
// the diagram so the new card replaces the old.
type CardRebuild func(nodeID string, widget core.Widget)

// CardCallbacks are passed by the shell so card builders can reach back
// for a save / repaint when the user mutates a row.
type CardCallbacks struct {
	OnMutate        func()                    // called after every commit; shell triggers save
	OnRebuild       CardRebuild               // called after structural changes; shell rewires GraphNode.Widget
	OnRequestDelete func(nodeID, name string) // header delete clicked; binder runs confirm + remove
	OnRename        func(nodeID, name string) // header renamed; shell refreshes display names (ghost pills)
}

// BuildTableCard returns the editable TableCard for a models.Table.
//
// initial seeds the card's starting state. lookup is called on every
// commit / add / remove / reorder to resolve the live Table; using a
// callback (rather than a captured *models.Table) keeps the binding
// stable across appends to b.doc.Tables that might reallocate the
// backing array. Pass nil for lookup when the caller doesn't need
// write-through (e.g. preview rendering / shots).
func BuildTableCard(initial models.Table, lookup func() *models.Table, cb CardCallbacks) *TableCard {
	tc := NewTableCard(initial)
	// Framework auth tables (Users, Groups, ...) are baked into
	// dslemit.authPreambleTables and overwritten on every save. Mark
	// the card read-only so the UI surfaces that constraint instead of
	// inviting edits that would be silently reverted. Kinds the emitter
	// can't reproduce (ticket / file / series blocks) are read-only for
	// the same reason: a re-emit would rewrite them as plain tables.
	if !initial.Authored() || dslemit.IsFrameworkTable(initial.Name) {
		tc.SetReadOnly(true)
		return tc
	}
	if del := deleteHandler(cb, initial.NodeID, initial.Name); del != nil {
		tc.SetOnRequestDelete(del)
	}

	if lookup == nil {
		return tc
	}

	tc.SubscribeNameChanged(func(name string) {
		if t := lookup(); t != nil {
			t.Name = name
		}
		fireRename(cb, initial.NodeID, name)
		fireMutate(cb)
	})
	tc.SubscribeFieldChanged(func(c FieldChange) {
		t := lookup()
		if t == nil {
			return
		}
		if c.Index < 0 || c.Index >= len(t.Fields) {
			return
		}
		t.Fields[c.Index] = c.Field
		fireMutate(cb)
	})
	tc.SubscribeFieldAdded(func(f models.TableField) {
		t := lookup()
		if t == nil {
			return
		}
		t.Fields = append(t.Fields, f)
		fireMutate(cb)
	})
	tc.SubscribeFieldRemoved(func(idx int) {
		t := lookup()
		if t == nil {
			return
		}
		if idx < 0 || idx >= len(t.Fields) {
			return
		}
		t.Fields = append(t.Fields[:idx], t.Fields[idx+1:]...)
		fireMutate(cb)
	})
	tc.SubscribeFieldReordered(func(r FieldReorder) {
		t := lookup()
		if t == nil {
			return
		}
		t.Fields = reorderFields(t.Fields, r.From, r.To)
		fireMutate(cb)
	})

	return tc
}

// BuildBlobCard composes a uml.Card for a DocNode. Same shape as
// BuildTableCard — DocNode and Table share the editable surface.
func BuildBlobCard(d *models.BlobNode, cb CardCallbacks) core.Widget {
	return NewDomainNodesBlob(d, cb)
}

// BuildFileCard composes a uml.Card for a File. Files only carry
// metadata fields — no functions or subscribers (memory: no dead
// controls — those affordances don't function on blob storage).
func BuildFileCard(f *models.File, cb CardCallbacks) core.Widget {
	return NewDomainNodesFile(f, cb)
}

// BuildSeriesCard composes a uml.Card for a Series. Same shape as
// BuildTableCard — Series, Table, and DocNode share the editable surface.
func BuildSeriesCard(s *models.Series, cb CardCallbacks) core.Widget {
	return NewDomainNodesSeries(s, cb)
}

// deleteHandler returns the SubscribeDeleted callback wired into a uml.Card.
// Callers set Card.Deletable only when cb.OnRequestDelete is set so the card
// chrome hides the button — "no dead controls" (CLAUDE.md). The closure captures nodeID and name so the binder's
// confirmation dialog can name the node being deleted.
func deleteHandler(cb CardCallbacks, nodeID, name string) func() {
	if cb.OnRequestDelete == nil {
		return nil
	}
	return func() { cb.OnRequestDelete(nodeID, name) }
}

// --- row sources ------------------------------------------------------------
//
// The domain node cards stamp their rows through SetSource over these
// synchronous in-memory slice sources. Every structural edit reseeds the
// source wholesale (a Reload, so rows rebuild exactly like the old
// clear-and-refill) and publishes no other change kind. The row
// templates are declared once — the field and subscriber rows as their
// own cards with their own .glimmer.go (DomainNodesFieldRow,
// DomainNodesSubscriberRow), the function rows as a single editable label —
// so this file owns no child-list mutation.

// domainFieldRowItem is one stamped field row: the bound field plus its
// index for reorder/delete callbacks.
type domainFieldRowItem struct {
	key   data.Key
	field *models.TableField
	index int
}

// domainFieldRowsSource is the synchronous slice source behind a stamped
// fields host. Reseed replaces the items and reloads the binding.
type domainFieldRowsSource struct {
	items   []domainFieldRowItem
	changes core.Publisher[data.Change[data.Row]]
}

// Changes is the broadcast point the binding subscribes to.
func (s *domainFieldRowsSource) Changes() *core.Publisher[data.Change[data.Row]] {
	return &s.changes
}

// Page windows the fields and invokes done synchronously, so a bound
// host populates during layout with no pump. Total is the full field count.
func (s *domainFieldRowsSource) Page(_ data.Key, offset, limit int, done func(data.Page[data.Row], error)) {
	if done == nil {
		return
	}
	total := len(s.items)
	if offset < 0 {
		offset = 0
	}
	if offset > total {
		offset = total
	}
	end := total
	if limit > 0 && offset+limit < end {
		end = offset + limit
	}
	rows := make([]data.Row, 0, end-offset)
	for _, it := range s.items[offset:end] {
		rows = append(rows, data.Row{Key: it.key, Label: "field", Record: map[string]any{"field": it}})
	}
	done(data.Page[data.Row]{Items: rows, Total: total}, nil)
}

// Reseed replaces the items from the live field slice and reloads the
// binding: every row rebuilds, exactly like the old clear-and-refill.
func (s *domainFieldRowsSource) Reseed(fields []models.TableField) {
	s.items = s.items[:0]
	for i := range fields {
		s.items = append(s.items, domainFieldRowItem{
			key:   data.Key(fmt.Sprintf("field-%d", i)),
			field: &fields[i],
			index: i,
		})
	}
	s.changes.Publish(data.Change[data.Row]{Kind: data.ChangeReload})
}

// domainFunctionRowItem is one stamped function row: the function's
// index into the card's live function slice.
type domainFunctionRowItem struct {
	key   data.Key
	index int
}

// domainFunctionRowsSource is the synchronous slice source behind a
// stamped functions host. Reseed replaces the count and reloads the
// binding.
type domainFunctionRowsSource struct {
	items   []domainFunctionRowItem
	changes core.Publisher[data.Change[data.Row]]
}

// Changes is the broadcast point the binding subscribes to.
func (s *domainFunctionRowsSource) Changes() *core.Publisher[data.Change[data.Row]] {
	return &s.changes
}

// Page windows the function indices and invokes done synchronously, so
// a bound host populates during layout with no pump.
func (s *domainFunctionRowsSource) Page(_ data.Key, offset, limit int, done func(data.Page[data.Row], error)) {
	if done == nil {
		return
	}
	total := len(s.items)
	if offset < 0 {
		offset = 0
	}
	if offset > total {
		offset = total
	}
	end := total
	if limit > 0 && offset+limit < end {
		end = offset + limit
	}
	rows := make([]data.Row, 0, end-offset)
	for _, it := range s.items[offset:end] {
		rows = append(rows, data.Row{Key: it.key, Label: "function", Record: map[string]any{"function": it}})
	}
	done(data.Page[data.Row]{Items: rows, Total: total}, nil)
}

// Reseed replaces the items around count functions and reloads the
// binding: every row rebuilds, exactly like the old clear-and-refill.
func (s *domainFunctionRowsSource) Reseed(count int) {
	s.items = s.items[:0]
	for i := 0; i < count; i++ {
		s.items = append(s.items, domainFunctionRowItem{
			key:   data.Key(fmt.Sprintf("function-%d", i)),
			index: i,
		})
	}
	s.changes.Publish(data.Change[data.Row]{Kind: data.ChangeReload})
}

// domainSubscriberRowItem is one stamped subscriber row: the bound
// subscriber plus its index for reorder/delete callbacks.
type domainSubscriberRowItem struct {
	key   data.Key
	sub   *models.Subscriber
	index int
}

// domainSubscriberRowsSource is the synchronous slice source behind a
// stamped subscribers host. Reseed replaces the items and reloads the
// binding.
type domainSubscriberRowsSource struct {
	items   []domainSubscriberRowItem
	changes core.Publisher[data.Change[data.Row]]
}

// Changes is the broadcast point the binding subscribes to.
func (s *domainSubscriberRowsSource) Changes() *core.Publisher[data.Change[data.Row]] {
	return &s.changes
}

// Page windows the subscribers and invokes done synchronously, so a
// bound host populates during layout with no pump. Total is the full
// subscriber count.
func (s *domainSubscriberRowsSource) Page(_ data.Key, offset, limit int, done func(data.Page[data.Row], error)) {
	if done == nil {
		return
	}
	total := len(s.items)
	if offset < 0 {
		offset = 0
	}
	if offset > total {
		offset = total
	}
	end := total
	if limit > 0 && offset+limit < end {
		end = offset + limit
	}
	rows := make([]data.Row, 0, end-offset)
	for _, it := range s.items[offset:end] {
		rows = append(rows, data.Row{Key: it.key, Label: "subscriber", Record: map[string]any{"subscriber": it}})
	}
	done(data.Page[data.Row]{Items: rows, Total: total}, nil)
}

// Reseed replaces the items from the live subscriber slice and reloads
// the binding: every row rebuilds, exactly like the old clear-and-refill.
func (s *domainSubscriberRowsSource) Reseed(subs []models.Subscriber) {
	s.items = s.items[:0]
	for i := range subs {
		s.items = append(s.items, domainSubscriberRowItem{
			key:   data.Key(fmt.Sprintf("subscriber-%d", i)),
			sub:   &subs[i],
			index: i,
		})
	}
	s.changes.Publish(data.Change[data.Row]{Kind: data.ChangeReload})
}

// --- shared row helpers -----------------------------------------------------

// domainHeaderIcon builds the card header's leading icon: the theme's
// provider image for iconName at 16dp, or an empty image when no
// provider resolves one. A helper (not an inline qualified call) so the
// designer-owned Build stays in the palette vocabulary.
func domainHeaderIcon(id, iconName string) *inputs.Image {
	if provider := theme.Active().Icons; provider != nil {
		return inputs.NewImage(id, provider.Get(iconName, 16))
	}
	return inputs.NewImage(id, nil)
}

// newDomainEditableLabel builds one inline-editable label. Muted tones
// the supporting rows (type, enum values, check, desc, validators); the
// name rows read at full emphasis.
func newDomainEditableLabel(id, text string, muted bool) *uml.EditableLabel {
	el := uml.NewEditableLabel(id, text)
	if muted {
		tok := theme.Active().Tokens
		el.SetStyle(&render.Style{TextColor: &tok.OnSurfaceVariant})
	}
	return el
}

// newDomainDragHandle builds the row's leading reorder affordance,
// bound to row index 0 until behaviour sets the stamped index.
func newDomainDragHandle(id string) *inputs.DragHandle {
	rowH := theme.Active().Tokens.Space(theme.RowUnitDefault)
	return inputs.NewDragHandle(id, 0, rowH)
}

// reorderFields moves the field at index from to index to, clamped to the
// slice bounds. Returns the new slice.
func reorderFields(fields []models.TableField, from, to int) []models.TableField {
	if from < 0 || from >= len(fields) || from == to {
		return fields
	}
	if to < 0 {
		to = 0
	}
	if to >= len(fields) {
		to = len(fields) - 1
	}
	moved := fields[from]
	out := append(fields[:from:from], fields[from+1:]...)
	out = append(out[:to], append([]models.TableField{moved}, out[to:]...)...)
	return out
}

// removeField drops the field at idx if in range; otherwise returns
// fields unchanged.
func removeField(fields []models.TableField, idx int) []models.TableField {
	if idx < 0 || idx >= len(fields) {
		return fields
	}
	return append(fields[:idx:idx], fields[idx+1:]...)
}

// attrText returns the in-row label text for an optional attribute:
// "<prefix><value>" when set, or the placeholder when unset.
func attrText(prefix, value, placeholder string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return placeholder
	}
	return prefix + value
}

// parseAttrText is the inverse of attrText: strips the leading prefix from
// what the user committed, and treats the placeholder (committed unchanged)
// as a "still empty" signal.
func parseAttrText(committed, prefix, placeholder string) string {
	committed = strings.TrimSpace(committed)
	if committed == "" || committed == placeholder {
		return ""
	}
	return strings.TrimSpace(strings.TrimPrefix(committed, prefix))
}

// nextEventType cycles insert → update → delete → insert. Empty/unknown
// inputs start the cycle at "insert".
func nextEventType(s string) string {
	switch s {
	case "insert":
		return "update"
	case "update":
		return "delete"
	case "delete":
		return "insert"
	default:
		return "insert"
	}
}

// normaliseEventLabel returns the chip text for s. Unknown values render
// as "insert" so the chip is never empty.
func normaliseEventLabel(s string) string {
	switch s {
	case "update", "delete":
		return s
	default:
		return "insert"
	}
}

// subscriberDescriptor returns the secondary-text under the subscriber name.
func subscriberDescriptor(eventType string) string {
	switch eventType {
	case "update":
		return "fires after every update"
	case "delete":
		return "fires after every delete"
	default:
		return "fires after every insert"
	}
}

func reorderSubs(subs []models.Subscriber, from, to int) []models.Subscriber {
	if from < 0 || from >= len(subs) || from == to {
		return subs
	}
	if to < 0 {
		to = 0
	}
	if to >= len(subs) {
		to = len(subs) - 1
	}
	moved := subs[from]
	out := append(subs[:from:from], subs[from+1:]...)
	out = append(out[:to], append([]models.Subscriber{moved}, out[to:]...)...)
	return out
}

func removeSub(subs []models.Subscriber, idx int) []models.Subscriber {
	if idx < 0 || idx >= len(subs) {
		return subs
	}
	return append(subs[:idx:idx], subs[idx+1:]...)
}

func fireMutate(cb CardCallbacks) {
	if cb.OnMutate != nil {
		cb.OnMutate()
	}
}

// fireRename reports a header rename so the shell can refresh display names
// that live outside the card (graph ghost pills). Nil-safe: callers without
// a shell (previews, shots) pass a zero CardCallbacks.
func fireRename(cb CardCallbacks, nodeID, name string) {
	if cb.OnRename != nil {
		cb.OnRename(nodeID, name)
	}
}

func rebuildDomainNodesBlob(d *models.BlobNode, cb CardCallbacks) {
	if cb.OnRebuild != nil {
		cb.OnRebuild(d.NodeID, BuildBlobCard(d, cb))
	}
	fireMutate(cb)
}

func rebuildDomainNodesFile(f *models.File, cb CardCallbacks) {
	if cb.OnRebuild != nil {
		cb.OnRebuild(f.NodeID, BuildFileCard(f, cb))
	}
	fireMutate(cb)
}

func rebuildDomainNodesSeries(s *models.Series, cb CardCallbacks) {
	if cb.OnRebuild != nil {
		cb.OnRebuild(s.NodeID, BuildSeriesCard(s, cb))
	}
	fireMutate(cb)
}
