package pages

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/models/gowrite"
	"example.com/garnish/app/nodeops"
	"example.com/garnish/app/projectwidgets"
)

// parseShellDoc parses the scaffold template for kind the way the scaffold
// tests do, so reskin tests start from exactly what a new project holds.
func parseShellDoc(t *testing.T, kind ShellKind) *models.Document {
	t.Helper()
	src := shellGlimmerTemplate(kind, nil)
	path := filepath.Join(t.TempDir(), "main_widget.glimmer.go")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc, err := goread.Parse(path, reg)
	if err != nil {
		t.Fatalf("parse %q template: %v", string(kind), err)
	}
	return doc
}

// pageIDs returns the hosted page IDs in order (via the shell host).
func pageIDs(doc *models.Document) []string {
	host := findPageHost(&doc.Root)
	if host == nil {
		return nil
	}
	ids := make([]string, 0, len(host.Children))
	for i := range host.Children {
		ids = append(ids, host.Children[i].ID)
	}
	return ids
}

// selectWires maps nav-button sender ID to its Select arg for wires aimed
// at the given stack.
func selectWires(doc *models.Document, stackID string) map[string]int {
	out := map[string]int{}
	for _, w := range doc.Wires {
		if w.ReceiverID != stackID || w.Method != "Select" || len(w.Args) != 1 {
			continue
		}
		if n, ok := w.Args[0].Value.(int); ok {
			out[w.SenderID] = n
		}
	}
	return out
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestDetectShellKind_AllTemplates pins chrome detection through the
// shared layout table: every scaffold template reads back as its own kind,
// so the inspector pre-selects the layout the project was created with.
func TestDetectShellKind_AllTemplates(t *testing.T) {
	for _, kind := range AllShellKinds {
		doc := parseShellDoc(t, kind)
		if got := detectShellKind(&doc.Root); got != kind {
			t.Errorf("detect(%q template) = %q", string(kind), string(got))
		}
	}
}

// TestReskin_RailToSidebar_PreservesPages is the core re-skin promise: the
// same page widgets (identities, titles, icons) move from a tab shell into
// a stack shell, and the new nav buttons match the pages one-for-one with
// correct Select wires.
func TestReskin_RailToSidebar_PreservesPages(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc := parseShellDoc(t, ShellRail)
	before := pageIDs(doc)

	if err := ReskinRootShell(doc, ShellSidebar, reg); err != nil {
		t.Fatalf("reskin rail→sidebar: %v", err)
	}
	if got := pageIDs(doc); !equalStrings(got, before) {
		t.Fatalf("pages after reskin = %v, want %v", got, before)
	}
	host := findPageHost(&doc.Root)
	if host == nil || host.Type != "StackedWidget" {
		t.Fatalf("reskinned host = %v, want the sidebar StackedWidget", host)
	}
	nav := findNavContainer(&doc.Root)
	if nav == nil {
		t.Fatal("reskinned sidebar has no nav button container")
	}
	if len(nav.Children) != len(before) {
		t.Fatalf("nav buttons = %d, want one per page (%d)", len(nav.Children), len(before))
	}
	for i := range nav.Children {
		want := []string{"Home", "Settings"}[i]
		if got := buttonText(&nav.Children[i]); got != want {
			t.Errorf("nav button %d text = %q, want %q", i, got, want)
		}
	}
	wires := selectWires(doc, host.ID)
	if len(wires) != len(before) {
		t.Fatalf("Select wires = %d, want one per page (%d): %v", len(wires), len(before), doc.Wires)
	}
	for i := range nav.Children {
		if got, ok := wires[nav.Children[i].ID]; !ok || got != i {
			t.Errorf("button %q wire = (%d, %v), want Select(%d)", nav.Children[i].ID, got, ok, i)
		}
	}
	if got, _ := doc.Root.Props["Shell"].(string); got != string(ShellSidebar) {
		t.Errorf("recorded Shell = %q, want sidebar", got)
	}
}

// TestReskin_SidebarToTopTabs carries stack-shell pages (titled by their
// nav buttons) back into a tab shell with labels intact.
func TestReskin_SidebarToTopTabs(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc := parseShellDoc(t, ShellSidebar)
	before := pageIDs(doc)

	if err := ReskinRootShell(doc, ShellTopTabs, reg); err != nil {
		t.Fatalf("reskin sidebar→top-tabs: %v", err)
	}
	if got := pageIDs(doc); !equalStrings(got, before) {
		t.Fatalf("pages after reskin = %v, want %v", got, before)
	}
	host := findPageHost(&doc.Root)
	if host == nil || host.Type != "TabView" {
		t.Fatalf("reskinned host = %v, want the top-tabs TabView", host)
	}
	if got := tabLabelStrings(host); !equalStrings(got, []string{"Home", "Settings"}) {
		t.Errorf("tabLabels after reskin = %v, want [Home Settings]", got)
	}
}

// TestReskin_TopTabsToDrawer covers tabs→stack: the reskin synthesizes
// canonical Select wires so the fresh drawer navigates (template-parsed nav
// wires are replaced, never reused, so stale IDs can't leak across).
func TestReskin_TopTabsToDrawer(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc := parseShellDoc(t, ShellTopTabs)
	before := pageIDs(doc)

	if err := ReskinRootShell(doc, ShellDrawer, reg); err != nil {
		t.Fatalf("reskin top-tabs→drawer: %v", err)
	}
	if got := pageIDs(doc); !equalStrings(got, before) {
		t.Fatalf("pages after reskin = %v, want %v", got, before)
	}
	host := findPageHost(&doc.Root)
	if host == nil || host.Type != "StackedWidget" {
		t.Fatalf("reskinned host = %v, want the drawer StackedWidget", host)
	}
	nav := findNavContainer(&doc.Root)
	if nav == nil || len(nav.Children) != len(before) {
		t.Fatalf("drawer nav buttons = %v, want one per page", nav)
	}
	if wires := selectWires(doc, host.ID); len(wires) != len(before) {
		t.Errorf("drawer Select wires = %d, want one per page (%d)", len(wires), len(before))
	}
}

// TestReskin_ExtraPageGetsButton covers a designer-grown page set: a third
// page added to the rail shell gains a third nav button and wire on the
// way to the top bar.
func TestReskin_ExtraPageGetsButton(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc := parseShellDoc(t, ShellRail)
	host := findPageHost(&doc.Root)
	extra := cloneNode(host.Children[0])
	extra.ID = "extra-page"
	host.Children = append(host.Children, extra)
	host.Props["tabLabels"] = append(tabLabelStrings(host), "Extra")
	host.Props["tabIcons"] = append(tabIconStrings(host), "")

	if err := ReskinRootShell(doc, ShellTopBar, reg); err != nil {
		t.Fatalf("reskin rail→top-bar: %v", err)
	}
	if got := pageIDs(doc); !equalStrings(got, []string{"home-page", "settings-page", "extra-page"}) {
		t.Fatalf("pages after reskin = %v", got)
	}
	nav := findNavContainer(&doc.Root)
	if nav == nil || len(nav.Children) != 3 {
		t.Fatalf("top-bar nav buttons = %v, want 3", nav)
	}
	if got := buttonText(&nav.Children[2]); got != "Extra" {
		t.Errorf("third nav button text = %q, want Extra", got)
	}
	wires := selectWires(doc, findPageHost(&doc.Root).ID)
	if len(wires) != 3 || wires[nav.Children[2].ID] != 2 {
		t.Errorf("top-bar Select wires = %v, want index 2 on the third button", wires)
	}
}

// TestReskin_SetsRootLayoutForFill pins the fill contract: re-skinning an
// old (pre-layout) scaffold adopts the template's root layout engine, and
// the page host carries stretch hints — the two halves that make the shell
// fill the main widget instead of huddling in the corner.
func TestReskin_SetsRootLayoutForFill(t *testing.T) {
	wantLayout := map[ShellKind]string{
		ShellRail: "Vertical", ShellTopTabs: "Vertical", ShellDrawer: "Vertical",
		ShellSidebar: "Horizontal", ShellSearch: "Vertical", ShellTopBar: "Vertical",
	}
	for _, kind := range AllShellKinds {
		reg := catalog.New()
		projectwidgets.RegisterAll(reg)
		doc := parseShellDoc(t, ShellRail)
		delete(doc.Root.Props, "layout") // pre-fix scaffolds set no root layout
		if err := ReskinRootShell(doc, kind, reg); err != nil {
			t.Fatalf("reskin rail→%s: %v", kind, err)
		}
		layout, _ := doc.Root.Props["layout"].(string)
		if layout != wantLayout[kind] {
			t.Errorf("%s root layout = %q, want %q", kind, layout, wantLayout[kind])
		}
		host := findPageHost(&doc.Root)
		if host == nil {
			t.Fatalf("%s reskin has no page host", kind)
		}
		hints, _ := host.Props["hints"].(map[string]interface{})
		if hints == nil {
			t.Fatalf("%s host carries no stretch hints", kind)
		}
		for _, key := range []string{"stretchH", "stretchV"} {
			var n int
			switch v := hints[key].(type) {
			case int:
				n = v
			case float64:
				n = int(v)
			}
			if n <= 0 {
				t.Errorf("%s host hint %q = %v, want a positive stretch weight", kind, key, hints[key])
			}
		}
	}
}

// TestReskin_PreservesPageContent is the anti-destruction proof: pages keep
// their subtrees, props, and internal wires across a re-skin — only HOW
// they are displayed changes.
func TestReskin_PreservesPageContent(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc := parseShellDoc(t, ShellDrawer)
	host := findPageHost(&doc.Root)
	if host == nil {
		t.Fatal("drawer template has no page host")
	}
	// Enrich the first page: a custom prop, a nested subtree, and an
	// internal wire between two nested widgets (untouched by chrome surgery).
	page := &host.Children[0]
	if page.Props == nil {
		page.Props = map[string]interface{}{}
	}
	page.Props["Wrap"] = true
	page.Children = []models.NodeJSON{
		{Type: "TextInput", ID: "page-field", Props: map[string]interface{}{"text": "name"}},
		{Type: "Button", ID: "page-btn", Props: map[string]interface{}{"text": "Apply"}},
	}
	doc.Wires = append(doc.Wires, models.Wire{
		SenderID: "page-btn", SenderType: "Button", SignalName: "Clicked",
		ReceiverID: "page-field", ReceiverType: "TextInput", Method: "SetText",
		Args: []models.Arg{{Value: "hi"}},
	})
	want := cloneNode(*page)

	if err := ReskinRootShell(doc, ShellTopBar, reg); err != nil {
		t.Fatalf("reskin drawer→top-bar: %v", err)
	}
	var got *models.NodeJSON
	for i := range findPageHost(&doc.Root).Children {
		if c := &findPageHost(&doc.Root).Children[i]; c.ID == want.ID {
			got = c
			break
		}
	}
	if got == nil {
		t.Fatalf("enriched page %q missing after reskin", want.ID)
	}
	if !reflect.DeepEqual(*got, want) {
		t.Errorf("page changed by reskin:\n got %+v\nwant %+v", *got, want)
	}
	kept := false
	for _, w := range doc.Wires {
		if w.SenderID == "page-btn" && w.ReceiverID == "page-field" && w.Method == "SetText" {
			kept = true
		}
	}
	if !kept {
		t.Error("page-internal wire lost by reskin")
	}
}

// TestReskin_RailToSidebar_PreservesIcons pins icon carry across the
// tab→stack boundary: rail tabIcons land on the sidebar nav buttons'
// IconName prop (previously only titles survived).
func TestReskin_RailToSidebar_PreservesIcons(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc := parseShellDoc(t, ShellRail)

	if err := ReskinRootShell(doc, ShellSidebar, reg); err != nil {
		t.Fatalf("reskin rail→sidebar: %v", err)
	}
	nav := findNavContainer(&doc.Root)
	if nav == nil || len(nav.Children) != 2 {
		t.Fatalf("nav buttons = %v, want 2", nav)
	}
	for i, want := range []string{"home", "settings"} {
		if got := buttonIcon(&nav.Children[i]); got != want {
			t.Errorf("nav button %d icon = %q, want %q", i, got, want)
		}
	}
}

// TestReskin_SidebarToDrawer_PreservesIcons pins icon carry across the
// stack→stack boundary through the wire-authoritative title path.
func TestReskin_SidebarToDrawer_PreservesIcons(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc := parseShellDoc(t, ShellSidebar)

	if err := ReskinRootShell(doc, ShellDrawer, reg); err != nil {
		t.Fatalf("reskin sidebar→drawer: %v", err)
	}
	nav := findNavContainer(&doc.Root)
	if nav == nil || len(nav.Children) != 2 {
		t.Fatalf("nav buttons = %v, want 2", nav)
	}
	for i, want := range []string{"home", "settings"} {
		if got := buttonIcon(&nav.Children[i]); got != want {
			t.Errorf("nav button %d icon = %q, want %q", i, got, want)
		}
	}
}

// TestReskin_SidebarToTopTabs_PreservesIcons pins icon carry across the
// stack→tab boundary into tabIcons.
func TestReskin_SidebarToTopTabs_PreservesIcons(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc := parseShellDoc(t, ShellSidebar)

	if err := ReskinRootShell(doc, ShellTopTabs, reg); err != nil {
		t.Fatalf("reskin sidebar→top-tabs: %v", err)
	}
	host := findPageHost(&doc.Root)
	if host == nil || host.Type != "TabView" {
		t.Fatalf("reskinned host = %v, want TabView", host)
	}
	if got := tabIconStrings(host); !equalStrings(got, []string{"home", "settings"}) {
		t.Errorf("tabIcons after reskin = %v, want [home settings]", got)
	}
}

// TestReskin_IgnoresPageInternalButtonRows pins scoped nav search: a page
// containing its own all-Button container (document-ordered before the
// shell nav) must not hijack title/icon recovery.
func TestReskin_IgnoresPageInternalButtonRows(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc := parseShellDoc(t, ShellDrawer)
	host := findPageHost(&doc.Root)
	if host == nil || len(host.Children) == 0 {
		t.Fatal("drawer template has no pages")
	}
	// A page-internal toolbar: all-Button container inside the page subtree,
	// ordered before the shell nav in document order (stack precedes drawer).
	host.Children[0].Children = append(host.Children[0].Children, models.NodeJSON{
		Type: "Container", ID: "page-toolbar",
		Children: []models.NodeJSON{
			{Type: "Button", ID: "tb-a", Props: map[string]interface{}{"text": "Cut"}},
			{Type: "Button", ID: "tb-b", Props: map[string]interface{}{"text": "Copy"}},
		},
	})

	if err := ReskinRootShell(doc, ShellSidebar, reg); err != nil {
		t.Fatalf("reskin drawer→sidebar: %v", err)
	}
	nav := findNavContainer(&doc.Root)
	if nav == nil || len(nav.Children) != 2 {
		t.Fatalf("nav buttons = %v, want one per page (2)", nav)
	}
	for i, want := range []string{"Home", "Settings"} {
		if got := buttonText(&nav.Children[i]); got != want {
			t.Errorf("nav button %d text = %q, want %q", i, got, want)
		}
	}
	if got := pageIDs(doc); !equalStrings(got, []string{"home-page", "settings-page"}) {
		t.Errorf("pages after reskin = %v, want [home-page settings-page]", got)
	}
}

// parseMainPageDoc parses the dogfood main_page.glimmer.go the way the
// designer would open it: project widgets registered so the New<Page>()
// constructors resolve.
func parseMainPageDoc(t *testing.T) *models.Document {
	t.Helper()
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc, err := goread.Parse("main_page.glimmer.go", reg)
	if err != nil {
		t.Fatalf("parse main_page.glimmer.go: %v", err)
	}
	return doc
}

// wantDestinationIDs lists the page content IDs of a TabView host in rail
// order — action menu hosts excluded — so reskin tests compare against
// pages, not chrome.
func wantDestinationIDs(t *testing.T, host *models.NodeJSON) []string {
	t.Helper()
	var want []string
	for _, r := range nodeops.TabPageRails(host) {
		cp := nodeops.TabChildPosAt(host, r)
		if cp < 0 || cp >= len(host.Children) {
			t.Fatalf("destination rail %d owns no child", r)
		}
		want = append(want, host.Children[cp].ID)
	}
	return want
}

// TestReskin_MainPageExtractsPages proves the dogfood rail feeds the shell
// page list: the host is the main-rail TabView and every tab destination
// (including the wrapped Tickets/Plugins containers and the empty-label
// Plugins tab) extracts with a non-empty title.
func TestReskin_MainPageExtractsPages(t *testing.T) {
	doc := parseMainPageDoc(t)
	host := findPageHost(&doc.Root)
	if host == nil || host.Type != "TabView" {
		t.Fatalf("page host = %v, want the main-rail TabView", host)
	}
	pages, _, _ := extractShellPages(&doc.Root, doc.Wires)
	if len(pages) == 0 {
		t.Fatal("no pages extracted from main_page")
	}
	for _, want := range []string{"designer", "uml", "files"} {
		found := false
		for _, p := range pages {
			if p.Node.ID == want {
				found = true
			}
		}
		if !found {
			t.Errorf("page %q missing from extraction (got %v)", want, pageIDs(doc))
		}
	}
	// The empty-label Plugins tab extracts verbatim: "no title" is user
	// data (the canvas renders it blank), not a gap to fill with the
	// child ID — a transplant must never rename a tab.
	for _, p := range pages {
		if p.Node.ID == "Container2" && p.Title != "" {
			t.Errorf("empty-label tab extracted as %q, want verbatim empty", p.Title)
		}
	}
	// The trailing menu action is chrome, not a page.
	for _, p := range pages {
		if p.Node.ID == "main_rail_action_menu_" {
			t.Errorf("action menu host extracted as a page")
		}
	}
}

// TestReskin_MainPageRailToSidebar_PreservesPages carries the dogfood page
// set (IDs, titles, icons, subtrees) into a stack shell with one nav button
// and one Select wire per page.
func TestReskin_MainPageRailToSidebar_PreservesPages(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc := parseMainPageDoc(t)
	before := wantDestinationIDs(t, findPageHost(&doc.Root))

	if err := ReskinRootShell(doc, ShellSidebar, reg); err != nil {
		t.Fatalf("reskin main_page rail→sidebar: %v", err)
	}
	if got := pageIDs(doc); !equalStrings(got, before) {
		t.Fatalf("pages after reskin = %v, want %v", got, before)
	}
	host := findPageHost(&doc.Root)
	if host == nil || host.Type != "StackedWidget" {
		t.Fatalf("reskinned host = %v, want the sidebar StackedWidget", host)
	}
	nav := findNavContainer(&doc.Root)
	if nav == nil || len(nav.Children) != len(before) {
		t.Fatalf("nav buttons = %v, want one per page (%d)", nav, len(before))
	}
	if wires := selectWires(doc, host.ID); len(wires) != len(before) {
		t.Errorf("Select wires = %d, want one per page (%d)", len(wires), len(before))
	}
}

// TestReskin_MainPageRailToTopTabs_PreservesLabels carries the dogfood rail
// (with its spacer/action tail) into a plain tab strip with labels intact.
func TestReskin_MainPageRailToTopTabs_PreservesLabels(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc := parseMainPageDoc(t)
	host := findPageHost(&doc.Root)
	// Want the labels verbatim at destination rails — including "" (the
	// empty-label Plugins tab): a re-skin must never rename a tab.
	var wantLabels []string
	allLabels := tabLabelStrings(host)
	for _, r := range nodeops.TabPageRails(host) {
		if r < len(allLabels) {
			wantLabels = append(wantLabels, allLabels[r])
		}
	}

	if err := ReskinRootShell(doc, ShellTopTabs, reg); err != nil {
		t.Fatalf("reskin main_page rail→top-tabs: %v", err)
	}
	gotHost := findPageHost(&doc.Root)
	if gotHost == nil || gotHost.Type != "TabView" {
		t.Fatalf("reskinned host = %v, want a TabView", gotHost)
	}
	if got := tabLabelStrings(gotHost); !equalStrings(got, wantLabels) {
		t.Errorf("tabLabels after reskin = %v, want %v", got, wantLabels)
	}
}

// TestReskin_MainPageEmitRoundTrip proves a reskinned main_page saves:
// emit the sidebar reskin and re-parse it like the designer save path.
func TestReskin_MainPageEmitRoundTrip(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc := parseMainPageDoc(t)
	want := wantDestinationIDs(t, findPageHost(&doc.Root))

	if err := ReskinRootShell(doc, ShellSidebar, reg); err != nil {
		t.Fatalf("reskin main_page rail→sidebar: %v", err)
	}
	tmp := filepath.Join(t.TempDir(), "main_page.glimmer.go")
	if data, err := os.ReadFile("main_page.glimmer.go"); err == nil {
		os.WriteFile(tmp, data, 0o644)
	}
	out, err := gowrite.Build(tmp, doc, reg, "pages")
	if err != nil {
		t.Fatalf("gowrite.Build: %v", err)
	}
	if err := os.WriteFile(tmp, out, 0o644); err != nil {
		t.Fatalf("write tmp: %v", err)
	}
	doc2, err := goread.Parse(tmp, reg)
	if err != nil {
		t.Fatalf("re-parse reskinned main_page: %v\n--- src ---\n%s", err, out)
	}
	if got := pageIDs(doc2); !equalStrings(got, want) {
		t.Errorf("pages after emit round-trip = %v, want %v", got, want)
	}
}

// TestShellTemplates_CarryAlertStrip pins the shell contract: every
// scaffold template reserves global-message presentation with a closed
// notice strip (stable ID "main-alert"). The sidebar nests it in the
// side column (its root is horizontal); the rest hang it off the root.
func TestShellTemplates_CarryAlertStrip(t *testing.T) {
	for _, kind := range AllShellKinds {
		doc := parseShellDoc(t, kind)
		al := findNodeByID(&doc.Root, "main-alert")
		if al == nil {
			t.Errorf("%s template has no main-alert strip", kind)
			continue
		}
		if al.Type != "NotificationList" {
			t.Errorf("%s main-alert is %q, want NotificationList", kind, al.Type)
		}
		if open, _ := al.Props["Open"].(bool); open {
			t.Errorf("%s main-alert should parse closed", kind)
		}
	}
}

// TestShellTemplates_SidebarAlertNestsInSide pins the sidebar exception:
// with a horizontal root the strip lives atop the side column, never as
// a root child beside the content.
func TestShellTemplates_SidebarAlertNestsInSide(t *testing.T) {
	doc := parseShellDoc(t, ShellSidebar)
	for i := range doc.Root.Children {
		if doc.Root.Children[i].ID == "main-alert" {
			t.Fatal("sidebar main-alert must not be a root child (horizontal root)")
		}
	}
	side := findNodeByID(&doc.Root, "main-side")
	if side == nil {
		t.Fatal("sidebar template has no main-side column")
	}
	found := false
	for i := range side.Children {
		if side.Children[i].ID == "main-alert" {
			found = true
		}
	}
	if !found {
		t.Error("sidebar main-alert should be the side column's first child")
	}
}

// TestReskin_RailToSidebar_CarriesAlertStrip pins chrome transplant for
// the strip: exactly one main-alert survives, with the pages.
func TestReskin_RailToSidebar_CarriesAlertStrip(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc := parseShellDoc(t, ShellRail)

	if err := ReskinRootShell(doc, ShellSidebar, reg); err != nil {
		t.Fatalf("reskin rail→sidebar: %v", err)
	}
	n := 0
	var walk func(nd *models.NodeJSON)
	walk = func(nd *models.NodeJSON) {
		if nd.ID == "main-alert" {
			n++
		}
		for i := range nd.Children {
			walk(&nd.Children[i])
		}
	}
	walk(&doc.Root)
	if n != 1 {
		t.Errorf("main-alert count after reskin = %d, want exactly 1", n)
	}
}

// TestReskin_EmptyRootAdoptsPlaceholders covers re-skinning a root whose
// chrome was deleted: the template (placeholders included) is adopted
// rather than erroring.
func TestReskin_EmptyRootAdoptsPlaceholders(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc := parseShellDoc(t, ShellRail)
	doc.Root.Children = nil
	doc.Wires = nil

	if err := ReskinRootShell(doc, ShellSidebar, reg); err != nil {
		t.Fatalf("reskin empty root: %v", err)
	}
	if got := pageIDs(doc); !equalStrings(got, []string{"home-page", "settings-page"}) {
		t.Errorf("pages after reskin = %v, want template placeholders", got)
	}
}
