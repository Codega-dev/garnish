package cards

import (
	"fmt"
	"strconv"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/nodeops"
	glimcat "github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
)

// ChildNodeFactory builds a fresh child node of the given type: a doc-unique ID
// plus that type's default props. The inspector injects the canvas's allocator;
// a nil factory disables Add, because structural growth needs both a unique ID
// and the type's defaults, and a pure-document adapter can invent neither.
//
// It returns the whole node rather than just an ID on purpose. A layout host
// stamped without its default "layout" has no engine, so its own children can
// never be measured and it renders as a thin strip — a step you can add and
// then cannot use. Whatever a drop would create, this creates.
type ChildNodeFactory func(typ string) models.NodeJSON

// Mintable is implemented by adapters that create child nodes on Add and so
// need the host's node allocator. openOptionsEditor injects it after
// construction — the gate call (collectionAdapterFor for visibility) leaves it
// nil, which is fine because the gate never adds.
type Mintable interface{ SetMint(ChildNodeFactory) }

// collectionAdapterFor returns the *inline-popover* option-collection adapter
// for node, or (nil,false) when the node's type has no popover-editable
// collection — the signal the inspector uses (together with configureDataTarget)
// to decide whether to show the header gear (no dead controls). Data-bound
// collections (Tree/ComboBox/Container/ButtonGroup) are NOT here: their gear
// opens the configure-data wizard instead — see configureDataTarget.
func collectionAdapterFor(node *models.NodeJSON) (OptionCollection, bool) {
	if node == nil {
		return nil, false
	}
	switch node.Type {
	case "RadioButton", "Checkbox":
		// A flat (RadioButton also parallel) string list in node.Props.
		return propsOptionCollection{node: node}, true
	case "Stepper":
		// Each step is a child node carrying its title in Props["stepLabel"].
		return &childHostCollection{node: node, childType: "Container", labelKey: "stepLabel"}, true
	case "StackedWidget":
		// Pages are bare child nodes with no natural title: index-named rows,
		// add / remove / reorder only (no rename).
		return &childHostCollection{node: node, childType: "Container", indexLabel: "Page"}, true
	case "TabView":
		// Each tab is a child node labelled from the parent's rail-indexed
		// tabLabels array — the tab analog of a Stepper step, so tabs gain
		// the same header-gear add / rename / reorder / remove editor.
		return &tabHostCollection{node: node}, true
	default:
		return nil, false
	}
}

// configureDataTarget reports whether node's collection is data-bound, so its
// header gear opens the configure-data wizard rather than the inline options
// popover.
//
// The widget's own DataShape declaration decides: a widget that wants rows,
// options or a series gets the gear. That includes a plain Container — it
// binds rows (stamping one template instance per row) and the container-data
// wizard is how its rows get populated, so it gets the same header gear as
// every other data-bound widget. A ButtonGroup rail binds each row's label
// to one button (its manual members live in the wizard's Source step), so it
// gets the gear too, by explicit type rather than declaration. A Toolbar bar
// manages sections with fold policy (its members live in the wizard's
// Sections step), so it gets the gear the same way.
func configureDataTarget(node *models.NodeJSON) bool {
	if node == nil {
		return false
	}
	if node.Type == "ButtonGroup" || node.Type == "Toolbar" {
		return true
	}
	w, ok := glimcat.Get(node.Type)
	if !ok {
		// Former catalog aliases ("Table", "List", …) resolve through
		// garnish's legacy map so older saved projects keep their
		// configure-data gear.
		canonical, legacy := catalog.ResolveLegacyType(node.Type)
		if !legacy {
			return false
		}
		if w, ok = glimcat.Get(canonical); !ok {
			return false
		}
	}
	switch w.DataShape {
	case glimcat.DataShapeRows, glimcat.DataShapeOptions,
		glimcat.DataShapeSeries, glimcat.DataShapeBoard,
		glimcat.DataShapeDiagram:
		return true
	}
	return false
}

// SecondaryOptionsBindable reports whether nodeType is an option selector whose
// primary editor is the inline popover but which can also bind its options to a
// query on demand (the footer "Bind to data…" action, right-click, and the
// options wizard flow). It is the single membership list behind the canvas
// right-click gate, the inspector share footer, and the wizard kind routing —
// a new dual-appetite selector edits this list, not three switches.
//
// ComboBox is deliberately absent: it declares DataShapeOptions, so the wizard
// is its primary editor, not its secondary one.
//
// The membership lives in nodeops.PromotableToSharedList (static sharing and
// on-demand query binding rest on the same seam); this delegates so the two
// capabilities travel together.
func SecondaryOptionsBindable(nodeType string) bool {
	return nodeops.PromotableToSharedList(nodeType)
}

// LiteralOptions returns the inline-popover adapter over a node's persisted
// option list (ComboBox's Options prop today) — the same adapter the
// inspector gear uses for the SelectableList family. The configure-data
// wizard's Standalone card hosts it inside the shared DataSourcePicker so a
// query-bindable selector edits its manual options without leaving the flow;
// a future tabs-from-query flow would hand the same slot its tab collection.
func LiteralOptions(node *models.NodeJSON) OptionCollection {
	return propsOptionCollection{node: node}
}

// SharedListOptions returns the adapter over a shared static-list dataset's
// StaticItems — the same adapter the inspector gear uses when the selection
// is a target of one. A widget bound to the list edits the list itself, so
// every subscribed widget follows on the next commit.
func SharedListOptions(ds *models.Dataset) OptionCollection {
	return datasetOptionCollection{ds: ds}
}

// collectionManagedFields lists the inspector fields a node type's collection
// adapter owns — the fields the inspector body suppresses because the gear
// editor is now their only home. Empty for a type with no collection.
func collectionManagedFields(nodeType string) []string {
	switch nodeType {
	case "RadioButton":
		// Only RadioButton (Card variant) surfaces the parallel description /
		// trailing arrays; the others carry a bare label list.
		return []string{"Options", "Descriptions", "Trailing"}
	case "Checkbox", "ComboBox":
		return []string{"Options"}
	case "ButtonGroup":
		// The member list is now the gear editor's; hide the raw array field.
		return []string{"members"}
	default:
		return nil
	}
}

// propsOptionCollection adapts any node whose options are a persisted string
// list in node.Props (RadioButton / Checkbox / ComboBox) to
// OptionCollection. It edits the Options — and, for RadioButton, the parallel
// Descriptions / Trailing — arrays, delegating every structural change to
// glimmer's own lockstep-safe SelectableList mutators via a throwaway widget so
// the parallel arrays can never drift. A widget with no parallel arrays (a bare
// label list like ComboBox) carries empty ones through the same path.
type propsOptionCollection struct {
	node *models.NodeJSON
}

func (r propsOptionCollection) props(key string) []string {
	return nodeops.PropStrings(r.node.Props[key])
}

// scratch builds a transient SelectableList seeded from the node's persisted
// arrays, so a glimmer mutator can be run against it and the results read back.
func (r propsOptionCollection) scratch() *inputs.SelectableList {
	sl := inputs.NewSelectableList("scratch", r.props("Options"))
	sl.Descriptions = r.props("Descriptions")
	sl.Trailing = r.props("Trailing")
	return sl
}

// writeBack stores a mutated scratch list's arrays back into node.Props, pruning
// an empty parallel array to no key so nothing serializes an empty slice.
func (r propsOptionCollection) writeBack(sl *inputs.SelectableList) {
	r.node.Props["Options"] = sl.Options
	setOrClear(r.node.Props, "Descriptions", sl.Descriptions)
	setOrClear(r.node.Props, "Trailing", sl.Trailing)
}

func (r propsOptionCollection) Count() int { return len(r.props("Options")) }

func (r propsOptionCollection) Label(i int) string {
	opts := r.props("Options")
	if i < 0 || i >= len(opts) {
		return ""
	}
	return opts[i]
}

func (r propsOptionCollection) SetLabel(i int, label string) {
	sl := r.scratch()
	sl.SetOptionLabel(i, label)
	r.writeBack(sl)
}

func (r propsOptionCollection) Add(label string) int {
	sl := r.scratch()
	idx := sl.AddOption(label)
	r.writeBack(sl)
	return idx
}

func (r propsOptionCollection) Remove(i int) {
	sl := r.scratch()
	sl.RemoveOption(i)
	r.writeBack(sl)
}

func (r propsOptionCollection) Move(from, to int) {
	sl := r.scratch()
	sl.MoveOption(from, to)
	r.writeBack(sl)
}

// setOrClear stores ss under key, or deletes the key when no entry carries text
// so a vestigial all-empty slice (e.g. a lone "" left after a remove) never
// round-trips into the emitted source — an all-empty parallel array means "this
// option list has no descriptions/trailing values at all".
func setOrClear(props map[string]interface{}, key string, ss []string) {
	for _, s := range ss {
		if s != "" {
			props[key] = ss
			return
		}
	}
	delete(props, key)
}

// childHostCollection adapts a widget whose items are child nodes to
// OptionCollection. One type covers two label conventions:
//   - labelKey != "": the item's title lives on the child node
//     (child.Props[labelKey]) — e.g. Stepper's "stepLabel". SetLabel writes it,
//     Add stamps a child carrying it, and rows rename in place.
//   - labelKey == "": the child has no natural title (StackedWidget pages), so
//     rows read "<indexLabel> N" (1-based) and SetLabel is a no-op — the popover
//     only adds / removes / reorders.
//
// Add stamps a fresh childType node with a doc-unique ID (via the injected mint,
// nil-guarded); Remove and Move splice node.Children in the same order the
// emitter reads them.
type childHostCollection struct {
	node       *models.NodeJSON
	childType  string           // node type stamped on Add
	labelKey   string           // child prop carrying the label; "" = index-named rows
	indexLabel string           // row prefix when labelKey == "" (e.g. "Page")
	mint       ChildNodeFactory // host node allocator; nil disables Add
}

func (h *childHostCollection) SetMint(m ChildNodeFactory) { h.mint = m }

func (h *childHostCollection) Count() int { return len(h.node.Children) }

func (h *childHostCollection) Label(i int) string {
	if i < 0 || i >= len(h.node.Children) {
		return ""
	}
	if h.labelKey == "" {
		return fmt.Sprintf("%s %d", h.indexLabel, i+1)
	}
	s, _ := h.node.Children[i].Props[h.labelKey].(string)
	return s
}

func (h *childHostCollection) SetLabel(i int, label string) {
	if h.labelKey == "" || i < 0 || i >= len(h.node.Children) {
		return
	}
	if h.node.Children[i].Props == nil {
		h.node.Children[i].Props = map[string]interface{}{}
	}
	h.node.Children[i].Props[h.labelKey] = label
}

func (h *childHostCollection) Add(label string) int {
	if h.mint == nil {
		return -1 // no host allocator: can't mint a child node
	}
	child := h.mint(h.childType)
	if child.Props == nil {
		child.Props = map[string]interface{}{}
	}
	if h.labelKey != "" {
		child.Props[h.labelKey] = label
	}
	h.node.Children = append(h.node.Children, child)
	return len(h.node.Children) - 1
}

func (h *childHostCollection) Remove(i int) {
	if i < 0 || i >= len(h.node.Children) {
		return
	}
	h.node.Children = append(h.node.Children[:i], h.node.Children[i+1:]...)
}

func (h *childHostCollection) Move(from, to int) {
	n := len(h.node.Children)
	if !inRange(from, n) || !inRange(to, n) || from == to {
		return
	}
	h.node.Children = nodeops.MoveNode(h.node.Children, from, to)
}

// tabHostCollection adapts a TabView — whose tabs are child nodes labelled
// from the parent's rail-indexed tabLabels array — to OptionCollection,
// following the Stepper pattern (a child host with labels). One row per
// destination (every non-spacer rail entry): plain tabs and action entries
// alike — an action's label renames its menu button. Spacers own no child
// and carry no label, so they have no row; their positions are preserved
// across edits.
//
// The rail (kinds/labels/icons/actions) is the source of truth and the
// children follow it: each non-spacer rail entry owns exactly one Children
// entry in rail order, so Add/Remove/Move splice the parallel arrays in
// lockstep and the live TabView rebuilds from them via ApplyTabsInOrder.
type tabHostCollection struct {
	node *models.NodeJSON
	mint ChildNodeFactory
	// onRailEdit, when set, fires after an insert/delete/move splices the
	// rail arrays: op is "insert"/"delete"/"move", from/to are rail
	// indices (to unused except for move). The host uses it to retarget
	// rail-indexed state it owns outside the node — badge bindings.
	onRailEdit func(nodeID, op string, from, to int)
}

func (h *tabHostCollection) SetMint(m ChildNodeFactory) { h.mint = m }

// SetTabRailEditHook registers the rail-edit observer (see onRailEdit).
func (h *tabHostCollection) SetTabRailEditHook(fn func(nodeID, op string, from, to int)) {
	h.onRailEdit = fn
}

// TabRailEditable is implemented by adapters whose edits move rail slots
// other state indexes by (the tab host's badge bindings). The inspector
// injects the hook after construction, like Mintable, so record-binding
// retargeting stays in the pages layer that owns the document.
type TabRailEditable interface {
	SetTabRailEditHook(fn func(nodeID, op string, from, to int))
}

func (h *tabHostCollection) fireRailEdit(op string, from, to int) {
	if h.onRailEdit != nil {
		h.onRailEdit(h.node.ID, op, from, to)
	}
}

// railLen returns the rail length the adapter operates over: long enough to
// cover every kinds entry, every child (plus the spacer slots that own no
// child), and every label — mirroring ApplyTabsInOrder so the two agree on
// tabRailLen returns the rail length a tab host operates over: long enough
// to cover every kinds entry, every child (plus the spacer slots that own
// no child), and every label — mirroring ApplyTabsInOrder so the two agree
// on which rail entry owns which child.
func tabRailLen(node *models.NodeJSON) int {
	kinds := nodeops.GetTabKinds(node)
	n := len(kinds)
	if m := len(node.Children) + nodeops.SpacerCount(kinds); m > n {
		n = m
	}
	if m := len(nodeops.GetTabLabels(node)); m > n {
		n = m
	}
	return n
}

// which rail entry owns which child.
func (h *tabHostCollection) railLen() int {
	return tabRailLen(h.node)
}

// destRails returns the rail indices that own a child (every non-spacer
// entry), in rail order. A rail past the recorded kinds is a trailing
// default tab — the same rule ApplyTabsInOrder uses.
func (h *tabHostCollection) destRails() []int {
	kinds := nodeops.GetTabKinds(h.node)
	var out []int
	for r := 0; r < h.railLen(); r++ {
		kind := nodeops.TabKindTab
		if r < len(kinds) {
			kind = kinds[r]
		}
		if kind != nodeops.TabKindSpacer {
			out = append(out, r)
		}
	}
	return out
}

// childPosAt returns the Children index owned by rail r — the count of
// non-spacer entries before it. Rails past the recorded kinds each own the
// next child (trailing default tabs).
func childPosAt(kinds []string, rail int) int {
	n := 0
	for i := 0; i < rail; i++ {
		if i >= len(kinds) || kinds[i] != nodeops.TabKindSpacer {
			n++
		}
	}
	return n
}

func (h *tabHostCollection) Count() int { return len(h.destRails()) }

func (h *tabHostCollection) Label(i int) string {
	rails := h.destRails()
	if !inRange(i, len(rails)) {
		return ""
	}
	if labels := nodeops.GetTabLabels(h.node); rails[i] < len(labels) {
		return labels[rails[i]]
	}
	return ""
}

func (h *tabHostCollection) SetLabel(i int, label string) {
	rails := h.destRails()
	if !inRange(i, len(rails)) {
		return
	}
	r := rails[i]
	labels := nodeops.GetTabLabels(h.node)
	for len(labels) <= r {
		labels = append(labels, "")
	}
	labels[r] = label
	ensureProps(h.node)["tabLabels"] = labels
}

// DefaultLabel names a gear-added tab the way the canvas "+" does ("Tab N"),
// so the two entry points agree. OptionsForm prefers it over its generic
// "Option N" when the collection offers it. Exported: the defaultLabeler
// interface lives in cards, and unexported method names only match
// within their own package.
func (h *tabHostCollection) DefaultLabel(n int) string { return "Tab " + strconv.Itoa(n) }

func (h *tabHostCollection) Add(label string) int {
	if h.mint == nil {
		return -1 // no host allocator: can't mint a child node
	}
	if label == "" {
		label = h.DefaultLabel(len(h.destRails()) + 1)
	}
	child := h.mint("Container")
	kinds := nodeops.GetTabKinds(h.node)
	if !nodeops.HasNonTabKind(kinds) {
		// Plain rail: append, keeping the compact shape (no kinds prop for
		// a rail that never carried a spacer or action). The new tab's
		// badge is implicitly 0 (absent past the trimmed slice).
		labels := nodeops.GetTabLabels(h.node)
		h.node.Children = append(h.node.Children, child)
		ensureProps(h.node)["tabLabels"] = append(labels, label)
		rail := len(h.node.Children) - 1
		h.fireRailEdit("insert", rail, 0)
		return rail
	}
	// A new destination joins the destination block ahead of any trailing
	// spacer / action run — the same rehoming canvasAddTab does — so the
	// tab lands beside its siblings, not below the rail's menu.
	rl := h.railLen()
	rail := nodeops.LastDestinationRail(kinds) + 1
	if rail > rl {
		rail = rl
	}
	kinds = padKinds(kinds, rl)
	labels := padStrings(nodeops.GetTabLabels(h.node), rl)
	labels = nodeops.InsertStringAt(labels, rail, label)
	ensureProps(h.node)["tabLabels"] = labels
	kinds = nodeops.InsertStringAt(kinds, rail, nodeops.TabKindTab)
	h.node.Props["tabKinds"] = trimTabKinds(kinds)
	if len(nodeops.GetTabKinds(h.node)) == 0 {
		delete(h.node.Props, "tabKinds")
	}
	if icons := nodeops.GetTabIcons(h.node); len(icons) > 0 {
		h.node.Props["tabIcons"] = nodeops.InsertStringAt(padStrings(icons, rl), rail, "")
	}
	if badges := nodeops.GetTabBadges(h.node); len(badges) > 0 {
		nodeops.SetTabBadges(h.node, nodeops.InsertIntAt(padInts(badges, rl), rail, 0))
	}
	if actions := nodeops.GetTabActions(h.node); len(actions) > 0 {
		h.node.Props["tabActions"] = nodeops.InsertStringAt(padStrings(actions, rl), rail, "")
	}
	cp := childPosAt(nodeops.GetTabKinds(h.node), rail)
	if cp < 0 || cp > len(h.node.Children) {
		cp = len(h.node.Children)
	}
	h.node.Children = append(h.node.Children[:cp], append([]models.NodeJSON{child}, h.node.Children[cp:]...)...)
	h.fireRailEdit("insert", rail, 0)
	return childPosAt(nodeops.GetTabKinds(h.node), rail)
}

func (h *tabHostCollection) Remove(i int) {
	rails := h.destRails()
	if !inRange(i, len(rails)) {
		return
	}
	r := rails[i]
	kinds := nodeops.GetTabKinds(h.node)
	if cp := childPosAt(kinds, r); cp >= 0 && cp < len(h.node.Children) {
		h.node.Children = append(h.node.Children[:cp], h.node.Children[cp+1:]...)
	}
	if h.node.Props == nil {
		h.fireRailEdit("delete", r, 0)
		return // nothing labelled to splice
	}
	if labels := nodeops.GetTabLabels(h.node); r < len(labels) {
		h.node.Props["tabLabels"] = append(labels[:r], labels[r+1:]...)
	}
	if icons := nodeops.GetTabIcons(h.node); r < len(icons) {
		h.node.Props["tabIcons"] = append(icons[:r], icons[r+1:]...)
	}
	if badges := nodeops.GetTabBadges(h.node); r < len(badges) {
		nodeops.SetTabBadges(h.node, nodeops.RemoveIntAt(badges, r))
	}
	if actions := nodeops.GetTabActions(h.node); r < len(actions) {
		h.node.Props["tabActions"] = append(actions[:r], actions[r+1:]...)
	}
	h.fireRailEdit("delete", r, 0)
	if r < len(kinds) {
		kinds = append(kinds[:r], kinds[r+1:]...)
		h.node.Props["tabKinds"] = trimTabKinds(kinds)
		if len(nodeops.GetTabKinds(h.node)) == 0 {
			delete(h.node.Props, "tabKinds")
		}
	}
}

func (h *tabHostCollection) Move(from, to int) {
	rails := h.destRails()
	if !inRange(from, len(rails)) || !inRange(to, len(rails)) || from == to {
		return
	}
	rf, rt := rails[from], rails[to]
	rl := h.railLen()
	// Ownership follows the moved entry, not the position: remember which
	// child each old rail owned, move the rail entries, then rebuild the
	// children in the new rail order. Spacer-ness travels with its entry,
	// so a spacer that stayed put still owns no child.
	kinds := nodeops.GetTabKinds(h.node)
	oldChild := make(map[int]models.NodeJSON, len(rails))
	for _, o := range rails {
		if cp := childPosAt(kinds, o); cp >= 0 && cp < len(h.node.Children) {
			oldChild[o] = h.node.Children[cp]
		}
	}
	kinds = moveStr(padKinds(kinds, rl), rf, rt)
	ensureProps(h.node)["tabKinds"] = trimTabKinds(kinds)
	if len(nodeops.GetTabKinds(h.node)) == 0 {
		delete(h.node.Props, "tabKinds")
	}
	h.node.Props["tabLabels"] = moveStr(padStrings(nodeops.GetTabLabels(h.node), rl), rf, rt)
	if icons := nodeops.GetTabIcons(h.node); len(icons) > 0 {
		h.node.Props["tabIcons"] = moveStr(padStrings(icons, rl), rf, rt)
	}
	if badges := nodeops.GetTabBadges(h.node); len(badges) > 0 {
		nodeops.SetTabBadges(h.node, moveInts(padInts(badges, rl), rf, rt))
	}
	h.fireRailEdit("move", rf, rt)
	if actions := nodeops.GetTabActions(h.node); len(actions) > 0 {
		h.node.Props["tabActions"] = moveStr(padStrings(actions, rl), rf, rt)
	}
	order := make([]int, 0, rl)
	for p := 0; p < rl; p++ {
		order = append(order, p)
	}
	ordered := make([]models.NodeJSON, 0, len(h.node.Children))
	for _, o := range moveInts(order, rf, rt) {
		if c, ok := oldChild[o]; ok {
			ordered = append(ordered, c)
		}
	}
	h.node.Children = ordered
}

// ShellPages describes a MainWidget shell's page list for designer editing.
// Host is the page host (TabView or StackedWidget); Nav is the nav-button
// container for stack shells (nil for tab shells); Wires points at the live
// document wires so stack edits can maintain the nav buttons' Select wires.
// All pointers reach into the live document, so edits persist; the host's
// commit (fireChange → Reset + snapshot) picks them up in one undo step.
type ShellPages struct {
	Host  *models.NodeJSON
	Nav   *models.NodeJSON
	Wires *[]models.Wire
}

// ShellCollectionFor returns the page-list adapter for a resolved shell: the
// tab adapter for TabView hosts, the stack nav adapter for StackedWidget
// hosts. (nil,false) when sp has no host. Resolution (which host/nav the
// selection owns) lives in the host hook — this only adapts.
func ShellCollectionFor(sp *ShellPages) (OptionCollection, bool) {
	if sp == nil || sp.Host == nil {
		return nil, false
	}
	if sp.Host.Type == "TabView" {
		return &tabHostCollection{node: sp.Host}, true
	}
	return &stackNavCollection{host: sp.Host, nav: sp.Nav, wires: sp.Wires}, true
}

// stackNavCollection adapts a stack shell's pages (StackedWidget children
// titled by sibling nav buttons) to OptionCollection. Titles live on the nav
// buttons' text prop; structural edits keep host children, nav buttons, and
// Select wires in lockstep, then reindex every nav wire by nav order.
//
// A nil nav degrades to index-named rows (the plain-StackedWidget shape) so
// a shell whose chrome was deleted stays editable instead of gearless.
type stackNavCollection struct {
	host  *models.NodeJSON
	nav   *models.NodeJSON
	wires *[]models.Wire
	mint  ChildNodeFactory
}

func (c *stackNavCollection) SetMint(m ChildNodeFactory) { c.mint = m }

func (c *stackNavCollection) Count() int {
	if c.host == nil {
		return 0
	}
	return len(c.host.Children)
}

func (c *stackNavCollection) Label(i int) string {
	if c.host == nil || !inRange(i, len(c.host.Children)) {
		return ""
	}
	if c.nav != nil && inRange(i, len(c.nav.Children)) {
		if s, _ := c.nav.Children[i].Props["text"].(string); s != "" {
			return s
		}
	}
	if id := c.host.Children[i].ID; id != "" {
		return id
	}
	return fmt.Sprintf("Page %d", i+1)
}

func (c *stackNavCollection) SetLabel(i int, label string) {
	if c.nav == nil || !inRange(i, len(c.nav.Children)) {
		return
	}
	ensureProps(&c.nav.Children[i])["text"] = label
}

// DefaultLabel names a gear-added page the way the canvas "+" does
// ("Page N"), so the two entry points agree. OptionsForm prefers it over
// its generic "Option N" when the collection offers it (see DefaultLabel
// on tabHostCollection for why this is exported).
func (c *stackNavCollection) DefaultLabel(n int) string { return "Page " + strconv.Itoa(n) }

func (c *stackNavCollection) Add(label string) int {
	if c.mint == nil {
		return -1 // no host allocator: can't mint a child node
	}
	if label == "" {
		label = c.DefaultLabel(len(c.host.Children) + 1)
	}
	child := c.mint("Container")
	c.host.Children = append(c.host.Children, child)
	idx := len(c.host.Children) - 1
	if c.nav == nil {
		return idx
	}
	btn := c.mint("Button")
	if btn.Props == nil {
		btn.Props = map[string]interface{}{}
	}
	btn.Props["text"] = label
	c.nav.Children = append(c.nav.Children, btn)
	if c.wires != nil {
		*c.wires = append(*c.wires, models.Wire{
			SenderID: btn.ID, SenderType: "Button", SignalName: "Clicked",
			ReceiverID: c.host.ID, ReceiverType: "StackedWidget",
			Method: "Select", Args: []models.Arg{{Value: idx}},
		})
	}
	return idx
}

func (c *stackNavCollection) Remove(i int) {
	if c.host == nil || !inRange(i, len(c.host.Children)) {
		return
	}
	c.host.Children = append(c.host.Children[:i], c.host.Children[i+1:]...)
	removed := ""
	if c.nav != nil && inRange(i, len(c.nav.Children)) {
		removed = c.nav.Children[i].ID
		c.nav.Children = append(c.nav.Children[:i], c.nav.Children[i+1:]...)
	}
	if c.wires != nil {
		if removed != "" {
			kept := (*c.wires)[:0]
			for _, w := range *c.wires {
				if w.SenderID == removed && w.ReceiverID == c.host.ID && w.Method == "Select" {
					continue
				}
				kept = append(kept, w)
			}
			*c.wires = kept
		}
		c.reindexWires()
	}
}

func (c *stackNavCollection) Move(from, to int) {
	if c.host == nil || !inRange(from, len(c.host.Children)) || !inRange(to, len(c.host.Children)) || from == to {
		return
	}
	c.host.Children = nodeops.MoveNode(c.host.Children, from, to)
	if c.nav != nil {
		if inRange(from, len(c.nav.Children)) && inRange(to, len(c.nav.Children)) {
			c.nav.Children = nodeops.MoveNode(c.nav.Children, from, to)
		}
	}
	if c.wires != nil {
		c.reindexWires()
	}
}

// reindexWires rewrites every nav Select wire's arg to its sender's nav
// position, so remove/move can't leave a button pointing at its old page.
// Buttons without a wire gain a canonical one — a hand-deleted wire heals
// on the next structural edit instead of leaving a dead destination.
func (c *stackNavCollection) reindexWires() {
	if c.wires == nil || c.nav == nil || c.host == nil {
		return
	}
	bySender := map[string]int{}
	for k, w := range *c.wires {
		if w.ReceiverID == c.host.ID && w.Method == "Select" && len(w.Args) == 1 {
			bySender[w.SenderID] = k
		}
	}
	for j := range c.nav.Children {
		id := c.nav.Children[j].ID
		if k, ok := bySender[id]; ok {
			(*c.wires)[k].Args = []models.Arg{{Value: j}}
		} else if id != "" {
			*c.wires = append(*c.wires, models.Wire{
				SenderID: id, SenderType: "Button", SignalName: "Clicked",
				ReceiverID: c.host.ID, ReceiverType: "StackedWidget",
				Method: "Select", Args: []models.Arg{{Value: j}},
			})
		}
	}
}

// ensureProps returns the node's Props map, creating it on demand so
// editors can write into it.
func ensureProps(node *models.NodeJSON) map[string]interface{} {
	if node.Props == nil {
		node.Props = map[string]interface{}{}
	}
	return node.Props
}

// padKinds extends kinds to railLen with default nodeops.TabKindTab entries so rail
// splices land on the right slot of a legacy doc whose kinds prop is short.
func padKinds(kinds []string, railLen int) []string {
	out := append([]string(nil), kinds...)
	for len(out) < railLen {
		out = append(out, nodeops.TabKindTab)
	}
	return out
}

// padInts extends a rail-indexed int slice to railLen with 0 so rail
// splices land on the right slot when badges run short.
func padInts(s []int, railLen int) []int {
	out := append([]int(nil), s...)
	for len(out) < railLen {
		out = append(out, 0)
	}
	return out
}

// padStrings extends a rail-indexed string slice to railLen with "" so rail
// splices land on the right slot when labels/icons/actions run short.
func padStrings(s []string, railLen int) []string {
	out := append([]string(nil), s...)
	for len(out) < railLen {
		out = append(out, "")
	}
	return out
}

// trimTabKinds drops trailing nodeops.TabKindTab entries — the implicit default, so
// storing them is redundant. Empty when the whole rail was the default.
func trimTabKinds(kinds []string) []string {
	out := append([]string(nil), kinds...)
	for len(out) > 0 && out[len(out)-1] == nodeops.TabKindTab {
		out = out[:len(out)-1]
	}
	return out
}

// moveStr / moveInts reorder s[from] to final-space index to (remove then
// insert at to), matching moveNode so every adapter agrees with
// the OptionsForm's OnRowMoved contract.
func moveStr(s []string, from, to int) []string {
	v := s[from]
	s = append(s[:from], s[from+1:]...)
	return append(s[:to], append([]string{v}, s[to:]...)...)
}

func moveInts(s []int, from, to int) []int {
	v := s[from]
	s = append(s[:from], s[from+1:]...)
	return append(s[:to], append([]int{v}, s[to:]...)...)
}

// datasetOptionCollection adapts a shared static-list [models.Dataset] (its
// StaticItems) to OptionCollection, so a widget bound to the list edits the
// list itself — every subscribed widget follows on the next commit. The adapter
// holds a pointer into doc.Datasets, so edits persist; the host's commit rebuilds
// the canvas, re-SetSource-ing all targets from the updated items.
type datasetOptionCollection struct {
	ds *models.Dataset
}

func (d datasetOptionCollection) Count() int { return len(d.ds.StaticItems) }

func (d datasetOptionCollection) Label(i int) string {
	if !inRange(i, len(d.ds.StaticItems)) {
		return ""
	}
	return d.ds.StaticItems[i]
}

func (d datasetOptionCollection) SetLabel(i int, label string) {
	if inRange(i, len(d.ds.StaticItems)) {
		d.ds.StaticItems[i] = label
	}
}

func (d datasetOptionCollection) Add(label string) int {
	d.ds.StaticItems = append(d.ds.StaticItems, label)
	return len(d.ds.StaticItems) - 1
}

func (d datasetOptionCollection) Remove(i int) {
	if inRange(i, len(d.ds.StaticItems)) {
		d.ds.StaticItems = append(d.ds.StaticItems[:i], d.ds.StaticItems[i+1:]...)
	}
}

func (d datasetOptionCollection) Move(from, to int) {
	ss := d.ds.StaticItems
	if !inRange(from, len(ss)) || !inRange(to, len(ss)) || from == to {
		return
	}
	v := ss[from]
	ss = append(ss[:from], ss[from+1:]...)
	d.ds.StaticItems = append(ss[:to], append([]string{v}, ss[to:]...)...)
}

func inRange(i, n int) bool { return i >= 0 && i < n }
