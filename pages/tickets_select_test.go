package pages

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"example.com/garnish/app/databinding"
	"example.com/garnish/app/models"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/app/tickets"
	"example.com/garnish/app/views"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// The queue spans kinds and the detail routes by registry: every kind
// without a compiled or descriptor view shows the queue's own anchor row
// on the default TicketDetails panel (registered as the "*" spec), which
// then fetches the kind's full row in the background. Template tickets use
// that same default now. An id with no queue row points the current panel
// at the id and lets it fetch, preserving the old behavior before the
// list loads.
func TestSelectTicket_RoutesByKind(t *testing.T) {
	page := newTicketsForLayout(t)
	tree, _ := core.FindByID(page, "Tree1").(*inputs.Tree)
	if tree == nil {
		t.Fatal("no Tree1 on the page")
	}
	tree.SetSource(nil)
	tree.SetRoot(&inputs.TreeNode{Expanded: true, Children: []*inputs.TreeNode{
		{Label: "b", Record: map[string]any{"id": "b-1", "kind": "bugs", "title": "B1"}},
		{Label: "t", Record: map[string]any{"id": "t-1", "kind": "templatetickets", "title": "T1"}},
		{Label: "r", Record: map[string]any{"id": "r-1", "kind": "requirements", "title": "R1"}},
		{Label: "f", Record: map[string]any{"id": "f-1", "kind": "frobnix", "title": "F1"}},
	}})
	// The default panel fetches its kind's row in the background; point it
	// at a dead endpoint so routing stays offline and deterministic.
	details, _ := page.showViewFor("*").(*cards.TicketDetails)
	if details == nil {
		t.Fatal("the \"*\" spec builds no TicketDetails")
	}
	details.Client = func() *gql.Client { return gql.New("http://127.0.0.1:1/graphql", "") }

	// A bugs selection with no panel file falls back to the default
	// TicketDetails panel — kind views come from files or compiled cards,
	// never by name.
	page.selectTicket("b-1")
	if cur := page.currentView(); cur != tickets.View(details) {
		t.Errorf("bug selection shows %T, want the TicketDetails panel", cur)
	}
	if row := databinding.RecordRow(details); row == nil {
		t.Fatal("bug selection holds no row — the anchor row should be pushed with no query")
	}

	// Template tickets use the same default view now: the anchor row is
	// pushed (the view fetches its full row itself).
	page.selectTicket("t-1")
	if cur := page.currentView(); cur != tickets.View(details) {
		t.Errorf("template selection shows %T, want the TicketDetails panel", cur)
	}
	if row := databinding.RecordRow(details); row == nil {
		t.Fatal("template selection holds no row")
	} else if got, _ := row["id"].(string); got != "t-1" {
		t.Errorf("pushed row id = %q, want t-1", got)
	}

	// A requirements selection without a registered panel falls back to
	// the default panel too — the page never names the kinds it can show.
	// (A folder-served panel would mount a GlimmerView instead; the
	// source is nil in tests, so the fallback is what routes here.)
	page.selectTicket("r-1")
	row := databinding.RecordRow(details)
	if row == nil {
		t.Fatal("unregistered-kind selection holds no row — it should fall back to the default panel")
	}
	if got, _ := row["id"].(string); got != "r-1" {
		t.Errorf("pushed row id = %q, want r-1", got)
	}

	// A kind with no registered panel at all falls back the same way.
	page.selectTicket("f-1")
	row = databinding.RecordRow(details)
	if row == nil {
		t.Fatal("unknown-kind selection holds no row — it should fall back to the default panel")
	}
	if got, _ := row["id"].(string); got != "f-1" {
		t.Errorf("pushed row id = %q, want f-1", got)
	}

	page.selectTicket("not-loaded")
	// The unknown id points the current panel at the id; the panel clears
	// what it showed and fetches (which goes nowhere offline).
	if row := databinding.RecordRow(details); row != nil {
		t.Fatalf("unknown id kept row %v, want the panel cleared while it fetches", row)
	}
}

// In source mode the tree clears its static root (Root() is nil) and pages
// rows through its visible list, so an id re-lookup can miss rows that are
// on screen. The click event carries the node itself — routing reads the
// row off the event instead of the tree.
func TestSelectTicketRow_RoutesFromEventNode(t *testing.T) {
	page := newTicketsForLayout(t)
	details, _ := page.showViewFor("*").(*cards.TicketDetails)
	if details == nil {
		t.Fatal("the \"*\" spec builds no TicketDetails")
	}
	details.Client = func() *gql.Client { return gql.New("http://127.0.0.1:1/graphql", "") }

	page.selectTicketRow(inputs.RowActivated{
		Key:  "t-2",
		Node: &inputs.TreeNode{Label: "t", Record: map[string]any{"id": "t-2", "kind": "templatetickets", "title": "T2"}},
	})
	if cur := page.currentView(); cur != tickets.View(details) {
		t.Fatalf("event-node selection shows %T, want the TicketDetails panel", cur)
	}
	if row := databinding.RecordRow(details); row == nil {
		t.Fatal("event-node selection holds no row")
	} else if got, _ := row["id"].(string); got != "t-2" {
		t.Errorf("pushed row id = %q, want t-2", got)
	}
}

// The chat lives in the thread pane, apart from the kind views: selecting
// kinds mounts views in the body pane and never in the thread.
func TestTicketChat_LivesInItsOwnPane(t *testing.T) {
	page := newTicketsForLayout(t)
	thread := page.threadHost()
	if thread == nil {
		t.Fatal("no ticket-thread pane on the page")
	}
	chat := core.FindByID(page, "ticket-discussion")
	if chat == nil {
		t.Fatal("no ticket-discussion on the page")
	}
	if got := parentID(chat); got != "ticket-thread" {
		t.Fatalf("ticket-discussion's parent is %q, want ticket-thread", got)
	}

	tree, _ := core.FindByID(page, "Tree1").(*inputs.Tree)
	if tree == nil {
		t.Fatal("no Tree1 on the page")
	}
	tree.SetSource(nil)
	tree.SetRoot(&inputs.TreeNode{Expanded: true, Children: []*inputs.TreeNode{
		{Label: "r", Record: map[string]any{"id": "r-1", "kind": "requirements", "title": "R1"}},
		{Label: "t", Record: map[string]any{"id": "t-1", "kind": "templatetickets", "title": "T1"}},
	}})
	page.selectTicket("r-1")
	page.selectTicket("t-1")

	if got := parentID(chat); got != "ticket-thread" {
		t.Errorf("after selecting two kinds ticket-discussion's parent is %q, want ticket-thread", got)
	}
	for _, k := range thread.Children() {
		if k.ID() == "ticket-discussion" || k.ID() == "ticket-thread-title" {
			continue
		}
		t.Errorf("ticket-thread holds %q besides the title and the chat", k.ID())
	}
	// Both kinds route to the one default view (the "*" spec), so the
	// detail body holds a single mounted view shared across kinds.
	if len(page.views) < 1 {
		t.Fatalf("selecting two kinds mounted %d views, want the default view", len(page.views))
	}
	body := page.detailHost()
	for kind, v := range page.views {
		w, _ := v.(core.Widget)
		if w == nil || parentID(w) != "ticket-detail-body" {
			t.Errorf("view %q is not a child of ticket-detail-body (body children: %v)", kind, childIDs(body))
		}
	}
}

func parentID(w core.Widget) string {
	if p := w.Base().Parent(); p != nil {
		return p.ID()
	}
	return ""
}

func childIDs(w core.Widget) []string {
	var ids []string
	for _, k := range w.Children() {
		ids = append(ids, k.ID())
	}
	return ids
}

// A descriptor button wired to a plugin-prefixed command proxies through
// the reverse-RPC transport and reports the reply on the panel notice.
func TestSelectTicket_DescriptorProxyReports(t *testing.T) {
	prevCall := TicketPluginCall
	TicketPluginCall = func(_ context.Context, handler string, args []any, ticketID string) (string, error) {
		if handler != "mci.decide" || ticketID != "p-1" {
			t.Errorf("proxy called (%q, %v, ticket %q)", handler, args, ticketID)
		}
		return "recorded", nil
	}
	t.Cleanup(func() { TicketPluginCall = prevCall })

	tickets.Register(tickets.Spec{
		Kind: "proxykind",
		View: "",
		Doc: &views.Doc{
			Root: models.NodeJSON{Type: "Container", ID: "root", Children: []models.NodeJSON{
				{Type: "Button", ID: "act"},
			}},
			Wires: []views.DocWire{
				{SenderID: "act", Signal: "Clicked", Command: "mci.decide", Args: []views.DocArg{{Value: "yes"}}},
			},
		},
	})

	page := newTicketsForLayout(t)
	tree, _ := core.FindByID(page, "Tree1").(*inputs.Tree)
	if tree == nil {
		t.Fatal("no Tree1 on the page")
	}
	tree.SetSource(nil)
	tree.SetRoot(&inputs.TreeNode{Expanded: true, Children: []*inputs.TreeNode{
		{Label: "p", Record: map[string]any{"id": "p-1", "kind": "proxykind", "title": "P1"}},
	}})
	page.selectTicket("p-1")

	btn, _ := core.FindByID(page, "desc-proxykind/act").(*inputs.Button)
	if btn == nil {
		t.Fatal("descriptor doc lost its action button")
	}
	btn.TriggerClick()

	deadline := time.Now().Add(3 * time.Second)
	for {
		page.drain()
		notice, _ := core.FindByID(page, "desc-proxykind-notice").(*inputs.Label)
		if notice != nil && notice.Text == "recorded" {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("proxied command never reported on the notice line")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// A kind whose plugin serves a panel doc renders through a descriptor
// GlimmerView — the same renderer the plugins page uses — with the queue's
// anchor row pushed into its push-only scope.
func TestSelectTicket_DescriptorKindRendersDoc(t *testing.T) {
	tickets.Register(tickets.Spec{
		Kind: "descriptorkind",
		View: "",
		Doc: &views.Doc{
			Root: models.NodeJSON{Type: "Container", ID: "root", Children: []models.NodeJSON{
				{Type: "Label", ID: "dtitle"},
			}},
			Records: []views.DocRecord{{
				Target: "root",
				Fields: []views.DocField{{Target: "dtitle", Column: "title"}},
			}},
		},
	})

	page := newTicketsForLayout(t)
	tree, _ := core.FindByID(page, "Tree1").(*inputs.Tree)
	if tree == nil {
		t.Fatal("no Tree1 on the page")
	}
	tree.SetSource(nil)
	tree.SetRoot(&inputs.TreeNode{Expanded: true, Children: []*inputs.TreeNode{
		{Label: "d", Record: map[string]any{"id": "d-1", "kind": "descriptorkind", "title": "D1"}},
	}})

	page.selectTicket("d-1")
	gv, _ := core.FindByID(page, "desc-descriptorkind").(*cards.GlimmerView)
	if gv == nil {
		t.Fatal("descriptor selection shows no GlimmerView panel")
	}
	if cur := page.currentView(); cur != tickets.View(gv) {
		t.Errorf("descriptor selection shows %T, want the descriptor panel", cur)
	}
	lbl, _ := core.FindByID(gv, "desc-descriptorkind/dtitle").(*inputs.Label)
	if lbl == nil {
		t.Fatal("descriptor doc lost its title label (ids mount prefixed per kind)")
	}
}

// A descriptor kind with per-state variant docs remounts as the selection
// moves across states: the same cached GlimmerView swaps faces without
// host involvement, falling back to the default doc for unmapped states.
func TestSelectTicket_DescriptorVariantsFollowRowState(t *testing.T) {
	variantDoc := func(face string) *views.Doc {
		return &views.Doc{
			Root: models.NodeJSON{Type: "Container", ID: "root", Children: []models.NodeJSON{
				{Type: "Label", ID: face},
				{Type: "Container", ID: "scope", Children: []models.NodeJSON{
					{Type: "Label", ID: "t"},
				}},
			}},
			Records: []views.DocRecord{{
				Target: "scope",
				Fields: []views.DocField{{Target: "t", Column: "title"}},
			}},
		}
	}
	tickets.Register(tickets.Spec{
		Kind: "variantkind",
		View: "",
		Doc:  variantDoc("default-face"),
		StateDocs: map[string]*views.Doc{
			"proposed": variantDoc("prop-face"),
			"accepted": variantDoc("acc-face"),
		},
	})

	page := newTicketsForLayout(t)
	tree, _ := core.FindByID(page, "Tree1").(*inputs.Tree)
	if tree == nil {
		t.Fatal("no Tree1 on the page")
	}
	tree.SetSource(nil)
	tree.SetRoot(&inputs.TreeNode{Expanded: true, Children: []*inputs.TreeNode{
		{Label: "p", Record: map[string]any{"id": "v-1", "kind": "variantkind", "title": "V1", "state": map[string]any{"name": "proposed"}}},
		{Label: "a", Record: map[string]any{"id": "v-2", "kind": "variantkind", "title": "V2", "state": map[string]any{"name": "accepted"}}},
		{Label: "r", Record: map[string]any{"id": "v-3", "kind": "variantkind", "title": "V3", "state": map[string]any{"name": "rejected"}}},
	}})

	page.selectTicket("v-1")
	gv, _ := core.FindByID(page, "desc-variantkind").(*cards.GlimmerView)
	if gv == nil {
		t.Fatal("descriptor selection shows no GlimmerView panel")
	}
	if core.FindByID(gv, "desc-variantkind/prop-face") == nil {
		t.Fatal("proposed row shows no proposed face")
	}

	// Same cached view, new face: kind reuse must not pin the old variant.
	page.selectTicket("v-2")
	if cur := page.currentView(); cur != tickets.View(gv) {
		t.Fatal("accepted row replaced the cached descriptor view instead of remounting inside it")
	}
	if core.FindByID(gv, "desc-variantkind/acc-face") == nil {
		t.Error("accepted row shows no accepted face")
	}
	if core.FindByID(gv, "desc-variantkind/prop-face") != nil {
		t.Error("proposed face survives the switch to accepted")
	}

	page.selectTicket("v-3")
	if core.FindByID(gv, "desc-variantkind/default-face") == nil {
		t.Error("rejected row (no variant) shows no default face")
	}
}

// viewFixtureDir points the folder loader at a fresh plugin directory
// and returns it, so delivery tests author panel files instead of stubbing
// the network.
func viewFixtureDir(t *testing.T, plugin string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), plugin)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir panel dir: %v", err)
	}
	prev := viewDirs
	viewDirs = func() map[string]string { return map[string]string{plugin: dir} }
	t.Cleanup(func() { viewDirs = prev })
	return dir
}

// writePanelFile authors one push-only folder panel: a marker label bound
// to the title, so the delivery test tells faces apart without a fetching
// view behind them.
func writePanelFile(t *testing.T, dir, kind, marker string) {
	t.Helper()
	src := `package views

//go:build ignore

import "github.com/ricochet2200/glimmer/inputs"

func (f *Folderkind) Build() {
	root := inputs.NewContainer("root")
	marker := inputs.NewLabel("` + marker + `", "")
	root.AddChild(marker)
	f.AddChild(root)
}

const FolderkindBindings = ` + "`" + `{
  "Records": [
    {"Target": "root", "Fields": [{"Target": "` + marker + `", "Column": "title"}]}
  ]
}` + "`" + `
`
	if err := os.WriteFile(filepath.Join(dir, kind+".glimmer.go"), []byte(src), 0o644); err != nil {
		t.Fatalf("write panel: %v", err)
	}
}

// A plugin file arriving after page mount delivers without a rebuild:
// the first selection falls back to base, the re-read registers the
// folder kind, and the showing selection upgrades to its face without
// another click.
func TestFolderPanels_UpgradesFallbackToDescriptor(t *testing.T) {
	dir := viewFixtureDir(t, "mci")
	prevTheme := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prevTheme) })
	prevSource := TicketViewSource
	TicketViewSource = ticketViewsFromFiles
	t.Cleanup(func() { TicketViewSource = prevSource })
	prevInterval := viewReloadInterval
	viewReloadInterval = 0
	t.Cleanup(func() { viewReloadInterval = prevInterval })
	prevAuto := ticketChatAutoConnect
	ticketChatAutoConnect = false
	t.Cleanup(func() { ticketChatAutoConnect = prevAuto })

	page := NewTickets()
	tree, _ := core.FindByID(page, "Tree1").(*inputs.Tree)
	if tree == nil {
		t.Fatal("no Tree1 on the page")
	}
	tree.SetSource(nil)
	tree.SetRoot(&inputs.TreeNode{Expanded: true, Children: []*inputs.TreeNode{
		{Label: "s", Record: map[string]any{"id": "s-1", "kind": "folderkind", "title": "S1"}},
	}})

	page.selectTicket("s-1")
	writePanelFile(t, dir, "folderkind", "default-face")
	page.selectTicket("s-1")
	// The re-read happens on the UI goroutine: drain until the showing
	// selection upgrades from base to the folder panel's face.
	deadline := time.Now().Add(10 * time.Second)
	for {
		page.drain()
		if gv, _ := core.FindByID(page, "desc-folderkind").(*cards.GlimmerView); gv != nil {
			if cur := page.currentView(); cur == tickets.View(gv) {
				if core.FindByID(gv, "desc-folderkind/default-face") != nil {
					return
				}
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("showing selection never upgraded to the folder face")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// errLoadBoom fails a stubbed source: the retry test counts attempts,
// never results.
var errLoadBoom = errors.New("load boom")

// A fallback selection re-reads after a failed load: one background
// attempt per interval, so a panel file saved after mount still delivers
// without a page rebuild.
func TestFolderPanels_FallbackRetriesStaleLoad(t *testing.T) {
	prevTheme := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prevTheme) })
	calls := 0
	prevSource := TicketViewSource
	TicketViewSource = func(context.Context) ([]tickets.KindDoc, error) {
		calls++
		return nil, errLoadBoom
	}
	t.Cleanup(func() { TicketViewSource = prevSource })
	prevInterval := viewReloadInterval
	viewReloadInterval = 0
	t.Cleanup(func() { viewReloadInterval = prevInterval })
	prevAuto := ticketChatAutoConnect
	ticketChatAutoConnect = false
	t.Cleanup(func() { ticketChatAutoConnect = prevAuto })

	page := NewTickets()
	deadline := time.Now().Add(10 * time.Second)
	for {
		page.drain()
		if calls >= 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("mount load never ran")
		}
		time.Sleep(10 * time.Millisecond)
	}
	tree, _ := core.FindByID(page, "Tree1").(*inputs.Tree)
	if tree == nil {
		t.Fatal("no Tree1 on the page")
	}
	tree.SetSource(nil)
	tree.SetRoot(&inputs.TreeNode{Expanded: true, Children: []*inputs.TreeNode{
		{Label: "u", Record: map[string]any{"id": "u-1", "kind": "unknownkind", "title": "U1"}},
	}})
	page.selectTicket("u-1")
	deadline = time.Now().Add(10 * time.Second)
	for {
		page.drain()
		if calls >= 2 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("fallback selection never retried the failed load")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// writeTicketDetailsPanelFile authors one folder panel file that places
// the default ticket detail view with NewTicketDetails("details") and
// declares a Label after it.
func writeTicketDetailsPanelFile(t *testing.T, dir, kind string) {
	t.Helper()
	src := `package views

//go:build ignore

import "github.com/ricochet2200/glimmer/inputs"

func (d *Detailkind) Build() {
	root := inputs.NewContainer("root")
	details := NewTicketDetails("details")
	root.AddChild(details)
	after := inputs.NewLabel("after", "after-details")
	root.AddChild(after)
	d.AddChild(root)
}
`
	if err := os.WriteFile(filepath.Join(dir, kind+".glimmer.go"), []byte(src), 0o644); err != nil {
		t.Fatalf("write panel: %v", err)
	}
}

// ticketDetailsPart finds the first cards.TicketDetails inside w.
func ticketDetailsPart(w core.Widget) *cards.TicketDetails {
	if w == nil {
		return nil
	}
	if td, ok := w.(*cards.TicketDetails); ok {
		return td
	}
	for _, ch := range w.Children() {
		if td := ticketDetailsPart(ch); td != nil {
			return td
		}
	}
	return nil
}

// childIndexOf returns target's index among its parent's children in
// root's tree, and the parent; -1 when target is not in the tree.
func childIndexOf(root, target core.Widget) (core.Widget, int) {
	var walk func(w core.Widget) (core.Widget, int)
	walk = func(w core.Widget) (core.Widget, int) {
		for i, ch := range w.Children() {
			if ch == target {
				return w, i
			}
			if p, idx := walk(ch); idx >= 0 {
				return p, idx
			}
		}
		return nil, -1
	}
	return walk(root)
}

// A kind's view file may place the default ticket detail view with
// NewTicketDetails("details"): the part mounts in the file's layout, the
// tickets host's SetRow drives it with the selected ticket, and the
// Label declared after it renders below it.
func TestSelectTicket_ViewFileHostsTicketDetails(t *testing.T) {
	dir := viewFixtureDir(t, "mci")
	writeTicketDetailsPanelFile(t, dir, "detailkind")
	prevTheme := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prevTheme) })
	prevSource := TicketViewSource
	TicketViewSource = ticketViewsFromFiles
	t.Cleanup(func() { TicketViewSource = prevSource })
	prevInterval := viewReloadInterval
	viewReloadInterval = 0
	t.Cleanup(func() { viewReloadInterval = prevInterval })
	prevAuto := ticketChatAutoConnect
	ticketChatAutoConnect = false
	t.Cleanup(func() { ticketChatAutoConnect = prevAuto })

	page := NewTickets()
	tree, _ := core.FindByID(page, "Tree1").(*inputs.Tree)
	if tree == nil {
		t.Fatal("no Tree1 on the page")
	}
	tree.SetSource(nil)
	tree.SetRoot(&inputs.TreeNode{Expanded: true, Children: []*inputs.TreeNode{
		{Label: "d", Record: map[string]any{"id": "d-1", "kind": "detailkind", "title": "Detail Title 1"}},
	}})

	deadline := time.Now().Add(10 * time.Second)
	for {
		page.drain()
		page.selectTicket("d-1")
		page.drain()
		if gv, _ := core.FindByID(page, "desc-detailkind").(*cards.GlimmerView); gv != nil {
			if cur := page.currentView(); cur == tickets.View(gv) {
				if td := ticketDetailsPart(gv); td != nil {
					title, _ := core.FindByID(td, "td-title").(*inputs.Label)
					after, _ := core.FindByID(gv, "desc-detailkind/after").(*inputs.Label)
					if title != nil && title.Text == "Detail Title 1" && after != nil {
						tdParent, tdIdx := childIndexOf(gv, td)
						afterParent, afterIdx := childIndexOf(gv, after)
						if tdParent != nil && tdParent == afterParent && tdIdx < afterIdx {
							return
						}
						t.Fatalf("details part (child %d) does not precede the after label (child %d) in their host", tdIdx, afterIdx)
					}
				}
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("view file's TicketDetails part never showed the selected ticket")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// A kind with both a compiled view and a served view file shows the
// file's view: the file always overrides the compiled panel.
func TestSelectTicket_ViewFileOverridesCompiledView(t *testing.T) {
	tickets.Register(tickets.Spec{
		Kind: "overridekind",
		View: "",
		New:  func() tickets.View { return cards.NewTicketDetails() },
	})
	dir := viewFixtureDir(t, "mci")
	writePanelFile(t, dir, "overridekind", "file-face")
	prevTheme := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prevTheme) })
	prevSource := TicketViewSource
	TicketViewSource = ticketViewsFromFiles
	t.Cleanup(func() { TicketViewSource = prevSource })
	prevInterval := viewReloadInterval
	viewReloadInterval = 0
	t.Cleanup(func() { viewReloadInterval = prevInterval })
	prevAuto := ticketChatAutoConnect
	ticketChatAutoConnect = false
	t.Cleanup(func() { ticketChatAutoConnect = prevAuto })

	page := NewTickets()
	tree, _ := core.FindByID(page, "Tree1").(*inputs.Tree)
	if tree == nil {
		t.Fatal("no Tree1 on the page")
	}
	tree.SetSource(nil)
	tree.SetRoot(&inputs.TreeNode{Expanded: true, Children: []*inputs.TreeNode{
		{Label: "o", Record: map[string]any{"id": "o-1", "kind": "overridekind", "title": "O1"}},
	}})

	deadline := time.Now().Add(10 * time.Second)
	for {
		page.drain()
		page.selectTicket("o-1")
		page.drain()
		if gv, _ := core.FindByID(page, "desc-overridekind").(*cards.GlimmerView); gv != nil {
			if cur := page.currentView(); cur == tickets.View(gv) {
				if core.FindByID(gv, "desc-overridekind/file-face") != nil {
					return
				}
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("selection never showed the view file's face over the compiled view")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
