package pages

import (
	"fmt"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/cards"
)

// descdPage builds a describe page entry for mapping tests.
func descdPage(id, title string) gql.DescribedPage {
	return gql.DescribedPage{ID: id, Title: title, Icon: "star", View: "main"}
}

// reconcileMint mints nodes with doc-unique IDs for reconcile tests.
func reconcileMint() (cards.ChildNodeFactory, *int) {
	seq := new(int)
	return func(typ string) models.NodeJSON {
		*seq++
		return models.NodeJSON{Type: typ, ID: fmt.Sprintf("minted-%d", *seq), Props: map[string]interface{}{"layout": "Vertical"}}
	}, seq
}

// TestReconcile_MountsSortedAndIdempotent pins mount order (new rows
// sorted by title among themselves at end of destinations) and
// idempotence (same rows twice mutate nothing: no phantom dirty).
func TestReconcile_MountsSortedAndIdempotent(t *testing.T) {
	doc := parseLegacyDoc(t, legacyRailSrc)
	mint, _ := reconcileMint()
	rows := []models.PageRow{
		{ID: "plugin:demo/zulu", Title: "Zulu", Icon: "flag", Plugin: "demo"},
		{ID: "ops", Title: "Alpha"},
	}
	reg := catalog.New()
	sum := ReconcileShellPages(doc, rows, mint, reg)
	if sum.Added != 2 || sum.Changed() != true {
		t.Fatalf("summary = %+v, want 2 adds", sum)
	}
	host := findPageHost(&doc.Root)
	labels := tabLabelStrings(host)
	want := []string{"Home", "Settings", "Alpha", "Zulu"}
	if !equalStrings(labels, want) {
		t.Fatalf("tabLabels = %v, want %v", labels, want)
	}
	// Markers on both mounts; plugin node is a bare placeholder (no stub
	// registered for demo).
	var dash, ops *models.NodeJSON
	for i := range host.Children {
		switch host.Children[i].Props["pageSource"] {
		case "plugin:demo/zulu":
			dash = &host.Children[i]
		case "ops":
			ops = &host.Children[i]
		}
	}
	if dash == nil || ops == nil {
		t.Fatal("mounted nodes carry no pageSource markers")
	}
	if dash.Type != "Container" || len(dash.Children) != 0 {
		t.Errorf("unregistered plugin should mount a bare placeholder, got %+v", dash)
	}
	// Same rows again: zero work.
	sum2 := ReconcileShellPages(doc, rows, mint, reg)
	if sum2 != (PageReconcileSummary{}) {
		t.Fatalf("second reconcile = %+v, want zero (idempotent)", sum2)
	}
}

// TestReconcile_RefreshWritesOnChangeOnly pins title/icon refresh with
// compare-before-write.
func TestReconcile_RefreshWritesOnChangeOnly(t *testing.T) {
	doc := parseLegacyDoc(t, legacyRailSrc)
	mint, _ := reconcileMint()
	reg := catalog.New()
	rows := []models.PageRow{{ID: "ops", Title: "Ops", Icon: "settings"}}
	ReconcileShellPages(doc, rows, mint, reg)

	rows[0].Title = "Operations"
	sum := ReconcileShellPages(doc, rows, mint, reg)
	if sum.Refreshed != 1 {
		t.Fatalf("summary = %+v, want 1 refresh", sum)
	}
	host := findPageHost(&doc.Root)
	if labels := tabLabelStrings(host); len(labels) < 3 || labels[2] != "Operations" {
		t.Fatalf("tabLabels = %v, want Operations third", labels)
	}
	sum2 := ReconcileShellPages(doc, rows, mint, reg)
	if sum2.Changed() {
		t.Fatalf("clean refresh = %+v, want no change", sum2)
	}
}

// TestReconcile_DropsHostRowsKeepsPluginRows pins the lifecycle split:
// absent host rows are data and drop (with nav/wires); absent plugin
// rows stay put (disable keeps position and user data).
func TestReconcile_DropsHostRowsKeepsPluginRows(t *testing.T) {
	doc := parseLegacyDoc(t, legacyRailSrc)
	mint, _ := reconcileMint()
	reg := catalog.New()
	rows := []models.PageRow{
		{ID: "plugin:demo/zulu", Title: "Zulu", Plugin: "demo"},
		{ID: "ops", Title: "Ops"},
	}
	ReconcileShellPages(doc, rows, mint, reg)
	n0 := len(findPageHost(&doc.Root).Children)

	sum := ReconcileShellPages(doc, rows[:1], mint, reg)
	if sum.Dropped != 1 {
		t.Fatalf("summary = %+v, want the host row dropped", sum)
	}
	host := findPageHost(&doc.Root)
	if len(host.Children) != n0-1 {
		t.Fatalf("children = %d, want %d", len(host.Children), n0-1)
	}
	for i := range host.Children {
		if host.Children[i].Props["pageSource"] == "ops" {
			t.Fatal("dropped host row still present")
		}
	}

	// Dropping the plugin row too must NOT remove its node.
	sum = ReconcileShellPages(doc, nil, mint, reg)
	if sum.Dropped != 0 {
		t.Fatalf("summary = %+v, want no drops for absent plugin rows", sum)
	}
	if len(findPageHost(&doc.Root).Children) != n0-1 {
		t.Fatal("absent plugin row removed its node")
	}
}

// TestReconcile_StackKeepsNavWiresInLockstep pins stack mounts and drops
// against nav buttons and Select wires.
func TestReconcile_StackKeepsNavWiresInLockstep(t *testing.T) {
	doc := parseLegacyDoc(t, legacySidebarSrc)
	mint, _ := reconcileMint()
	reg := catalog.New()
	rows := []models.PageRow{
		{ID: "plugin:demo/zulu", Title: "Zulu", Plugin: "demo"},
		{ID: "ops", Title: "Ops"},
	}
	sum := ReconcileShellPages(doc, rows, mint, reg)
	if sum.Added != 2 {
		t.Fatalf("summary = %+v, want 2 adds", sum)
	}
	host := findPageHost(&doc.Root)
	nav := findNavContainerExcluding(&doc.Root, nil)
	if nav == nil || len(nav.Children) != len(host.Children) {
		t.Fatalf("nav buttons = %v for %d pages, want one per page", nav, len(host.Children))
	}
	wires := selectWires(doc, host.ID)
	if len(wires) != len(host.Children) {
		t.Fatalf("Select wires = %d for %d pages", len(wires), len(host.Children))
	}
	for _, arg := range wires {
		if arg < 0 || arg >= len(host.Children) {
			t.Fatalf("wire arg %d out of range", arg)
		}
	}

	sum = ReconcileShellPages(doc, rows[1:], mint, reg)
	if sum.Dropped != 0 {
		t.Fatalf("plugin row absent: summary = %+v, want no drops", sum)
	}
	// "ops" is a host row (no plugin: id): once its query stops
	// carrying it, it drops with its nav button and wire. The plugin
	// row stays put.
	sum = ReconcileShellPages(doc, nil, mint, reg)
	if sum.Dropped != 1 {
		t.Fatalf("all rows absent: summary = %+v, want the host row dropped", sum)
	}
	host = findPageHost(&doc.Root)
	if len(host.Children) != 3 {
		t.Fatalf("children = %d, want 2 template pages + the plugin row", len(host.Children))
	}
	nav = findNavContainerExcluding(&doc.Root, nil)
	if len(nav.Children) != 3 || len(selectWires(doc, host.ID)) != 3 {
		t.Fatal("nav buttons and wires must follow the drop")
	}
	stays := false
	for i := range host.Children {
		if host.Children[i].Props["pageSource"] == "plugin:demo/zulu" {
			stays = true
		}
		if host.Children[i].Props["pageSource"] == "ops" {
			t.Fatal("dropped host row still present")
		}
	}
	if !stays {
		t.Fatal("absent plugin row removed its node")
	}
}

// TestReconcile_StubTypingAndRetype pins stub constructors: a registered
// stub types the mount; a later registration retypes a bare placeholder;
// user content blocks the retype.
func TestReconcile_StubTypingAndRetype(t *testing.T) {
	doc := parseLegacyDoc(t, legacyRailSrc)
	mint, _ := reconcileMint()
	bareReg := catalog.New()
	rows := []models.PageRow{{ID: "plugin:demo/dash", Title: "Dash", Plugin: "demo"}}
	ReconcileShellPages(doc, rows, mint, bareReg)
	host := findPageHost(&doc.Root)
	mounted := &host.Children[len(host.Children)-1]
	if mounted.Type != "Container" {
		t.Fatalf("unregistered plugin mounted %q, want Container placeholder", mounted.Type)
	}

	fullReg := catalog.New()
	fullReg.Register(&catalog.Entry{Type: "PluginDemoPage"})
	sum := ReconcileShellPages(doc, rows, mint, fullReg)
	if sum.Refreshed != 1 || mounted.Type != "PluginDemoPage" {
		t.Fatalf("summary = %+v, node = %+v, want retype to PluginDemoPage", sum, mounted)
	}

	// User content wins over the retype.
	mounted.Type = "Container"
	mounted.Children = []models.NodeJSON{{Type: "Label", ID: "l1"}}
	sum = ReconcileShellPages(doc, rows, mint, bareReg)
	if sum.Changed() {
		t.Fatalf("user content must block retype: %+v", sum)
	}
	sum = ReconcileShellPages(doc, rows, mint, fullReg)
	if sum.Changed() {
		t.Fatalf("user content must block retype: %+v", sum)
	}
	if mounted.Type != "Container" {
		t.Error("retype stomped user content")
	}
}

// TestReconcile_InvalidRowsSkipped pins per-entry validation: bad rows
// count Invalid and mount nothing.
func TestReconcile_InvalidRowsSkipped(t *testing.T) {
	doc := parseLegacyDoc(t, legacyRailSrc)
	mint, _ := reconcileMint()
	reg := catalog.New()
	n0 := len(findPageHost(&doc.Root).Children)
	sum := ReconcileShellPages(doc, []models.PageRow{{ID: ""}, {ID: "ok", Title: "Ok"}}, mint, reg)
	if sum.Invalid != 1 || sum.Added != 1 {
		t.Fatalf("summary = %+v, want 1 invalid + 1 add", sum)
	}
	if len(findPageHost(&doc.Root).Children) != n0+1 {
		t.Fatal("invalid row mounted a node")
	}
}

// TestPageRowFromDescribed pins the describe mapping, including the
// derived id when the entry omits one.
func TestPageRowFromDescribed(t *testing.T) {
	row := PageRowFromDescribed("mci", descdPage("plugin:mci/bugs", "Bugs"))
	if row.ID != "plugin:mci/bugs" || row.Title != "Bugs" || row.Plugin != "mci" {
		t.Fatalf("row = %+v", row)
	}
	derived := PageRowFromDescribed("acme", descdPage("", "Hello World"))
	if derived.ID != "plugin:acme/hello-world" {
		t.Fatalf("derived id = %q, want plugin:acme/hello-world", derived.ID)
	}
}
