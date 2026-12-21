package nodeops

import (
	"fmt"
	"strconv"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/menus"
)

// TabContainer is the small interface TabView and SidebarTabs both
// satisfy — enough for the canvas to add, remove, focus, label, and
// interleave spacers / action buttons on a tab rail without caring which
// orientation the strip uses.
type TabContainer interface {
	AddTab(label string, content core.Widget)
	AddSpacer() int
	AddActionTab(label string, onClick func()) int
	AddMenuAction(label string, items []menus.MenuItem) int
	RemoveTab(idx int)
	Select(idx int)
	SetTabLabel(idx int, label string)
	SetTabIconByName(idx int, semanticName string)
	SetTabBadgeCount(idx, n int)
	IsSpacer(idx int) bool
	IsAction(idx int) bool
}

// StepContainer is the canvas's view of a Stepper: a labeled-child host whose
// steps are added / removed / renamed by index. It is kept separate from
// TabContainer because a Stepper speaks step vocabulary and has no spacer /
// action / icon rail — each child is simply a step whose label rides on the
// child node's Props["stepLabel"] (mirroring MenuBar's menuBarTitle), so the
// canvas needs no parallel label array and delete / reorder fall out of the
// generic child machinery. *inputs.Stepper satisfies it.
type StepContainer interface {
	AddStep(label string, content core.Widget)
	InsertStep(idx int, label string, content core.Widget)
	RemoveStep(idx int)
	SetStepLabel(idx int, label string)
	SetActiveStep(idx int)
}

// Tab entry kinds carried in TabView/SidebarTabs node.Props["tabKinds"].
// Mirrors inputs.ButtonGroup's kindButton / kindSpacer / kindAction trio
// at the doc layer.
const (
	TabKindTab    = "tab"
	TabKindSpacer = "spacer"
	TabKindAction = "action"
)

// GetTabLabels returns the current `tabLabels` Props slice as
// []string. Returns an empty slice when the prop is missing or wrong
// type so callers can append unconditionally.
func GetTabLabels(node *models.NodeJSON) []string {
	raw, ok := node.Props["tabLabels"].([]string)
	if ok {
		return raw
	}
	// JSON round-trips produce []interface{}; convert lazily.
	if iface, ok := node.Props["tabLabels"].([]interface{}); ok {
		out := make([]string, 0, len(iface))
		for _, v := range iface {
			if s, ok := v.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

// NextTabLabel returns a default label for a new tab — matches the
// auto-naming TabView.AddChild does when it's not given an explicit
// label, so canvas-driven adds and pages saved with auto-named tabs
// look the same. Called after the child has been inserted into
// parent.Children, so the new child's index is len-1 and the
// 1-based label is len.
func NextTabLabel(parent *models.NodeJSON) string {
	return "Tab " + strconv.Itoa(len(parent.Children))
}

// GetTabIcons returns the `tabIcons` Props slice as []string (parallel
// to tabLabels — entry i is the semantic icon name for tab i, "" for
// none). Tolerates the []interface{} shape a goread round-trip produces.
func GetTabIcons(node *models.NodeJSON) []string {
	switch v := node.Props["tabIcons"].(type) {
	case []string:
		return v
	case []interface{}:
		out := make([]string, 0, len(v))
		for _, x := range v {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

// GetTabBadges returns the `tabBadges` Props slice as []int (parallel to
// tabLabels — entry i is tab i's badge count, 0 for none; the slice is
// shorter than the rail when trailing counts are 0, and absent when every
// count is 0). Tolerates every shape the prop arrives in: []int from a
// live edit, []interface{} of ints from the source parser, and
// float64s from a JSON round-trip.
func GetTabBadges(node *models.NodeJSON) []int {
	if node == nil {
		return nil
	}
	switch v := node.Props["tabBadges"].(type) {
	case []int:
		return append([]int(nil), v...)
	case []interface{}:
		out := make([]int, 0, len(v))
		for _, x := range v {
			out = append(out, badgeCountOf(x))
		}
		return out
	case []float64:
		out := make([]int, 0, len(v))
		for _, x := range v {
			out = append(out, int(x))
		}
		return out
	}
	return nil
}

// badgeCountOf coerces one stored tabBadges entry to its int count.
func badgeCountOf(x any) int {
	switch n := x.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	case float32:
		return int(n)
	}
	return 0
}

// SetTabBadges writes badges back as the `tabBadges` prop (rail-indexed
// ints), trimming trailing zeros and deleting the prop when every count
// is 0 — the compact shape goread/gowrite round-trip.
func SetTabBadges(node *models.NodeJSON, badges []int) {
	if node == nil {
		return
	}
	for len(badges) > 0 && badges[len(badges)-1] == 0 {
		badges = badges[:len(badges)-1]
	}
	if len(badges) == 0 {
		delete(node.Props, "tabBadges")
		return
	}
	if node.Props == nil {
		node.Props = map[string]interface{}{}
	}
	out := make([]interface{}, len(badges))
	for i, n := range badges {
		out[i] = n
	}
	node.Props["tabBadges"] = out
}

// TabBadgeAt returns tab idx's badge count (0 when unset).
func TabBadgeAt(node *models.NodeJSON, idx int) int {
	badges := GetTabBadges(node)
	if idx < 0 || idx >= len(badges) {
		return 0
	}
	return badges[idx]
}

// InsertIntAt returns s with v spliced in at index i (clamped to [0,len]).
func InsertIntAt(s []int, i int, v int) []int {
	if i < 0 || i > len(s) {
		i = len(s)
	}
	out := make([]int, 0, len(s)+1)
	out = append(out, s[:i]...)
	out = append(out, v)
	out = append(out, s[i:]...)
	return out
}

// RemoveIntAt returns s without index i (no-op out of range).
func RemoveIntAt(s []int, i int) []int {
	if i < 0 || i >= len(s) {
		return s
	}
	return append(s[:i:i], s[i+1:]...)
}

// MoveInt reorders s[from] to final-space index to (remove then insert),
// matching MoveNode's semantics.
func MoveInt(s []int, from, to int) []int {
	if from < 0 || from >= len(s) || to < 0 || to >= len(s) || from == to {
		return s
	}
	v := s[from]
	s = append(s[:from], s[from+1:]...)
	return InsertIntAt(s, to, v)
}

// RetargetTabBadgeBindingsInsert shifts every TabBadgeCount binding on
// target at rail >= insertRail up by one, following the tab that moved
// down when a new rail slot was inserted there.
func RetargetTabBadgeBindingsInsert(doc *models.Document, target string, insertRail int) {
	if doc == nil {
		return
	}
	for i := range doc.RecordBindings {
		for j := range doc.RecordBindings[i].Fields {
			f := &doc.RecordBindings[i].Fields[j]
			if f.Target == target && f.Field == "TabBadgeCount" && f.TabIndex >= insertRail {
				f.TabIndex++
			}
		}
	}
}

// RetargetTabBadgeBindingsDelete drops target's TabBadgeCount binding at
// rail and shifts every later one down by one, following the tabs that
// closed ranks when a tab was deleted.
func RetargetTabBadgeBindingsDelete(doc *models.Document, target string, rail int) {
	if doc == nil {
		return
	}
	for i := range doc.RecordBindings {
		fields := doc.RecordBindings[i].Fields[:0]
		for _, f := range doc.RecordBindings[i].Fields {
			if f.Target == target && f.Field == "TabBadgeCount" {
				if f.TabIndex == rail {
					continue
				}
				if f.TabIndex > rail {
					f.TabIndex--
				}
			}
			fields = append(fields, f)
		}
		doc.RecordBindings[i].Fields = fields
	}
}

// RetargetTabBadgeBindingsMove re-indexes target's TabBadgeCount bindings
// for a tab moved from rail from to rail to (remove-then-insert, matching
// MoveInt): the binding follows its tab, and the tabs it jumped shift the
// other way.
func RetargetTabBadgeBindingsMove(doc *models.Document, target string, from, to int) {
	if doc == nil || from == to {
		return
	}
	for i := range doc.RecordBindings {
		for j := range doc.RecordBindings[i].Fields {
			f := &doc.RecordBindings[i].Fields[j]
			if f.Target != target || f.Field != "TabBadgeCount" {
				continue
			}
			switch {
			case f.TabIndex == from:
				f.TabIndex = to
			case from < to && f.TabIndex > from && f.TabIndex <= to:
				f.TabIndex--
			case to < from && f.TabIndex >= to && f.TabIndex < from:
				f.TabIndex++
			}
		}
	}
}

// DropTabBadgeBindingAt drops target's TabBadgeCount binding at rail
// without shifting the others — a tab that stopped being a tab (kind
// change to spacer/action) loses its badge but keeps its neighbours'
// indices.
func DropTabBadgeBindingAt(doc *models.Document, target string, rail int) {
	if doc == nil {
		return
	}
	for i := range doc.RecordBindings {
		fields := doc.RecordBindings[i].Fields[:0]
		for _, f := range doc.RecordBindings[i].Fields {
			if f.Target == target && f.Field == "TabBadgeCount" && f.TabIndex == rail {
				continue
			}
			fields = append(fields, f)
		}
		doc.RecordBindings[i].Fields = fields
	}
}

// GetTabKinds returns node.Props["tabKinds"] as []string, tolerating the
// []interface{} shape goread produces. When the prop is missing, the
// caller should treat every existing rail position as TabKindTab — the
// pre-sparse-rail data model.
func GetTabKinds(node *models.NodeJSON) []string {
	if v, ok := node.Props["tabKinds"].([]string); ok {
		return append([]string(nil), v...)
	}
	if v, ok := node.Props["tabKinds"].([]interface{}); ok {
		out := make([]string, 0, len(v))
		for _, x := range v {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

// GetTabActions returns node.Props["tabActions"] as []string. Index i is
// the click-handler name for rail entry i when its kind is TabKindAction
// (empty otherwise).
func GetTabActions(node *models.NodeJSON) []string {
	if v, ok := node.Props["tabActions"].([]string); ok {
		return append([]string(nil), v...)
	}
	if v, ok := node.Props["tabActions"].([]interface{}); ok {
		out := make([]string, 0, len(v))
		for _, x := range v {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

// EnsureTabKindsLen grows tabKinds (and writes it back) until it covers
// railLen entries, defaulting new slots to TabKindTab. Returns the
// resulting slice. Used when the doc came from an older save (no kinds
// prop) and we need a kinds entry at a specific rail index.
func EnsureTabKindsLen(node *models.NodeJSON, railLen int) []string {
	kinds := GetTabKinds(node)
	for len(kinds) < railLen {
		kinds = append(kinds, TabKindTab)
	}
	node.Props["tabKinds"] = kinds
	return kinds
}

// EnsureTabActionsLen grows tabActions (and writes it back) until it covers
// railLen entries, padding with empty strings.
func EnsureTabActionsLen(node *models.NodeJSON, railLen int) []string {
	actions := GetTabActions(node)
	for len(actions) < railLen {
		actions = append(actions, "")
	}
	node.Props["tabActions"] = actions
	return actions
}

// HasNonTabKind reports whether the rail carries any spacer or action entry —
// the only case where a new destination must be re-homed rather than appended.
func HasNonTabKind(kinds []string) bool {
	for _, k := range kinds {
		if k == TabKindSpacer || k == TabKindAction {
			return true
		}
	}
	return false
}

// LastDestinationRail returns the rail index of the last TabKindTab entry, or
// -1 when the rail has none. A new destination is inserted at +1 so it joins
// the destination block ahead of any trailing spacer / action.
func LastDestinationRail(kinds []string) int {
	last := -1
	for i, k := range kinds {
		if k == TabKindTab {
			last = i
		}
	}
	return last
}

// InsertStringAt returns s with v spliced in at index i (clamped to [0,len]).
func InsertStringAt(s []string, i int, v string) []string {
	if i < 0 || i > len(s) {
		i = len(s)
	}
	out := make([]string, 0, len(s)+1)
	out = append(out, s[:i]...)
	out = append(out, v)
	out = append(out, s[i:]...)
	return out
}

// SpacerCount counts spacer kinds — used so ApplyTabsInOrder can derive a
// rail length large enough to cover every Children entry (which is owned
// by a non-spacer kind) plus the spacer slots that don't own a child.
func SpacerCount(kinds []string) int {
	n := 0
	for _, k := range kinds {
		if k == TabKindSpacer {
			n++
		}
	}
	return n
}

// ButtonGroupMemberList returns node.Props["members"] as a []interface{},
// migrating a legacy buttonLabels []string in place when present and
// ensuring node.Props["members"] is set. The returned slice is the live
// prop value, so callers can append/splice and write it straight back.
func ButtonGroupMemberList(node *models.NodeJSON) []interface{} {
	if node.Props == nil {
		node.Props = map[string]interface{}{}
	}
	if raw, ok := node.Props["members"]; ok {
		s := AsInterfaceSlice(raw)
		node.Props["members"] = s
		return s
	}
	// Migrate legacy buttonLabels → members.
	var labels []string
	switch v := node.Props["buttonLabels"].(type) {
	case []string:
		labels = v
	case []interface{}:
		for _, x := range v {
			if s, ok := x.(string); ok {
				labels = append(labels, s)
			}
		}
	}
	delete(node.Props, "buttonLabels")
	members := make([]interface{}, len(labels))
	for i, s := range labels {
		members[i] = map[string]interface{}{"Label": s}
	}
	node.Props["members"] = members
	return members
}

// tabRailLen returns the rail length a tab host operates over: long enough
// to cover every kinds entry, every child (plus the spacer slots that own
// no child), and every label — mirroring ApplyTabsInOrder so the two agree
// on which rail entry owns which child.
func tabRailLen(node *models.NodeJSON) int {
	kinds := GetTabKinds(node)
	n := len(kinds)
	if m := len(node.Children) + SpacerCount(kinds); m > n {
		n = m
	}
	if m := len(GetTabLabels(node)); m > n {
		n = m
	}
	return n
}

// childPosAt returns the Children index owned by rail r — the count of
// non-spacer entries before it. Rails past the recorded kinds each own the
// next child (trailing default tabs).
func childPosAt(kinds []string, rail int) int {
	n := 0
	for i := 0; i < rail; i++ {
		if i >= len(kinds) || kinds[i] != TabKindSpacer {
			n++
		}
	}
	return n
}

// TabPageRails returns the rail indices owning page content: Tab-kind
// entries (plus rails past the recorded kinds, the trailing-default-tab
// rule ApplyTabsInOrder uses). Spacer rails own no child and action menu
// hosts are chrome, not pages — both are skipped, so a re-skin carries
// pages without duplicating chrome or misaligning labels past a spacer.
// Exported for the shell transplant, which shares the rail model.
func TabPageRails(node *models.NodeJSON) []int {
	if node == nil {
		return nil
	}
	kinds := GetTabKinds(node)
	var out []int
	for r := 0; r < tabRailLen(node); r++ {
		kind := TabKindTab
		if r < len(kinds) {
			kind = kinds[r]
		}
		if kind == TabKindTab {
			out = append(out, r)
		}
	}
	return out
}

// TabChildPosAt returns the Children index owned by rail r — the count of
// non-spacer entries before it. Exported alongside TabPageRails.
func TabChildPosAt(node *models.NodeJSON, rail int) int {
	if node == nil {
		return 0
	}
	return childPosAt(GetTabKinds(node), rail)
}

// MoveNode reorders s[from] to final-space index to (remove then
// insert at to), matching glimmer's move semantics so every adapter agrees
// with the OptionsForm's OnRowMoved contract.
func MoveNode(s []models.NodeJSON, from, to int) []models.NodeJSON {
	v := s[from]
	s = append(s[:from], s[from+1:]...)
	return append(s[:to], append([]models.NodeJSON{v}, s[to:]...)...)
}

// PropStrings coerces a node.Props value into a []string, tolerating both the
// []string a live setter stores and the []interface{} the source parser yields.
func PropStrings(v any) []string {
	switch s := v.(type) {
	case []string:
		return append([]string(nil), s...)
	case []interface{}:
		out := make([]string, 0, len(s))
		for _, e := range s {
			if str, ok := e.(string); ok {
				out = append(out, str)
			} else {
				out = append(out, fmt.Sprintf("%v", e))
			}
		}
		return out
	default:
		return nil
	}
}

// PromotableToSharedList reports whether a widget type's literal option list can
// be lifted into a shared string source — the SelectableList family, which
// exposes SetSource(data.PagedSource[string]). ComboBox binds via the wizard
// (never this popover); ButtonGroup drives the same seam but stores members as
// maps rather than a string list, so it binds to a query (the popover's "Bind
// to data…" footer) without sharing. Membership is the same list as the
// inline-popover adapters': a new dual-appetite selector edits both places.
func PromotableToSharedList(nodeType string) bool {
	switch nodeType {
	case "RadioButton", "Checkbox":
		return true
	}
	return false
}

// AsInterfaceSlice normalises a prop value into a []interface{}. Handles the
// already-correct case, a []string (a live widget's typed slice prop written
// straight into Props — e.g. SelectableList.Options via the canvas in-place
// edit hook), and (defensively) a []map slice that some code paths might
// produce before the first round-trip.
func AsInterfaceSlice(v interface{}) []interface{} {
	switch s := v.(type) {
	case []interface{}:
		return s
	case []string:
		// Without this case the slice editor reads a []string options prop as
		// empty and then overwrites it on the next add — the field looks like
		// it lost its values.
		out := make([]interface{}, len(s))
		for i := range s {
			out[i] = s[i]
		}
		return out
	case []map[string]interface{}:
		out := make([]interface{}, len(s))
		for i := range s {
			out[i] = s[i]
		}
		return out
	}
	return []interface{}{}
}

// AppShellPageTitle returns the default title for page i (0-based) of an
// AppShell. Both the live canvas path and the rebuild-from-JSON path use it,
// so live and rebuilt shells agree. i is the page's index in the shell.
func AppShellPageTitle(i int) string {
	return fmt.Sprintf("Page %d", i+1)
}

// Aliases kept for callers that name the helper differently.
func AppShellPageTitleAt(i int) string      { return AppShellPageTitle(i) }
func NextAppShellPageTitle(i int) string    { return AppShellPageTitle(i) }
func DefaultAppShellPageTitle(i int) string { return AppShellPageTitle(i) }

// GetPageBadges returns the `pageBadges` Props slice of an AppShell node as
// []int, parallel to its pages: entry i is page i's count badge, 0 when it
// has none. It tolerates the shapes the value arrives in — []int from a live
// edit, []interface{} of ints from the source parser, float64s from a JSON
// round-trip — the same tolerance GetTabBadges gives a tab rail. A count of
// zero leaves no entry, so a shell with no badges reads as nil.
func GetPageBadges(node *models.NodeJSON) []int {
	if node == nil {
		return nil
	}
	switch v := node.Props["pageBadges"].(type) {
	case []int:
		return append([]int(nil), v...)
	case []interface{}:
		out := make([]int, 0, len(v))
		for _, x := range v {
			out = append(out, badgeCountOf(x))
		}
		return out
	case []float64:
		out := make([]int, 0, len(v))
		for _, x := range v {
			out = append(out, int(x))
		}
		return out
	}
	return nil
}

// SetPageBadges writes per-page counts back as the `pageBadges` prop,
// trimming trailing zeros and deleting the prop when every count is 0 — the
// compact shape the shell round-trip reads and writes.
func SetPageBadges(node *models.NodeJSON, badges []int) {
	if node == nil {
		return
	}
	for len(badges) > 0 && badges[len(badges)-1] == 0 {
		badges = badges[:len(badges)-1]
	}
	if len(badges) == 0 {
		delete(node.Props, "pageBadges")
		return
	}
	if node.Props == nil {
		node.Props = map[string]interface{}{}
	}
	out := make([]interface{}, len(badges))
	for i, n := range badges {
		out[i] = n
	}
	node.Props["pageBadges"] = out
}

// MovePageBadge follows a page's badge count to its new page index when
// pages are reordered: badges[from] lands at badges[to] and the pages it
// jumped shift the other way (remove-then-insert, matching MoveInt).
func MovePageBadge(badges []int, from, to int) []int {
	if from < 0 || from >= len(badges) || to < 0 || to >= len(badges) || from == to {
		return badges
	}
	v := badges[from]
	badges = append(badges[:from:from], badges[from+1:]...)
	return InsertIntAt(badges, to, v)
}

// RetargetPageBadgeBindings re-points every AppShell badge binding on
// target from its old page order to its new one: oldPage is that page's
// index before the migration and the binding's new index is its position
// among the transplanted pages. A binding whose page did not survive the
// migration is dropped — there is no destination to feed.
func RetargetPageBadgeBindings(doc *models.Document, target string, oldToNew map[int]int) {
	if doc == nil {
		return
	}
	for i := range doc.RecordBindings {
		fields := doc.RecordBindings[i].Fields[:0]
		for _, f := range doc.RecordBindings[i].Fields {
			if f.Target == target && f.Field == "PageBadgeCount" {
				newIndex, ok := oldToNew[f.TabIndex]
				if !ok {
					continue
				}
				f.TabIndex = newIndex
			}
			fields = append(fields, f)
		}
		doc.RecordBindings[i].Fields = fields
	}
}
