package pagecheck

import (
	"path/filepath"
	"testing"

	"example.com/garnish/conformance"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// TestFirstEscape exercises the containment walk directly on a hand-built tree,
// decoupled from materialization: a child laid past its parent's edge is
// flagged; a contained child is not; the walk recurses into grandchildren.
func TestFirstEscape(t *testing.T) {
	parent := core.NewBaseWidget("p")
	parent.SetBounds(render.Rect{X: 0, Y: 0, W: 100, H: 100})

	inside := core.NewBaseWidget("inside")
	inside.SetBounds(render.Rect{X: 10, Y: 10, W: 50, H: 50})
	parent.AddChild(inside)

	if msg := firstEscape(parent); msg != "" {
		t.Errorf("contained child must not flag, got %q", msg)
	}

	// A grandchild escaping a deeper parent must still be caught.
	grand := core.NewBaseWidget("grand")
	grand.SetBounds(render.Rect{X: 40, Y: 40, W: 80, H: 80}) // 40+80=120 > inside's 60 edge
	inside.AddChild(grand)

	if msg := firstEscape(parent); msg == "" {
		t.Error("grandchild escaping its parent must be flagged")
	}
}

// TestCheckGlimmerFile_SamePackageWidgets pins headless coverage of pages
// that embed same-package project widgets (
// configure_binding embeds NewDataSourcePicker; main_page embeds NewDesigner).
// The checker cannot import the pages package for the real constructors
// without an import cycle, so these resolve as opaque placeholders — but the
// files must parse and check, not fail with "no catalog entry registered".
func TestCheckGlimmerFile_SamePackageWidgets(t *testing.T) {
	for _, f := range []string{
		"../../pages/configure_binding.glimmer.go",
		"../../pages/main_page.glimmer.go",
	} {
		if _, err := CheckGlimmerFile(f, DefaultPageW, DefaultPageH); err != nil {
			t.Errorf("CheckGlimmerFile(%s): %v", f, err)
		}
	}
}

// TestCheckGlimmerFile_ScanPages runs the full pipeline over garnish's own
// .glimmer.go files. It asserts nothing about the count — real pages may
// legitimately clip or fail to materialize headless — but it proves the
// parse→materialize→preview→layout→walk path runs end to end and logs the
// page-level clipping it finds, which is the payoff of this harness.
func TestCheckGlimmerFile_ScanPages(t *testing.T) {
	files := designedPageFiles(t)
	if len(files) == 0 {
		t.Skip("no .glimmer.go files found relative to package dir")
	}

	scanned, findings := 0, 0
	for _, f := range files {
		res, err := CheckGlimmerFile(f, DefaultPageW, DefaultPageH)
		if err != nil {
			t.Logf("parse skipped %s: %v", filepath.Base(f), err)
			continue
		}
		scanned++
		for _, fd := range res {
			findings++
			t.Logf("[%s] %s", fd.Rule, fd.Message)
		}
	}
	t.Logf("pagecheck scanned %d/%d .glimmer.go files, %d finding(s) across all page rules", scanned, len(files), findings)
}

// TestCheckGlimmerFile_PluginCardNoEmptyContainer is the regression for bug
// fc0d8904: the headless page check materializes cards.NewPluginCard with an
// empty access summary, which hides both action buttons, and the accessActions
// row was flagged as an empty container. The row is excused now because the
// sibling plugin_card.go wires it by ID and hides it with its buttons, not
// because the empty-container rule was weakened. The relative path matters:
// wiredIDs derives the sibling from it, as the production scan does.
func TestCheckGlimmerFile_PluginCardNoEmptyContainer(t *testing.T) {
	findings, err := CheckGlimmerFile("../../cards/plugin_card.glimmer.go", DefaultPageW, DefaultPageH)
	if err != nil {
		t.Fatalf("CheckGlimmerFile: %v", err)
	}
	for _, f := range findings {
		if f.Rule == conformance.RuleEmptyContainer {
			t.Errorf("empty-container finding on the plugin card: %+v", f)
		}
	}
}

// TestCheckGlimmerFile_EditorFixtureNoEmptyContainer is the regression for bug
// 7305be2e: the editor fixture's toolbar held two empty groups and the paper
// column was padded by four empty spacer containers, which tripped
// empty-container and ragged-width. The fixture was fixed (the groups removed,
// the padding moved onto the paper column's style), not the rules weakened.
func TestCheckGlimmerFile_EditorFixtureNoEmptyContainer(t *testing.T) {
	findings, err := CheckGlimmerFile("testdata/files_editor.glimmer.go", DefaultPageW, DefaultPageH)
	if err != nil {
		t.Fatalf("CheckGlimmerFile: %v", err)
	}
	for _, f := range findings {
		if f.Rule == conformance.RuleEmptyContainer || f.Rule == conformance.RuleRaggedWidth {
			t.Errorf("%s finding on the editor fixture: %+v", f.Rule, f)
		}
	}
}

// TestCheckGlimmerFile_NewPageDialogNoActionRun is the regression for bug
// 7ded80e2: the New Page dialog footer held three consecutive labelled,
// contained buttons (Generate Outlined, Connect Outlined, Create Filled) and
// tripped the action-run rule. Generate is now a Text button, so the footer
// holds a run of two and the page checks clean. The relative path matters:
// wiredIDs derives the sibling from it, as the production scan does.
func TestCheckGlimmerFile_NewPageDialogNoActionRun(t *testing.T) {
	findings, err := CheckGlimmerFile("../../pages/new_page_dialog.glimmer.go", DefaultPageW, DefaultPageH)
	if err != nil {
		t.Fatalf("CheckGlimmerFile: %v", err)
	}
	for _, f := range findings {
		if f.Rule == conformance.RuleActionRun {
			t.Errorf("action-run finding on the new-page dialog: %+v", f)
		}
		if f.Rule == conformance.RuleSinglePrimary {
			t.Errorf("single-primary finding on the new-page dialog: %+v", f)
		}
	}
}

// TestCheckGlimmerFile_FilesPageNoIconButtonTooltip is the regression for bug
// 082b2d20: the Files page's explorer toolbar buttons (addFile/addFolder,
// created internally by files.NewFileExplorer) were flagged by
// icon-button-tooltip because their hover text hung on a free-standing
// inputs.AttachToolTip child while Button.Tooltip stayed empty. The fix is in
// glimmer's styleToolbarButton, which sets the button's own Tooltip via
// SetTooltip (hover text and accessible name); the rule is not weakened. The
// relative path matters: the sibling lookup derives from it, as the
// production scan does.
func TestCheckGlimmerFile_FilesPageNoIconButtonTooltip(t *testing.T) {
	findings, err := CheckGlimmerFile("../../docpage/page.glimmer.go", DefaultPageW, DefaultPageH)
	if err != nil {
		t.Fatalf("CheckGlimmerFile: %v", err)
	}
	for _, f := range findings {
		if f.Rule == conformance.RuleIconButtonTooltip {
			t.Errorf("icon-button-tooltip finding on the Files page: %+v", f)
		}
	}
}

// TestCheckGlimmerFile_EditorFixtureButtonAreaBudget is the regression for bug
// 2ad70194: Post and Reply were both Filled and together covered 2.0% of the
// page; Reply is repeated per thread, so it steps down to Text and Post stays
// the rail's one primary.
func TestCheckGlimmerFile_EditorFixtureButtonAreaBudget(t *testing.T) {
	findings, err := CheckGlimmerFile("testdata/files_editor.glimmer.go", DefaultPageW, DefaultPageH)
	if err != nil {
		t.Fatalf("CheckGlimmerFile: %v", err)
	}
	for _, f := range findings {
		if f.Rule == conformance.RuleButtonAreaBudget {
			t.Errorf("button-area-budget finding on the editor fixture: %+v", f)
		}
	}
}

// TestLayoutRootHonoursDeclaredMaximum pins layoutRoot: a root with a fixed
// size is laid out at that size, capped per axis, rather than stretched to
// the full page.
func TestLayoutRootHonoursDeclaredMaximum(t *testing.T) {
	r := core.NewBaseWidget("r")
	r.SetFixedSize(0, 50)
	layoutRoot(r, 1000, 700)
	if b := r.Bounds(); b.W != 1000 || b.H != 50 {
		t.Errorf("fixed height root: got %dx%d, want 1000x50", b.W, b.H)
	}

	r2 := core.NewBaseWidget("r2")
	r2.SetFixedSize(416, 0)
	layoutRoot(r2, 1000, 700)
	if b := r2.Bounds(); b.W != 416 || b.H != 700 {
		t.Errorf("fixed width root: got %dx%d, want 416x700", b.W, b.H)
	}

	r3 := core.NewBaseWidget("r3")
	layoutRoot(r3, 1000, 700)
	if b := r3.Bounds(); b.W != 1000 || b.H != 700 {
		t.Errorf("unconstrained root: got %dx%d, want 1000x700", b.W, b.H)
	}
}

// TestButtonBudgetIsAShareOfThePage pins the button budget denominator: a
// small fixed-size root holding one 100x40 Filled button is 5% of its own
// area but under 1% of the 1000x700 page, so CheckWidget reports no
// button-area-budget finding.
func TestButtonBudgetIsAShareOfThePage(t *testing.T) {
	root := core.NewBaseWidget("root")
	root.SetFixedSize(200, 400)
	b := inputs.NewButton("ok", "OK")
	b.SetVariant(theme.ButtonFilled)
	b.SetFixedSize(100, 40)
	root.AddChild(b)
	for _, f := range CheckWidget(root, "x", 1000, 700) {
		if f.Rule == conformance.RuleButtonAreaBudget {
			t.Errorf("button budget is a share of the page, got finding: %+v", f)
		}
	}
}

// TestCheckGlimmerFile_InlineRowGapsOnGrid is the regression for bug 8f55b910:
// the domain-node field row, the domain-node subscriber row and the chart bind
// panel's "Columns the query returns" head used a fractional Space multiple
// (Space(1.5) = 6px, Space(0.5) = 2px) as an inline row gap, which tripped
// off-grid-spacing. The role for an inline gap is theme.GapUnitTight (4dp). The
// test does not skip under -short: the full sweep skips unchanged files there,
// so this keeps the three rows checked on every run.
func TestCheckGlimmerFile_InlineRowGapsOnGrid(t *testing.T) {
	for _, f := range []string{
		"../../cards/domain_nodes_field_row.glimmer.go",
		"../../cards/domain_nodes_subscriber_row.glimmer.go",
		"../../cards/chart_bind_panel.glimmer.go",
	} {
		findings, err := CheckGlimmerFile(f, DefaultPageW, DefaultPageH)
		if err != nil {
			t.Fatalf("CheckGlimmerFile(%s): %v", f, err)
		}
		for _, fd := range findings {
			if fd.Rule == conformance.RuleOffGridSpacing {
				t.Errorf("off-grid-spacing finding in %s: %+v", f, fd)
			}
		}
	}
}

// TestCheckGlimmerFile_PluginsHeaderRailDoesNotClip pins the Plugins page's
// detail header row: at 1000 wide the row is short, so the ButtonGroup1 rail
// takes the shortfall and folds its trailing entries into the overflow menu
// instead of pushing Reject and Unregister past the row's edge.
func TestCheckGlimmerFile_PluginsHeaderRailDoesNotClip(t *testing.T) {
	findings, err := CheckGlimmerFile("../../pages/plugins.glimmer.go", DefaultPageW, DefaultPageH)
	if err != nil {
		t.Fatalf("CheckGlimmerFile: %v", err)
	}
	for _, f := range findings {
		if f.Rule == conformance.RuleClipping {
			t.Errorf("clipping finding on the plugins page: %s", f.Message)
		}
	}
}

// TestCheckGlimmerFile_DataSourcePickerDoesNotClip pins the DataSourcePicker:
// at 1000x700 the four SourceKind cards are taller than the room left under
// the title, and the picker hosts them in SourceScroll — a vertically
// scrolling container filling the leftover height of the vertical root layout
// — so the overflow is reachable by scrolling, not clipped.
func TestCheckGlimmerFile_DataSourcePickerDoesNotClip(t *testing.T) {
	findings, err := CheckGlimmerFile("../../pages/data_source_picker.glimmer.go", DefaultPageW, DefaultPageH)
	if err != nil {
		t.Fatalf("CheckGlimmerFile: %v", err)
	}
	for _, f := range findings {
		if f.Rule == conformance.RuleClipping {
			t.Errorf("clipping finding on the data-source picker: %s", f.Message)
		}
	}
}
