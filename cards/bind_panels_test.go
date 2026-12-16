package cards

import (
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/predicate"
)

// panelDataset is a table-bound dataset the panel tests edit in place.
func panelDataset(table string) *models.Dataset {
	return &models.Dataset{Name: "t", Target: "t", Op: ops.TableQuery{Field: table}}
}

// panelEnv resolves ds and a fixed tickets schema, the way the shell's
// closures resolve the live document.
func panelEnv(ds **models.Dataset) BindEnv {
	return BindEnv{
		Dataset: func() *models.Dataset { return *ds },
		Table: func() string {
			if *ds == nil || (*ds).Op == nil {
				return ""
			}
			return (*ds).Op.(ops.TableQuery).Field
		},
		Columns: func(string) []string { return []string{"title", "priority", "state"} },
	}
}

// changes counts a panel's publications, split by kind.
type changes struct{ structural, dataOnly int }

func (c *changes) record(ch BindChange) {
	if ch.Structural {
		c.structural++
	} else {
		c.dataOnly++
	}
}

// The source panel hosts whatever picker the shell mounts, and its aggregate
// section is a value sink's alone: hidden for every other target, hidden
// until a table is bound, defaulted to count when shown.
func TestBindSourcePanel_AggregateIsValueSinkOnly(t *testing.T) {
	ds := panelDataset("tickets")
	p := NewBindSourcePanel(panelEnv(&ds))
	section, _ := core.FindByID(p, "AggSection").(*inputs.Container)
	if section == nil {
		t.Fatal("AggSection missing")
	}

	p.SetDataset(ds)
	if section.IsVisible() {
		t.Error("aggregate section must hide for a non-value target")
	}
	if ds.Aggregate != nil {
		t.Error("a non-value target must not author an aggregate")
	}

	p.SetAggregate(true)
	p.SetDataset(ds)
	if !section.IsVisible() {
		t.Error("aggregate section must show for a bound value sink")
	}
	if ds.Aggregate == nil || ds.Aggregate.Func != models.AggCount {
		t.Errorf("aggregate = %+v, want defaulted count", ds.Aggregate)
	}

	p.SetDataset(nil)
	if section.IsVisible() {
		t.Error("aggregate section must hide while the value sink is unbound")
	}

	picker := inputs.NewLabel("stand-in-picker", "picker")
	p.SetPicker(picker)
	if core.FindByID(p, "stand-in-picker") == nil {
		t.Error("SetPicker did not mount the host's picker")
	}
}

// Aggregate edits land on the dataset and publish a structural change; count
// clears the column and hides its picker (dead control otherwise).
func TestBindSourcePanel_AggregateEdits(t *testing.T) {
	ds := panelDataset("tickets")
	p := NewBindSourcePanel(panelEnv(&ds))
	var got changes
	p.SubscribeChanged(got.record)
	p.SetAggregate(true)
	p.SetDataset(ds)
	if got.structural+got.dataOnly != 0 {
		t.Fatalf("mirroring the dataset published %+v, want nothing", got)
	}

	p.ApplyAggFunc(1)
	p.SetDataset(ds)
	col, _ := core.FindByID(p, "AggColumn").(*inputs.ComboBox)
	if ds.Aggregate.Func != models.AggSum || col == nil || !col.IsVisible() {
		t.Fatalf("sum: aggregate = %+v, column visible = %v", ds.Aggregate, col != nil && col.IsVisible())
	}
	p.ApplyAggColumn("priority")
	if ds.Aggregate.Column != "priority" {
		t.Errorf("column = %q, want priority", ds.Aggregate.Column)
	}
	p.ApplyAggFunc(0)
	p.SetDataset(ds)
	if ds.Aggregate.Func != models.AggCount || ds.Aggregate.Column != "" || col.IsVisible() {
		t.Errorf("count: aggregate = %+v, column visible = %v; want count, no column, hidden picker", ds.Aggregate, col.IsVisible())
	}
	if got.structural != 3 {
		t.Errorf("structural changes = %d, want one per edit (3)", got.structural)
	}
}

// Add condition authors one constant clause on the first field the filter
// does not constrain yet, and nothing once every field is taken or there is
// no dataset.
func TestBindFilterPanel_AddClause(t *testing.T) {
	ds := panelDataset("tickets")
	p := NewBindFilterPanel(panelEnv(&ds))
	var got changes
	p.SubscribeChanged(got.record)
	p.SetFields([]string{"title", "state"})
	p.SetDataset(ds)

	p.AddClause()
	p.AddClause()
	p.AddClause()
	if len(ds.Filter) != 2 {
		t.Fatalf("filter = %+v, want title and state once each", ds.Filter)
	}
	if ref := ds.Filter["title"]; ref.Kind != models.RefKindConstant {
		t.Errorf("seeded clause = %+v, want a constant", ref)
	}
	if got.structural != 2 {
		t.Errorf("structural changes = %d, want 2 (the third add had no free field)", got.structural)
	}

	ds = nil
	p.AddClause()
	if got.structural != 2 {
		t.Error("an unbound target must not author a clause")
	}
}

// The audience card authors ordinary dataset clauses: the scope radio pins
// scope, the switches pin is-null clauses. A reopened dialog re-checks its
// own clauses instead of duplicating them, and mirroring publishes nothing.
func TestBindFilterPanel_Audience(t *testing.T) {
	ds := panelDataset("Notifications")
	dsp := &ds
	p := NewBindFilterPanel(panelEnv(dsp))
	var got changes
	p.SubscribeChanged(got.record)
	p.SetOptions(FilterOptions{Audience: true})
	if !p.AudienceVisible() {
		t.Fatal("audience card must show when the target opts in")
	}
	p.SetDataset(ds)
	if got.structural+got.dataOnly != 0 {
		t.Fatalf("mirroring a fresh feed published %+v, want nothing", got)
	}
	if p.audienceRadio.SelectedIndex != 0 || p.hideDismissed.SwitchOn() || p.unreadOnly.SwitchOn() {
		t.Fatal("a fresh feed must mirror All / show-all / all-read")
	}

	p.ApplyAudience(2)
	p.ApplyHideDismissed(true)
	p.ApplyUnreadOnly(true)
	if got.structural != 3 {
		t.Fatalf("structural changes = %d, want one per audience edit (3)", got.structural)
	}
	if ref := ds.Filter["scope"]; !ref.Equal(models.RefConstant("group")) {
		t.Errorf("scope clause = %+v, want the group constant", ref)
	}
	if ref := ds.Filter["dismissed_at"]; !IsNotificationsNullClause(ref) {
		t.Errorf("dismissed clause = %+v, want the is-null clause", ref)
	}
	if ref := ds.Filter["read_at"]; !IsNotificationsNullClause(ref) {
		t.Errorf("read clause = %+v, want the is-null clause", ref)
	}

	// Reopen: a new panel over the same dataset re-checks the cards, and a
	// mirror publishes nothing and duplicates nothing.
	q := NewBindFilterPanel(panelEnv(dsp))
	var reopened changes
	q.SubscribeChanged(reopened.record)
	q.SetOptions(FilterOptions{Audience: true})
	q.SetDataset(ds)
	if q.audienceRadio.SelectedIndex != 2 {
		t.Errorf("reopened scope radio = %d, want the group row (2)", q.audienceRadio.SelectedIndex)
	}
	if !q.hideDismissed.SwitchOn() || !q.unreadOnly.SwitchOn() {
		t.Error("reopened switches must re-check Hide-dismissed and Unread-only")
	}
	if reopened.structural+reopened.dataOnly != 0 {
		t.Errorf("reopen mirror published %+v, want nothing", reopened)
	}
	if len(ds.Filter) != 3 {
		t.Errorf("reopen duplicated clauses: %+v", ds.Filter)
	}

	// All removes the scope clause, the switches clear theirs, and a target
	// that doesn't opt in hides the card.
	q.ApplyAudience(0)
	q.ApplyHideDismissed(false)
	q.ApplyUnreadOnly(false)
	if len(ds.Filter) != 0 {
		t.Errorf("clearing the card left %+v, want no audience clauses", ds.Filter)
	}
	r := NewBindFilterPanel(panelEnv(dsp))
	r.SetOptions(FilterOptions{})
	if r.AudienceVisible() {
		t.Error("audience card must hide when the target doesn't opt in")
	}
}

// The panel's tree is fully declared: the audience switches live in the
// designed file under their hosts, and the slice editor declares under the
// slice host. Representative data in every mode shows the same child ids —
// the editor reads nil until a series spec exists, keeps its identity
// across mirrors, and hides with its host when the spec departs.
func TestBindFilterPanel_ChildIDs(t *testing.T) {
	hostKids := func(t *testing.T, root core.Widget, id string) []string {
		t.Helper()
		host, _ := core.FindByID(root, id).(*inputs.Container)
		if host == nil {
			t.Fatalf("%s missing", id)
		}
		var out []string
		for _, ch := range host.Children() {
			out = append(out, ch.ID())
		}
		return out
	}
	kidsEqual := func(t *testing.T, got []string, want ...string) {
		t.Helper()
		if len(got) != len(want) {
			t.Fatalf("children = %q, want %q", got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("children = %q, want %q", got, want)
			}
		}
	}
	switchKids := func(t *testing.T, root core.Widget, id string) {
		t.Helper()
		if _, ok := core.FindByID(root, id).(*inputs.ButtonGroup); !ok {
			t.Fatalf("%s missing", id)
		}
		for _, suffix := range []string{"_btn_0", "_btn_1"} {
			if core.FindByID(root, id+suffix) == nil {
				t.Errorf("%s%s missing", id, suffix)
			}
		}
	}

	// Rows mode: the switches declare under their hosts, the slice editor
	// declares under its host but reads nil without a spec.
	ds := panelDataset("tickets")
	p := NewBindFilterPanel(panelEnv(&ds))
	kidsEqual(t, hostKids(t, p, "HideDismissedHost"), "HideDismissed")
	kidsEqual(t, hostKids(t, p, "UnreadOnlyHost"), "UnreadOnly")
	switchKids(t, p, "HideDismissed")
	switchKids(t, p, "UnreadOnly")
	kidsEqual(t, hostKids(t, p, "SeriesFilterHost"), "SeriesFilterEd")
	if p.SliceEditor() != nil {
		t.Error("no slice editor without a query to slice")
	}

	// Slice mode with a series spec: the designed editor serves.
	sp, dsp, got := slicePanel(t)
	sds := seedSliceSpec(sp, dsp)
	kidsEqual(t, hostKids(t, sp, "SeriesFilterHost"), "SeriesFilterEd")
	ed := sp.SliceEditor()
	if ed == nil {
		t.Fatal("a bound chart must serve the slice editor")
	}
	switchKids(t, sp, "HideDismissed")
	switchKids(t, sp, "UnreadOnly")

	// A mirror keeps the designed editor (and publishes nothing).
	before := *got
	sp.SetDataset(sds)
	if *got != before {
		t.Errorf("mirroring published %+v, want nothing", *got)
	}
	kidsEqual(t, hostKids(t, sp, "SeriesFilterHost"), "SeriesFilterEd")
	if sp.SliceEditor() != ed {
		t.Error("a mirror must keep the designed editor, not rebuild it")
	}

	// The spec departs: the editor reads nil again, the tree unchanged.
	sds.Series = nil
	sp.SetDataset(sds)
	kidsEqual(t, hostKids(t, sp, "SeriesFilterHost"), "SeriesFilterEd")
	if sp.SliceEditor() != nil {
		t.Error("no slice editor without a series spec")
	}
	switchKids(t, sp, "HideDismissed")
	switchKids(t, sp, "UnreadOnly")
}

// ---- Notifications bind panel (Plan 79 step 4) ------------------------------

// notificationsBindPanelEnv is panelEnv plus the target node (so the mapping
// props resolve) and the notification columns the seed prefills from.
func notificationsBindPanelEnv(ds **models.Dataset, node *models.NodeJSON) BindEnv {
	env := panelEnv(ds)
	env.Node = func() *models.NodeJSON { return node }
	env.SourceFields = func() []string { return []string{"title", "body", "severity", "scope", "created_at"} }
	return env
}

// Seeding prefills by exact name and never touches an authored prop; the
// projection mirrors the mapped columns for the feed emitter; Title is the
// one required field.
func TestNotificationsBindPanel_SeedAndRequired(t *testing.T) {
	node := &models.NodeJSON{Type: "NotificationList", ID: "feed", Props: map[string]interface{}{
		"BodyField": "headline", // authored: the seed must keep it
	}}
	ds := panelDataset("Notifications")
	dsp := &ds
	p := NewNotificationsBindPanel(notificationsBindPanelEnv(dsp, node))
	var got changes
	p.SubscribeChanged(got.record)
	p.Snap(ds)
	p.Seed(ds)
	p.SetDataset(ds)
	m := map[string]string{}
	for _, f := range notificationsBindFields {
		if v, _ := node.Props[f.prop].(string); v != "" {
			m[f.prop] = v
		}
	}
	want := map[string]string{
		"TitleField": "title", "BodyField": "headline", "SeverityField": "severity",
		"TimeField": "created_at", "ScopeField": "scope",
	}
	if len(m) != len(want) {
		t.Fatalf("mapping = %+v, want %+v", m, want)
	}
	for k, v := range want {
		if m[k] != v {
			t.Errorf("mapping[%s] = %q, want %q", k, m[k], v)
		}
	}
	if got.structural+got.dataOnly != 0 {
		t.Errorf("seeding published %+v — seeding is not an edit", got)
	}
	// The projection mirrors the mapped columns in field order, deduped.
	var proj []string
	for _, c := range ds.Columns {
		proj = append(proj, c.Field)
	}
	wantProj := []string{"title", "headline", "severity", "created_at", "scope"}
	if len(proj) != len(wantProj) {
		t.Fatalf("projection = %v, want %v", proj, wantProj)
	}
	for i := range wantProj {
		if proj[i] != wantProj[i] {
			t.Fatalf("projection = %v, want %v", proj, wantProj)
		}
	}
	// Title mapped: Done is free, with the all-mapped status.
	if reason := p.DoneReason(); reason != "" {
		t.Errorf("DoneReason = %q, want empty once Title maps", reason)
	}

	// Clearing Title blocks Done with the reason; clearing an optional
	// field drops its prop and its projection entry.
	p.applySlot("TitleField", "")
	if reason := p.DoneReason(); reason == "" {
		t.Error("DoneReason must name the missing Title mapping")
	} else if l, _ := core.FindByID(p, "NotifStatus").(*inputs.Label); l == nil || l.Text != reason {
		t.Error("the status line must carry the Done reason")
	}
	p.applySlot("TitleField", "title")
	p.applySlot("BodyField", "")
	if _, ok := node.Props["BodyField"]; ok {
		t.Error("clearing an optional field must delete its prop (the widget default applies)")
	}
	for _, c := range ds.Columns {
		if c.Field == "headline" {
			t.Errorf("projection kept the unmapped column: %+v", ds.Columns)
		}
	}
	if got.structural != 3 {
		t.Errorf("structural changes = %d, want 3 (title clear, title set, body clear)", got.structural)
	}
}

// The density variant rides the Bind step: absent reads as Default, a pick
// persists on the node.
func TestNotificationsBindPanel_Variant(t *testing.T) {
	node := &models.NodeJSON{Type: "NotificationList", ID: "feed"}
	ds := panelDataset("Notifications")
	dsp := &ds
	p := NewNotificationsBindPanel(notificationsBindPanelEnv(dsp, node))
	p.SetDataset(ds)
	if p.variant.SelectedIndex != 0 {
		t.Error("absent variant must mirror Default")
	}
	p.applyVariant("Compact")
	if node.Props["VariantName"] != "Compact" {
		t.Errorf("VariantName = %v, want Compact", node.Props["VariantName"])
	}
	q := NewNotificationsBindPanel(notificationsBindPanelEnv(dsp, node))
	q.SetDataset(ds)
	if q.variant.SelectedIndex != 1 {
		t.Error("reopened panel must mirror the Compact pick")
	}
}

// The match count hides with no server rather than showing a stale or zero
// number, and SetCount shows the fetched count.
func TestBindFilterPanel_CountHidesWithoutServer(t *testing.T) {
	ds := panelDataset("tickets")
	p := NewBindFilterPanel(panelEnv(&ds))
	p.SetDataset(ds)
	p.SetCount(7)
	if l := p.CountLabel(); l == nil || !l.IsVisible() || l.Text != "7 rows match" {
		t.Fatalf("count label = %+v, want visible \"7 rows match\"", l)
	}
	p.SetCount(-1)
	if p.CountLabel().IsVisible() {
		t.Error("a negative count must hide the caption")
	}
	if p.ClausesHost() == nil || p.AddButton() == nil {
		t.Error("the clause host and Add condition must resolve for the shell")
	}
	p.SetPrompt("Which cards show?")
	if l, _ := core.FindByID(p, "FilterPrompt").(*inputs.Label); l == nil || l.Text != "Which cards show?" {
		t.Error("SetPrompt did not word the step's question")
	}
}

// The Notifications target locks the Source step to its one known table:
// the locked card names it with the reason, instead of a table picker.
func TestBindSourcePanel_NotificationsLock(t *testing.T) {
	ds := panelDataset("Notifications")
	p := NewBindSourcePanel(panelEnv(&ds))
	if p.LockedTableVisible() {
		t.Fatal("locked card must hide for other targets")
	}
	p.SetLockedTable("Notifications", "Notices are addressed by the server — one known table. Standalone unbinds.")
	if !p.LockedTableVisible() {
		t.Fatal("locked card must show for the Notifications target")
	}
	if l, _ := core.FindByID(p, "LockedTable").(*inputs.Label); l == nil || l.Text != "Notifications" {
		t.Errorf("locked table = %+v, want the Notifications table", l)
	}
	if l, _ := core.FindByID(p, "LockedHint").(*inputs.Label); l == nil || l.Text == "" {
		t.Error("locked card must explain why there is no picker")
	}
	// The aggregate section stays a value sink's alone, lock or not.
	p.SetDataset(ds)
	if section, _ := core.FindByID(p, "AggSection").(*inputs.Container); section != nil && section.IsVisible() {
		t.Error("aggregate section must stay hidden for a feed")
	}
	p.SetLockedTable("", "")
	if p.LockedTableVisible() {
		t.Error("clearing the lock must hide the card again")
	}
}

// ---- Board panels -------------------------------------------------------------

// boardEnv is panelEnv plus a typed tickets schema (text / enum) and the
// page's methods, the way the shell supplies them.
func boardEnv(ds **models.Dataset) BindEnv {
	env := panelEnv(ds)
	env.Schema = func(table string) []BindColumn {
		if table != "tickets" {
			return nil
		}
		return []BindColumn{
			{Name: "title", Base: "text", Chip: "text"},
			{Name: "priority", Base: "text", Chip: "text"},
			{Name: "state", Base: "enum", EnumValues: []string{"todo", "doing", "done"}, Chip: "enum"},
			{Name: "ownerId", Base: "uuid", IsFK: true, FKTable: "users", Chip: "rel"},
		}
	}
	env.Methods = func() []string { return []string{"OnCardMoved"} }
	return env
}

// boardPanel builds a seeded board panel over a tickets-bound dataset.
func boardPanel(t *testing.T) (*BoardBindPanel, **models.Dataset, *changes) {
	t.Helper()
	ds := panelDataset("tickets")
	dsp := &ds
	p := NewBoardBindPanel(boardEnv(dsp))
	var got changes
	p.SubscribeChanged(got.record)
	p.Snap(ds)
	p.Seed(ds)
	p.SetDataset(ds)
	return p, dsp, &got
}

// Seeding guesses a title-ish headline and an enum lane key, derives the enum
// lanes once, and never touches an authored spec.
func TestBoardBindPanel_Seed(t *testing.T) {
	p, dsp, got := boardPanel(t)
	ds := *dsp
	if ds.Board == nil || ds.Board.TitleField != "title" || ds.Board.ColumnField != "state" {
		t.Fatalf("seeded spec = %+v, want title/state", ds.Board)
	}
	if len(ds.BoardLanes) != 3 {
		t.Errorf("seeded lanes = %+v, want the 3 enum lanes", ds.BoardLanes)
	}
	if got.structural+got.dataOnly != 0 {
		t.Errorf("seeding published %+v — seeding is not an edit", *got)
	}
	ds.Board.TitleField = "priority"
	p.Seed(ds)
	if ds.Board.TitleField != "priority" {
		t.Error("Seed rewrote an authored spec")
	}

	// A host with typed discovery whose schema did not load makes no lane-key
	// guess; a host with no typed discovery falls back to the name match.
	unloaded := panelDataset("tickets")
	env := panelEnv(&unloaded)
	env.Schema = func(string) []BindColumn { return nil }
	NewBoardBindPanel(env).Seed(unloaded)
	if unloaded.Board == nil || unloaded.Board.ColumnField != "" {
		t.Errorf("unloaded-schema seed = %+v, want no lane key", unloaded.Board)
	}
	named := panelDataset("tickets")
	NewBoardBindPanel(panelEnv(&named)).Seed(named)
	if named.Board == nil || named.Board.ColumnField != "state" {
		t.Errorf("untyped seed = %+v, want the state name match", named.Board)
	}
}

// A slot pick writes the spec and publishes a structural change; the slot
// combos offer the source's fields, optional slots leading with "none".
func TestBoardBindPanel_SlotPick(t *testing.T) {
	p, dsp, got := boardPanel(t)
	badge, _ := p.badgeSlot.(*ComboSlot)
	if badge == nil {
		t.Fatalf("badge slot = %T, want the plain ComboSlot with no host factory", p.badgeSlot)
	}
	if opts := badge.Options(); len(opts) != 4 || opts[0] != "" {
		t.Errorf("badge options = %v, want none + the 3 source fields", opts)
	}
	p.applySlot("badge", "priority")
	if (*dsp).Board.BadgeField != "priority" {
		t.Errorf("BadgeField = %q, want priority", (*dsp).Board.BadgeField)
	}
	if got.structural != 1 {
		t.Errorf("structural changes = %d, want 1", got.structural)
	}
}

// The lane form appends a lane (an empty title defaults to the key), refuses
// blank and duplicate keys, and removes by index; a lane title edit is a
// data-only change.
func TestBoardBindPanel_LaneAddRemove(t *testing.T) {
	p, dsp, got := boardPanel(t)
	ds := *dsp
	ds.BoardLanes = nil
	p.SetDataset(ds)

	p.laneKey.SetText("review")
	p.laneTitle.SetText("")
	p.laneWip.SetText("2")
	p.addLane()
	if len(ds.BoardLanes) != 1 || ds.BoardLanes[0].Title != "review" || ds.BoardLanes[0].WipLimit != 2 {
		t.Fatalf("lanes = %+v, want [{review review 2}]", ds.BoardLanes)
	}
	p.laneKey.SetText("review")
	p.addLane()
	p.laneKey.SetText("")
	p.addLane()
	if len(ds.BoardLanes) != 1 {
		t.Fatalf("duplicate and blank keys must refuse, lanes = %+v", ds.BoardLanes)
	}
	p.SetDataset(ds)
	if len(p.lanes.Items) != 1 {
		t.Fatalf("lane rows = %d, want 1", len(p.lanes.Items))
	}
	before := got.dataOnly
	edited := p.lanes.Items[0]
	if err := models.BoardLaneSetField(&edited, "title", "In review"); err != nil {
		t.Fatal(err)
	}
	p.lanes.Update(inputs.RowKey(edited.Key), edited)
	if ds.BoardLanes[0].Title != "In review" || got.dataOnly == before {
		t.Errorf("title edit = %q (data-only %d→%d), want a data-only rename", ds.BoardLanes[0].Title, before, got.dataOnly)
	}
	p.removeLane(0)
	if len(ds.BoardLanes) != 0 {
		t.Fatalf("remove should drop the lane, lanes = %+v", ds.BoardLanes)
	}
}

// Deriving from an enum lane key appends the missing values and keeps the
// author's titles and WIP caps; a foreign-key lane key derives through the
// host's background fetch, landing on Poll.
func TestBoardBindPanel_DeriveLanes(t *testing.T) {
	p, dsp, _ := boardPanel(t)
	ds := *dsp
	ds.BoardLanes = []models.BoardLane{{Key: "todo", Title: "Backlog", WipLimit: 5}}
	p.deriveLanes()
	if len(ds.BoardLanes) != 3 || ds.BoardLanes[0].Title != "Backlog" || ds.BoardLanes[0].WipLimit != 5 {
		t.Fatalf("enum derive = %+v, want todo(kept) + doing + done", ds.BoardLanes)
	}

	var deliver func([]BindValue, bool)
	p.env.FetchRelated = func(col BindColumn, d func([]BindValue, bool)) bool {
		if col.Name != "ownerId" {
			t.Errorf("fetch for %q, want ownerId", col.Name)
		}
		deliver = d
		return true
	}
	ds.Board.ColumnField = "ownerId"
	ds.BoardLanes = nil
	p.deriveLanes()
	if deliver == nil {
		t.Fatal("a foreign-key lane key must ask the host for its related rows")
	}
	deliver([]BindValue{{Value: "u1", Label: "Ada"}, {Value: "u2"}}, true)
	p.Poll()
	if len(ds.BoardLanes) != 2 || ds.BoardLanes[0].Title != "Ada" || ds.BoardLanes[1].Title != "u2" {
		t.Errorf("relation derive = %+v, want Ada + u2 (label falls back to value)", ds.BoardLanes)
	}
	deliver(nil, false)
	p.Poll()
	if note, _ := core.FindByID(p, "LanesNote").(*inputs.Label); note == nil || note.Text == "" {
		t.Error("a failed derivation must say so on the lanes note")
	}
}

// The moves panel stores the move kind, clears a stale method when leaving
// the method kind, shows the method picker only for a method move, offers
// no moves (appended, after the existing options), and offers local and no
// moves over a function source.
func TestBoardMovesPanel(t *testing.T) {
	ds := panelDataset("tickets")
	p := NewBoardMovesPanel(boardEnv(&ds))
	var got changes
	p.SubscribeChanged(got.record)
	p.SetDataset(ds)
	method, _ := core.FindByID(p, "BoardMoveMethod").(*inputs.ComboBox)
	if method == nil || method.IsVisible() {
		t.Fatal("the method picker must hide for a local move")
	}

	p.ApplyMoves(2)
	p.ApplyMethod("OnCardMoved")
	p.SetDataset(ds)
	if ds.Board.Move != models.BoardMoveMethod || ds.Board.MoveMethod != "OnCardMoved" || !method.IsVisible() {
		t.Fatalf("method move = %+v (picker visible %v)", ds.Board, method.IsVisible())
	}
	p.ApplyMoves(0)
	if ds.Board.Move != models.BoardMoveLocal || ds.Board.MoveMethod != "" {
		t.Errorf("leaving the method kind = %+v, want local with no method", ds.Board)
	}
	p.ApplyMoves(3)
	if ds.Board.Move != models.BoardMoveNone || ds.Board.MoveMethod != "" {
		t.Errorf("no moves = %+v, want none with no method", ds.Board)
	}
	p.SetDataset(ds)
	if p.MovesCombo().Selected != 3 {
		t.Errorf("no moves selects %d, want 3", p.MovesCombo().Selected)
	}
	if got.structural != 4 {
		t.Errorf("structural changes = %d, want 4", got.structural)
	}

	ds.SourceFunc = &models.FuncSource{Name: "BoardRows"}
	p.SetDataset(ds)
	if opts := p.MovesCombo().Options(); len(opts) != 2 || opts[0] != "Local only" || opts[1] != "No moves" {
		t.Errorf("function source offers %q, want [Local only, No moves]", opts)
	}
	p.ApplyMoves(1)
	if ds.Board.Move != models.BoardMoveNone {
		t.Errorf("function source no moves = %+v, want none", ds.Board)
	}
}

// ---- Graph panel --------------------------------------------------------------

// graphPanel builds a seeded graph panel over a states-bound dataset.
func graphPanel(t *testing.T) (*GraphBindPanel, **models.Dataset, *changes) {
	t.Helper()
	ds := panelDataset("states")
	dsp := &ds
	env := panelEnv(dsp)
	env.Tables = func() []string { return []string{"states", "transitions"} }
	env.Columns = func(table string) []string {
		if table == "transitions" {
			return []string{"from", "to", "verb"}
		}
		return []string{"title", "id", "count"}
	}
	p := NewGraphBindPanel(env)
	var got changes
	p.SubscribeChanged(got.record)
	p.Snap(ds)
	p.Seed(ds)
	p.SetDataset(ds)
	return p, dsp, &got
}

// stubTemplate records the panel's template rebuilds.
type stubTemplate struct{ rebuilds int }

func (s *stubTemplate) Rebuild(*models.Dataset) { s.rebuilds++ }

// Seeding authors the edge struct the graph flow requires; the host's
// template picker rebuilds with the panel.
func TestGraphBindPanel_SeedAndTemplate(t *testing.T) {
	p, dsp, _ := graphPanel(t)
	if (*dsp).Edge == nil {
		t.Fatal("Seed must author the edge struct")
	}
	if p.WidgetCombo() == nil || p.WidgetHelp() == nil {
		t.Fatal("the node-widget picker's controls must resolve for the host")
	}
	tmpl := &stubTemplate{}
	p.AttachTemplate(tmpl)
	p.SetDataset(*dsp)
	if tmpl.rebuilds != 1 {
		t.Errorf("template rebuilds = %d, want 1 per SetDataset", tmpl.rebuilds)
	}
}

// Picking an edges table clears fields that named the old table; "Same
// table" reads self-edges off the node rows, whose fields the pickers offer.
func TestGraphBindPanel_EdgesTable(t *testing.T) {
	p, dsp, got := graphPanel(t)
	ds := *dsp
	ds.Edge.Table = "transitions"
	ds.Edge.FromField = "from"
	p.SetDataset(ds)
	if from, _ := p.edgeFrom.(*ComboSlot); from == nil || indexOf(from.Options(), "verb") < 0 {
		t.Errorf("edge pickers over an edges table must offer its columns, got %v", from.Options())
	}
	p.applyEdgeTable(0)
	if ds.Edge.Table != "" || ds.Edge.FromField != "" {
		t.Errorf("Same-table pick should clear table and fields, got %+v", ds.Edge)
	}
	p.applyEdgeField("from", "parent")
	p.applyEdgeField("to", "id")
	if ds.Edge.FromField != "parent" || ds.Edge.ToField != "id" {
		t.Errorf("edge fields = %+v, want parent/id", ds.Edge)
	}
	if got.structural != 3 {
		t.Errorf("structural changes = %d, want 3", got.structural)
	}
}

// Adding seeds a blank clause on the first edge field, typing fills it as a
// data-only change, moving re-keys it, and removing drops it.
func TestGraphBindPanel_EdgeClauses(t *testing.T) {
	p, dsp, got := graphPanel(t)
	ds := *dsp
	ds.Edge = &models.EdgeSource{Table: "transitions", FromField: "from", ToField: "to"}
	p.addEdgeClause()
	p.SetDataset(ds)
	ref, ok := ds.Edge.Filter["from"]
	if !ok || ref.Kind != models.RefKindConstant || ref.Source != "" {
		t.Fatalf("clause = %+v, want a blank constant on the first edge field", ds.Edge.Filter)
	}
	if n := len(p.EdgeClausesHost().Children()); n != 1 {
		t.Fatalf("clause rows = %d, want 1", n)
	}
	before := got.dataOnly
	p.setEdgeClauseValue("from", "s1")
	if ds.Edge.Filter["from"].Source != "s1" || got.dataOnly != before+1 {
		t.Errorf("clause value = %q, want a data-only write of s1", ds.Edge.Filter["from"].Source)
	}
	p.moveEdgeClause("from", "verb")
	if _, ok := ds.Edge.Filter["verb"]; !ok {
		t.Errorf("move should re-key the clause, got %+v", ds.Edge.Filter)
	}
	p.removeEdgeClause("verb")
	if len(ds.Edge.Filter) != 0 {
		t.Errorf("remove should drop the clause, got %+v", ds.Edge.Filter)
	}
}

// The Pins section maps omni columns on table origins — clearing both slots
// drops the spec — and is absent for function sources; Clear drops the
// designer-captured layout.
func TestGraphBindPanel_Pins(t *testing.T) {
	p, dsp, _ := graphPanel(t)
	ds := *dsp
	prompt, _ := core.FindByID(p, "PinsPrompt").(*inputs.Label)
	if prompt == nil || !prompt.IsVisible() {
		t.Fatal("the Pins section must show for a table origin")
	}
	p.applyPinField("x", "pin_x")
	p.applyPinField("y", "pin_y")
	if ds.GraphPins == nil || ds.GraphPins.XField != "pin_x" || ds.GraphPins.YField != "pin_y" {
		t.Fatalf("pin fields = %+v, want pin_x/pin_y", ds.GraphPins)
	}
	p.applyPinField("x", "")
	p.applyPinField("y", "")
	if ds.GraphPins != nil {
		t.Errorf("clearing both slots should drop the spec, got %+v", ds.GraphPins)
	}
	ds.GraphLayout = map[string]models.NodePosition{"s1": {X: 111, Y: 222}}
	p.clearLayout()
	if len(ds.GraphLayout) != 0 {
		t.Errorf("clear should drop the layout, got %+v", ds.GraphLayout)
	}
	ds.SourceFunc = &models.FuncSource{Name: "Nodes"}
	p.SetDataset(ds)
	if prompt.IsVisible() {
		t.Error("the Pins section must be absent for a function source")
	}
}

// ---- Diagram panel ------------------------------------------------------------

// diagramPanel builds a seeded diagram panel over a classes-bound dataset.
func diagramPanel(t *testing.T) (*DiagramBindPanel, **models.Dataset, *changes) {
	t.Helper()
	ds := panelDataset("classes")
	dsp := &ds
	env := panelEnv(dsp)
	env.Tables = func() []string { return []string{"classes", "associations"} }
	env.Columns = func(table string) []string {
		if table == "associations" {
			return []string{"from", "to", "kind"}
		}
		return []string{"name", "attrs"}
	}
	p := NewDiagramBindPanel(env)
	var got changes
	p.SubscribeChanged(got.record)
	p.Snap(ds)
	p.Seed(ds)
	p.SetDataset(ds)
	return p, dsp, &got
}

// Slot and association picks write the spec; switching associations tables
// clears every field that named the old table.
func TestDiagramBindPanel_SlotsAndAssocs(t *testing.T) {
	p, dsp, got := diagramPanel(t)
	ds := *dsp
	if ds.UML == nil || ds.UML.ClassField != "name" {
		t.Fatalf("seeded spec = %+v, want the name field", ds.UML)
	}
	p.applyClassSlot("attrs", "attrs")
	if ds.UML.AttrsField != "attrs" {
		t.Errorf("AttrsField = %q, want attrs", ds.UML.AttrsField)
	}
	ds.UMLEdges = &models.UMLEdge{Table: "associations"}
	p.SetDataset(ds)
	if from, _ := p.assocFrom.(*ComboSlot); from == nil || indexOf(from.Options(), "kind") < 0 {
		t.Errorf("association pickers over a table must offer its columns")
	}
	p.applyAssocField("from", "from")
	p.applyAssocField("to", "to")
	p.applyAssocField("kind", "kind")
	if e := ds.UMLEdges; e.FromField != "from" || e.ToField != "to" || e.KindField != "kind" {
		t.Errorf("associations = %+v, want from/to/kind", e)
	}
	p.applyAssocTable(0)
	if e := ds.UMLEdges; e.Table != "" || e.FromField != "" || e.KindField != "" {
		t.Errorf("Same-table pick should clear table and fields, got %+v", e)
	}
	if got.structural != 5 {
		t.Errorf("structural changes = %d, want 5", got.structural)
	}
}

// ---- Chart panel ------------------------------------------------------------

// chartEnv is panelEnv over a metrics table plus its typed schema (a
// timestamp, two measurements, a bounded category and an id), the way the
// shell supplies them.
func chartEnv(ds **models.Dataset) BindEnv {
	env := panelEnv(ds)
	env.Schema = func(table string) []BindColumn {
		if table != "pluginHealth" {
			return nil
		}
		return []BindColumn{
			{Name: "id", Base: "int", Chip: "int"},
			{Name: "recordedAt", Base: "timestamptz", Chip: "time"},
			{Name: "rssBytes", Base: "int", Chip: "int"},
			{Name: "latencyMs", Base: "decimal", Chip: "number"},
			{Name: "metric", Base: "enum", EnumValues: []string{"cpu", "rss"}, Chip: "enum"},
			{Name: "plugin", Base: "text", Chip: "text"},
		}
	}
	return env
}

// chartPanel builds a seeded chart panel over a pluginHealth-bound dataset.
func chartPanel(t *testing.T) (*ChartBindPanel, **models.Dataset, *changes) {
	t.Helper()
	ds := panelDataset("pluginHealth")
	dsp := &ds
	p := NewChartBindPanel(chartEnv(dsp))
	var got changes
	p.SubscribeChanged(got.record)
	p.Seed(ds)
	p.SetDataset(ds)
	return p, dsp, &got
}

// Seeding proposes the binding from the schema's own types — a relative
// window over the table's series field, split on the bounded category —
// and never touches an authored spec. A table with no time column seeds
// nothing.
func TestChartBindPanel_Seed(t *testing.T) {
	p, dsp, got := chartPanel(t)
	ds := *dsp
	spec := ds.Series
	if spec == nil {
		t.Fatal("picking a time-series table should seed a query")
	}
	if spec.QueryField != "pluginHealthSeries" {
		t.Errorf("query field = %q, want the table's series field", spec.QueryField)
	}
	if spec.Relative == "" {
		t.Error("seeded spec should use a relative window so a saved page stays current")
	}
	if len(spec.GroupBy) != 1 || spec.GroupBy[0].Column != "metric" {
		t.Errorf("groupBy = %v, want a split on the bounded category", spec.GroupBy)
	}
	if len(ds.ChartLayers) != 1 {
		t.Fatalf("seeded %d layers, want 1", len(ds.ChartLayers))
	}
	l := ds.ChartLayers[0]
	if l.X != models.SeriesTimeColumn {
		t.Errorf("layer x = %q, want the bucketed frame's time column", l.X)
	}
	if l.Uncertainty != "sd" || l.Spread == "" {
		t.Errorf("seeded layer should carry an error band, got uncertainty=%q spread=%q", l.Uncertainty, l.Spread)
	}
	if got.structural+got.dataOnly != 0 {
		t.Errorf("seeding published %+v — seeding is not an edit", *got)
	}

	spec.Relative = "7d"
	p.Seed(ds)
	if ds.Series.Relative != "7d" {
		t.Error("Seed rewrote an authored spec")
	}

	flat := panelDataset("persons")
	NewChartBindPanel(chartEnv(&flat)).Seed(flat)
	if flat.Series != nil {
		t.Errorf("a table with no time column seeded %+v, want nothing", flat.Series)
	}
}

// Window edits land on the spec and publish a structural change; dropping
// the last aggregate falls back to the average, and the layers follow the
// surviving columns (a band with nothing to compute it from goes too).
func TestChartBindPanel_WindowEdits(t *testing.T) {
	p, dsp, got := chartPanel(t)
	ds := *dsp

	p.applyGroupBy("")
	if len(ds.Series.GroupBy) != 0 {
		t.Errorf("cleared split = %+v, want none", ds.Series.GroupBy)
	}
	p.applyGroupBy("plugin")
	if len(ds.Series.GroupBy) != 1 || ds.Series.GroupBy[0].Column != "plugin" {
		t.Errorf("split = %+v, want plugin", ds.Series.GroupBy)
	}

	names := models.AggregateNames()
	sumIdx := indexOf(names, "sum")
	p.applyAggregates([]int{sumIdx})
	spec := ds.Series
	if len(spec.Aggregates) != 1 || spec.Aggregates[0] != "sum" {
		t.Fatalf("aggregates = %v, want just sum", spec.Aggregates)
	}
	l := ds.ChartLayers[0]
	if l.Y != "sum" {
		t.Errorf("layer y = %q, want the surviving aggregate column", l.Y)
	}
	if l.Spread != "" || l.Uncertainty != "" {
		t.Errorf("band survived losing its spread column: spread=%q uncertainty=%q", l.Spread, l.Uncertainty)
	}

	p.applyAggregates(nil)
	if agg := ds.Series.Aggregates; len(agg) != 1 || agg[0] != "avg" {
		t.Errorf("aggregates = %v, want the average fallback", agg)
	}
	if got.structural != 4 {
		t.Errorf("structural changes = %d, want 4 (group clear, group set, aggregates, fallback)", got.structural)
	}
}

// The channel table lists the columns the QUERY returns — time plus one
// per aggregate — and assigning a channel releases whatever column held it.
func TestChartBindPanel_ChannelsAreFrameColumns(t *testing.T) {
	p, dsp, _ := chartPanel(t)
	rows := p.channelsTree.VisibleNodes()
	got := make([]string, len(rows))
	for i, r := range rows {
		got[i] = r.Label
	}
	want := []string{models.SeriesTimeColumn, "avg", "stddev", "count"}
	if len(got) != len(want) {
		t.Fatalf("channel rows = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("channel rows = %v, want %v", got, want)
		}
	}
	for _, name := range got {
		if name == "rssBytes" || name == "recordedAt" {
			t.Errorf("channel table offers %q, which the bucketed frame does not contain", name)
		}
	}

	p.applyChannel("count", models.ChannelY)
	l := (*dsp).ChartLayers[0]
	if l.Y != "count" {
		t.Errorf("y = %q, want the newly assigned column", l.Y)
	}
	if l.Count == "count" {
		t.Error("the column kept its old role as well as the new one")
	}
}

// Mark, uncertainty and goal edits skip the goal rule; the level picker
// only shows for intervals, defaulting to 95%.
func TestChartBindPanel_PlotEdits(t *testing.T) {
	p, dsp, got := chartPanel(t)
	ds := *dsp

	if p.levelCombo.IsVisible() {
		t.Error("level should be hidden for a standard-deviation band")
	}
	p.applyUncertainty("ci")
	// Re-mirror to apply the visibility the edit published for.
	p.SetDataset(ds)
	if !p.levelCombo.IsVisible() {
		t.Error("level should appear for a confidence interval after rebuild")
	}
	if l := ds.ChartLayers[0]; l.Level != 0.95 {
		t.Errorf("level = %v, want a 95%% default rather than zero", l.Level)
	}

	p.applyGoal("80")
	i := chartGoalLayerIndex(ds.ChartLayers)
	if i < 0 || ds.ChartLayers[i].Value != 80 || ds.ChartLayers[i].Horizontal {
		t.Fatalf("goal layer = %+v, want a horizontal rule at 80", ds.ChartLayers)
	}
	if ds.ChartLayers[0].Mark == "rule" {
		t.Errorf("goal should sit beside the data layer, not replace it: %+v", ds.ChartLayers)
	}
	p.applyGoal("nonsense")
	if got := ds.ChartLayers[i].Value; got != 80 {
		t.Errorf("unparsable goal rewrote the rule to %v, want 80 kept", got)
	}
	p.applyGoal("0")
	if got := ds.ChartLayers[chartGoalLayerIndex(ds.ChartLayers)].Value; got != 0 {
		t.Errorf("zero goal = %v, want a rule at 0", got)
	}

	p.applyToLayers(func(l *models.ChartLayer) { l.Mark = "bar"; l.Uncertainty = "sd" })
	p.applyChannel("avg", models.ChannelY)
	j := chartGoalLayerIndex(ds.ChartLayers)
	if j < 0 {
		t.Fatal("layer edits dropped the goal rule")
	}
	if rule := ds.ChartLayers[j]; rule.Mark != "rule" || rule.Value != 0 || rule.Uncertainty != "" || rule.Y != "" {
		t.Errorf("goal rule corrupted by layer edits: %+v", rule)
	}
	p.applyGoal("")
	if j := chartGoalLayerIndex(ds.ChartLayers); j >= 0 {
		t.Errorf("empty goal should remove the rule, got %+v", ds.ChartLayers)
	}
	if got.structural == 0 {
		t.Error("plot edits published nothing")
	}
}

// Mirroring the dataset onto the controls publishes nothing, and an
// unbound chart hides the knobs behind the reason rather than offering
// controls whose writes would go nowhere.
func TestChartBindPanel_RebuildDoesNotPublish(t *testing.T) {
	p, dsp, got := chartPanel(t)
	before := *got
	p.SetDataset(*dsp)
	if *got != before {
		t.Errorf("SetDataset published %+v, want nothing", *got)
	}

	empty := panelDataset("persons")
	p.SetDataset(empty)
	if p.channelsTree.IsVisible() {
		t.Error("the channel table should be hidden when there is no query to bind")
	}
	if p.markCombo.IsVisible() {
		t.Error("the mark picker should be hidden when there is no layer to draw")
	}
	if p.plotHelp == nil || p.plotHelp.Text == "" {
		t.Error("the Plot step should say why it is empty")
	}
}

// Slice mode hides the clause affordances — a series slice is authored
// through the rule editor in sliceHost, so Add condition and the row
// count would be dead controls — and Rows mode restores them.
func TestBindFilterPanel_SliceMode(t *testing.T) {
	ds := panelDataset("tickets")
	p := NewBindFilterPanel(panelEnv(&ds))
	if p.Slicing() {
		t.Fatal("a fresh panel must show the clause section")
	}
	p.SetPrompt("Which slice of the series?")
	p.SetSlice(true)
	if !p.Slicing() {
		t.Fatal("SetSlice(true) must show the slice editor")
	}
	if p.AddButton().IsVisible() {
		t.Error("Add condition must hide in slice mode")
	}
	if p.ClausesHost().IsVisible() {
		t.Error("the clause host must hide in slice mode")
	}
	p.SetCount(7)
	if p.CountLabel().IsVisible() {
		t.Error("the match count must stay hidden in slice mode")
	}
	p.SetSlice(false)
	if p.Slicing() {
		t.Fatal("SetSlice(false) must restore the clause section")
	}
	if !p.AddButton().IsVisible() || !p.ClausesHost().IsVisible() {
		t.Error("the clause section must return in rows mode")
	}
	p.SetCount(7)
	if l := p.CountLabel(); !l.IsVisible() || l.Text != "7 rows match" {
		t.Error("the match count must return in rows mode")
	}
}

// slicePanel builds a slice-mode panel over a pluginHealth-bound dataset
// with a series-typed vocabulary: the enum to slice on and a driven text
// column.
func slicePanel(t *testing.T) (*BindFilterPanel, **models.Dataset, *changes) {
	t.Helper()
	ds := panelDataset("pluginHealth")
	dsp := &ds
	env := chartEnv(dsp)
	env.Slice = func() SliceVocabulary {
		return SliceVocabulary{
			Schema: predicate.SliceSchema([]predicate.Field{
				{Ref: "metric", Label: "Metric", Kind: predicate.KindChoice, Group: "Columns",
					Options: []predicate.Option{{Value: "cpu", Label: "cpu"}, {Value: "rss", Label: "rss"}}},
				{Ref: "plugin", Label: "Plugin", Kind: predicate.KindChoice, Group: "Columns"},
			}),
			Distinct: []string{"plugin"},
		}
	}
	p := NewBindFilterPanel(env)
	var got changes
	p.SubscribeChanged(got.record)
	p.SetSlice(true)
	return p, dsp, &got
}

// seedSliceSpec seeds ds with a bare series spec and mirrors it, so the
// slice editor exists.
func seedSliceSpec(p *BindFilterPanel, dsp **models.Dataset) *models.Dataset {
	ds := *dsp
	ds.Series = &models.SeriesSpec{Relative: "6h", Aggregates: []string{"avg"}}
	p.SetDataset(ds)
	return ds
}

// Without a series spec the slice section reports why rather than
// offering an editor whose writes would go nowhere.
func TestBindFilterPanel_SliceUnbound(t *testing.T) {
	p, dsp, got := slicePanel(t)
	p.SetDataset(*dsp)
	if p.SliceEditor() != nil {
		t.Error("no slice editor without a query to slice")
	}
	help, _ := core.FindByID(p, "SeriesFilterHelp").(*inputs.Label)
	if help == nil || !help.IsVisible() || help.Text == "" {
		t.Fatalf("slice help = %+v, want the visible unbound reason", help)
	}
	if got.structural+got.dataOnly != 0 {
		t.Errorf("mirroring published %+v, want nothing", *got)
	}
}

// Applying a slice stores the canonical predicate and publishes once; a
// tree naming no field clears it, so a half-written predicate can never
// draw an empty chart that reads as missing data.
func TestBindFilterPanel_SliceApplyAndClear(t *testing.T) {
	p, dsp, got := slicePanel(t)
	ds := seedSliceSpec(p, dsp)
	if p.SliceEditor() == nil {
		t.Fatal("a bound chart must build the slice editor")
	}
	before := *got

	p.ApplySlice(predicate.Node{Op: predicate.OpEq, Ref: "metric", Val: "cpu"})
	want := models.SeriesFilterCanonical("metric", "cpu")
	if ds.Series.Filter != want {
		t.Fatalf("filter = %q, want %q", ds.Series.Filter, want)
	}
	if got.structural != before.structural+1 {
		t.Errorf("applying a slice must publish one structural change, got %+v", *got)
	}

	p.ApplySlice(predicate.Node{Op: predicate.OpEq})
	if ds.Series.Filter != "" {
		t.Errorf("a blank tree should clear the slice, got %q", ds.Series.Filter)
	}
}

// The mirror is canonical-guarded: a rebuild preserves the editor and its
// draft leaves, and publishes nothing.
func TestBindFilterPanel_SliceMirrorKeepsDraft(t *testing.T) {
	p, dsp, got := slicePanel(t)
	ds := seedSliceSpec(p, dsp)

	draft := predicate.Node{Op: predicate.OpAnd, Args: []predicate.Node{
		{Op: predicate.OpEq, Ref: "plugin", Val: "git"},
		{Op: predicate.OpEq},
	}}
	p.ApplySlice(draft)
	want := predicate.Normalize(draft).Canonical()
	before := *got
	p.SetDataset(ds)
	if *got != before {
		t.Errorf("mirroring published %+v, want nothing", *got)
	}
	if ed := p.SliceEditor(); ed == nil || ed.Node().Canonical() != want {
		t.Errorf("editor after mirror = %v, want the draft tree kept", ed)
	}
}

// A newly driven leaf inherits the drop default, the policy picker
// rewrites every driven leaf at once, and the row hides while no driven
// leaf exists.
func TestBindFilterPanel_SliceEmptyPolicy(t *testing.T) {
	p, dsp, _ := slicePanel(t)
	ds := seedSliceSpec(p, dsp)
	emptyRow, _ := core.FindByID(p, "SeriesEmptyRow").(*inputs.Container)
	if emptyRow == nil {
		t.Fatal("SeriesEmptyRow missing")
	}
	if emptyRow.IsVisible() {
		t.Error("the policy row must hide while no driven leaf exists")
	}

	driven := predicate.Node{Op: predicate.OpEq, Ref: "plugin", Val: map[string]any{"widget": "pluginPicker", "field": "value"}}
	p.ApplySlice(driven)
	if got := models.SeriesEmptyPolicy(ds.Series.Filter); got != "drop" {
		t.Fatalf("authored policy = %q, want the drop default", got)
	}
	p.ApplyEmptyPolicy("skip")
	if got := models.SeriesEmptyPolicy(ds.Series.Filter); got != "skip" {
		t.Fatalf("flipped policy = %q, want skip", got)
	}
	p.SetDataset(ds)
	if !emptyRow.IsVisible() {
		t.Error("the policy row must show while a driven leaf exists")
	}
	empty, _ := core.FindByID(p, "SeriesEmpty").(*inputs.ComboBox)
	if empty == nil || empty.Selected != 1 {
		t.Errorf("policy picker = %+v, want the skip row selected", empty)
	}

	p.ApplySlice(predicate.Node{Op: predicate.OpEq, Ref: "metric", Val: "cpu"})
	p.SetDataset(ds)
	if emptyRow.IsVisible() {
		t.Error("the policy row must hide when no driven leaf exists")
	}
}

// Poll drains arrived option lists into the editor without disturbing the
// stored filter: arrival upgrades the picker, never the predicate.
func TestBindFilterPanel_SlicePoll(t *testing.T) {
	p, dsp, got := slicePanel(t)
	ds := seedSliceSpec(p, dsp)

	src := newSliceStubSource()
	p.SetSliceOptionSource(src)
	p.ApplySlice(predicate.Node{Op: predicate.OpEq, Ref: "plugin", Val: "git"})
	want := models.SeriesFilterCanonical("plugin", "git")
	p.SetDataset(ds) // mirror the stored predicate onto the editor
	before := *got

	src.setReady("plugin", "git", "wiki")
	p.Poll()
	if *got != before {
		t.Errorf("Poll published %+v; arrival must not commit", *got)
	}
	if ds.Series.Filter != want {
		t.Errorf("filter after Poll = %q, want it preserved", ds.Series.Filter)
	}
	if ed := p.SliceEditor(); ed == nil || ed.Node().Canonical() != want {
		t.Error("editor after Poll must preserve the predicate")
	}
	p.Poll() // drained: second pump is a no-op
}

// The value-source key names the offered set, so the editor only relearns
// its sources when the canvas actually changed around it.
func TestSliceValueRefsKey(t *testing.T) {
	refs := []inputs.ValueSource{
		{Widget: "b", Field: "f"},
		{Widget: "a", Field: "f", Column: "c"},
		{Widget: "a", Field: "f"},
	}
	if got := sliceValueRefsKey(refs); got != "a.f\x00a.f.c\x00b.f" {
		t.Fatalf("value refs key = %q", got)
	}
	if got := sliceValueRefsKey(nil); got != "" {
		t.Fatalf("empty refs key = %q, want empty", got)
	}
}

// sliceStubSource is a scriptable predicate.OptionSource for the panel's
// Poll path: no network, just Warming-to-Ready flips.
type sliceStubSource struct {
	lists   map[string][]predicate.Option
	ready   map[string]bool
	pending []string
}

func newSliceStubSource() *sliceStubSource {
	return &sliceStubSource{lists: map[string][]predicate.Option{}, ready: map[string]bool{}}
}

func (s *sliceStubSource) Options(ref string) ([]predicate.Option, predicate.OptionStatus) {
	if !s.ready[ref] {
		return nil, predicate.OptionWarming
	}
	return s.lists[ref], predicate.OptionReady
}

func (s *sliceStubSource) Poll() []string {
	out := s.pending
	s.pending = nil
	return out
}

func (s *sliceStubSource) setReady(ref string, vals ...string) {
	opts := make([]predicate.Option, len(vals))
	for i, v := range vals {
		opts[i] = predicate.Option{Value: v, Label: v}
	}
	s.lists[ref] = opts
	s.ready[ref] = true
	s.pending = append(s.pending, ref)
}

// The panel no longer offers a Methods slot, but a stored spec keeps reading
// — deprecate and ignore, never strand an old page.
func TestDiagramBindPanel_MethodsDeprecated(t *testing.T) {
	p, _, _ := diagramPanel(t)
	if core.FindByID(p, "UmlMethods") != nil {
		t.Fatal("UmlMethods control must not exist in the designed panel")
	}
	spec := &models.UMLSpec{}
	if got := umlSlotValue(spec, "methods"); got != "" {
		t.Fatalf("empty methods slot reads %q", got)
	}
	spec.MethodsField = "ops"
	if got := umlSlotValue(spec, "methods"); got != "ops" {
		t.Fatalf("stored methods slot reads %q, want ops", got)
	}
}

// ---- Container panel (Plan 9 step 1) --------------------------------------

// containerPanelEnv is panelEnv plus the target node (so the template id
// resolves) and the source fields the seed proposes from.
func containerPanelEnv(ds **models.Dataset, node *models.NodeJSON) BindEnv {
	env := panelEnv(ds)
	env.Node = func() *models.NodeJSON { return node }
	env.SourceFields = func() []string { return []string{"title", "state"} }
	return env
}

// TestContainerBindPanel_SeedAndField: seeding proposes the first source
// field for the template and never touches an authored mapping; a field pick
// rewrites the template's column as a structural change.
func TestContainerBindPanel_SeedAndField(t *testing.T) {
	node := &models.NodeJSON{Type: "Container", ID: "cards", Children: []models.NodeJSON{
		{Type: "Label", ID: "card-title"},
	}}
	ds := panelDataset("tickets")
	dsp := &ds
	p := NewContainerBindPanel(containerPanelEnv(dsp, node))
	var got changes
	p.SubscribeChanged(got.record)
	p.Snap(ds)
	p.Seed(ds)
	p.SetDataset(ds)
	if len(ds.ItemBindings) != 1 || ds.ItemBindings[0].Target != "card-title" || ds.ItemBindings[0].Column != "title" {
		t.Fatalf("seeded bindings = %+v, want [{card-title title}]", ds.ItemBindings)
	}
	if got.structural+got.dataOnly != 0 {
		t.Errorf("seeding published %+v — seeding is not an edit", got)
	}
	ds.ItemBindings[0].Column = "state"
	p.Seed(ds)
	if ds.ItemBindings[0].Column != "state" {
		t.Error("Seed rewrote an authored mapping")
	}
	p.applyField("title")
	if ds.ItemBindings[0].Column != "title" {
		t.Errorf("field pick = %q, want title", ds.ItemBindings[0].Column)
	}
	if got.structural != 1 {
		t.Errorf("structural changes = %d, want 1", got.structural)
	}
	if p.WidgetCombo() == nil || p.WidgetHelp() == nil {
		t.Error("the row-widget picker's controls must resolve for the host")
	}
}

// ---- ButtonGroup panel (Plan 9 step 1) -------------------------------------

// buttonGroupPanelEnv is panelEnv plus the rail node and its source fields.
func buttonGroupPanelEnv(ds **models.Dataset, node *models.NodeJSON) BindEnv {
	env := panelEnv(ds)
	env.Node = func() *models.NodeJSON { return node }
	env.SourceFields = func() []string { return []string{"title", "severity"} }
	return env
}

// TestButtonGroupBindPanel_LabelSingleColumn: the label records exactly one
// column — picking another replaces it — and seeding never touches an
// authored label.
func TestButtonGroupBindPanel_LabelSingleColumn(t *testing.T) {
	node := &models.NodeJSON{Type: "ButtonGroup", ID: "rail"}
	ds := panelDataset("tickets")
	dsp := &ds
	p := NewButtonGroupBindPanel(buttonGroupPanelEnv(dsp, node))
	var got changes
	p.SubscribeChanged(got.record)
	p.Seed(ds)
	p.SetDataset(ds)
	if len(ds.Columns) != 1 || ds.Columns[0].Field != "title" {
		t.Fatalf("seeded columns = %+v, want [{title}]", ds.Columns)
	}
	if got.structural+got.dataOnly != 0 {
		t.Errorf("seeding published %+v — seeding is not an edit", got)
	}
	p.applyLabel("severity")
	if len(ds.Columns) != 1 || ds.Columns[0].Field != "severity" {
		t.Fatalf("label pick = %+v, want [{severity}]", ds.Columns)
	}
	if got.structural != 1 {
		t.Errorf("structural changes = %d, want 1", got.structural)
	}
	p.applyLabel("")
	if ds.Columns[0].Field != "severity" {
		t.Errorf("blank pick should be a no-op, columns = %+v", ds.Columns)
	}
}

// TestButtonGroupBindPanel_ManualMembers: with no dataset the panel shows
// the manual member list — Add appends, remove drops — and hides it while a
// query binds.
func TestButtonGroupBindPanel_ManualMembers(t *testing.T) {
	node := &models.NodeJSON{Type: "ButtonGroup", ID: "rail", Props: map[string]interface{}{
		"members": []interface{}{map[string]interface{}{"Label": "Save"}},
	}}
	var nilDS *models.Dataset
	p := NewButtonGroupBindPanel(buttonGroupPanelEnv(&nilDS, node))
	p.SetDataset(nil)
	if p.membersHost == nil || !p.membersHost.IsVisible() {
		t.Fatal("manual rail must show the member list")
	}
	p.addMember()
	if ms := p.members(); len(ms) != 2 {
		t.Fatalf("members = %d, want 2 after add", len(ms))
	}
	p.removeMember(0)
	if ms := p.members(); len(ms) != 1 {
		t.Fatalf("members = %d, want 1 after remove", len(ms))
	}
	ds := panelDataset("tickets")
	dsp := &ds
	q := NewButtonGroupBindPanel(buttonGroupPanelEnv(dsp, node))
	q.SetDataset(ds)
	if q.membersHost.IsVisible() {
		t.Error("query rail must hide the member list")
	}
}

// ---- Toolbar panels (Plan 9 step 2) ---------------------------------------

// toolbarBar builds a bar node with a group and a divider.
func toolbarBar() *models.NodeJSON {
	return &models.NodeJSON{Type: "Toolbar", ID: "bar", Children: []models.NodeJSON{
		{Type: "ButtonGroup", ID: "bar-rail-1", Props: map[string]interface{}{
			"members": []interface{}{map[string]interface{}{"Label": "Save"}},
		}},
		{Type: "Separator", ID: "bar-sep-1"},
	}}
}

// toolbarPanelEnv resolves the live bar node for the toolbar panels.
func toolbarPanelEnv(ds **models.Dataset, bar *models.NodeJSON) BindEnv {
	env := panelEnv(ds)
	env.Node = func() *models.NodeJSON { return bar }
	return env
}

// TestToolbarSectionsPanel_AddRemoveMove: sections add (group + divider),
// reorder by delta, pin and fold policy persist on the section, and remove
// drops the node.
func TestToolbarSectionsPanel_AddRemoveMove(t *testing.T) {
	bar := toolbarBar()
	var nilDS *models.Dataset
	p := NewToolbarSectionsPanel(toolbarPanelEnv(&nilDS, bar))
	var got changes
	p.SubscribeChanged(got.record)
	p.SetDataset(nil)
	if n := len(p.host.Children()); n != 2 {
		t.Fatalf("section rows = %d, want 2", n)
	}
	p.addGroupSection()
	p.addDividerSection()
	if len(bar.Children) != 4 {
		t.Fatalf("sections = %d, want 4 after two adds", len(bar.Children))
	}
	last := bar.Children[3].ID
	p.moveSection(last, -1)
	if bar.Children[2].ID != last {
		t.Error("move should reorder the section within the bar")
	}
	p.togglePin("bar-rail-1")
	if !toolbarPinned(&bar.Children[0]) {
		t.Error("toggle should pin the section")
	}
	p.setCollapse("bar-rail-1", "Compact")
	if toolbarCollapseWord(&bar.Children[0]) != "Compact" {
		t.Error("fold policy should persist on the section")
	}
	p.removeSection("bar-sep-1")
	for _, c := range bar.Children {
		if c.ID == "bar-sep-1" {
			t.Fatal("remove should drop the section")
		}
	}
	if got.structural == 0 {
		t.Error("section edits must publish structural changes")
	}
}

// TestToolbarContentPanel_Members: the content panel edits the selected
// group section's members inline — Add appends, remove drops — and prompts
// with no selection.
func TestToolbarContentPanel_Members(t *testing.T) {
	bar := toolbarBar()
	var nilDS *models.Dataset
	p := NewToolbarContentPanel(toolbarPanelEnv(&nilDS, bar))
	var got changes
	p.SubscribeChanged(got.record)
	p.SetDataset(nil)
	if !p.noteEmpty.IsVisible() || len(p.membersHost.Children()) != 0 {
		t.Fatalf("unselected content: prompt visible %v, %d member rows; want the prompt and no rows",
			p.noteEmpty.IsVisible(), len(p.membersHost.Children()))
	}
	p.SetSection("bar-rail-1")
	if !p.membersSection.IsVisible() || len(p.membersHost.Children()) != 1 {
		t.Fatalf("group content: members section visible %v, %d member rows; want visible with 1 row",
			p.membersSection.IsVisible(), len(p.membersHost.Children()))
	}
	p.addMember("bar-rail-1")
	if ms := contentMembers(&bar.Children[0]); len(ms) != 2 {
		t.Fatalf("members = %d, want 2 after add", len(ms))
	}
	p.removeMember("bar-rail-1", 0)
	if ms := contentMembers(&bar.Children[0]); len(ms) != 1 {
		t.Fatalf("members = %d, want 1 after remove", len(ms))
	}
	if got.structural == 0 {
		t.Error("member edits must publish")
	}
	p.SetSection("bar-sep-1")
	if !p.noteDivider.IsVisible() || p.membersSection.IsVisible() {
		t.Error("dividers carry no content — the divider note, no members section")
	}
}

// ---- Condition panel (Plan 9 step 3) ---------------------------------------

// conditionPanelEnv resolves a bugs table with one column per kind, plus the
// row id and a foreign key, which the field list must leave out.
func conditionPanelEnv(ds **models.Dataset) BindEnv {
	cols := []BindColumn{
		{Name: "id", Base: "uuid", Chip: "id"},
		{Name: "title", Base: "text", Chip: "text"},
		{Name: "status", Base: "enum", EnumValues: []string{"open", "closed"}, Chip: "enum"},
		{Name: "points", Base: "int", Chip: "int"},
		{Name: "dueAt", Base: "timestamptz", Chip: "time"},
		{Name: "urgent", Base: "bool", Chip: "bool"},
		{Name: "ownerId", Base: "uuid", IsFK: true, FKTable: "users", Chip: "rel"},
	}
	env := panelEnv(ds)
	env.Schema = func(table string) []BindColumn {
		if table != "bugs" {
			return nil
		}
		return cols
	}
	return env
}

// TestConditionFieldsPanel_SeedAndNarrow: seeding proposes every offered
// column with its kind (no row id, no foreign keys); narrowing keeps table
// order; mirroring publishes nothing.
func TestConditionFieldsPanel_SeedAndNarrow(t *testing.T) {
	ds := panelDataset("bugs")
	dsp := &ds
	p := NewConditionFieldsPanel(conditionPanelEnv(dsp))
	var got changes
	p.SubscribeChanged(got.record)
	p.Seed(ds)
	p.SetDataset(ds)
	if ds.Schema == nil || len(ds.Schema.Fields) != 5 {
		t.Fatalf("seeded fields = %+v, want 5", ds.Schema)
	}
	if ds.Schema.Fields[1].Kind != models.SchemaKindChoice || len(ds.Schema.Fields[1].Options) != 2 {
		t.Errorf("status field = %+v, want a choice of 2", ds.Schema.Fields[1])
	}
	if got.structural+got.dataOnly != 0 {
		t.Errorf("seeding published %+v — seeding is not an edit", got)
	}
	p.applyFields([]int{2, 1})
	if got := ds.Schema.Fields; len(got) != 2 || got[0].Field != "status" || got[1].Field != "points" {
		t.Fatalf("narrowed fields = %+v, want status then points", got)
	}
	if got.structural != 1 {
		t.Errorf("structural changes = %d, want 1", got.structural)
	}
	before := got
	p.SetDataset(ds)
	if got.structural+got.dataOnly != before.structural+before.dataOnly {
		t.Error("mirroring published — a rebuild must not read as an edit")
	}
	if s := p.preview.Schema(); s == nil || len(s.Fields()) != 2 {
		t.Error("the preview must carry the narrowed schema")
	}
	ds.Schema = nil
	p.Seed(ds)
	if ds.Schema == nil {
		t.Error("Seed must propose the list again once cleared")
	}
}

// ---- Stepper panel (Plan 9 step 3) -----------------------------------------

// TestStepperStepsPanel_ViewAndOverride: the view mirrors onto the controls
// (override hidden unless offered) and the override pick publishes once.
func TestStepperStepsPanel_ViewAndOverride(t *testing.T) {
	var nilDS *models.Dataset
	p := NewStepperStepsPanel(panelEnv(&nilDS))
	var got changes
	p.SubscribeChanged(got.record)
	picked := ""
	p.OnOverride(func(display string) { picked = display })

	p.SetView(StepperStepsView{Preview: "No ticket table bound.", Note: "Pick a table."})
	if p.override.IsVisible() {
		t.Error("the override must hide while nothing offers it")
	}
	if got.structural+got.dataOnly != 0 {
		t.Errorf("mirroring published %+v, want nothing", got)
	}

	p.SetView(StepperStepsView{
		Preview:         "2 states.",
		Note:            "Pick one.",
		OverrideOptions: []string{"Ticket", "Bug"},
		OverrideVisible: true,
	})
	if !p.override.IsVisible() {
		t.Fatal("the override must show while offered")
	}
	p.override.SetValue("Ticket")
	p.ApplyOverride("Ticket")
	if picked != "Ticket" {
		t.Errorf("override pick = %q, want Ticket", picked)
	}
	if got.structural != 1 {
		t.Errorf("structural changes = %d, want 1", got.structural)
	}
}
