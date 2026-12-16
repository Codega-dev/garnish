package adminsettings

import (
	"fmt"
	"testing"

	appcatalog "example.com/garnish/app/catalog"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/projectwidgets"
	"example.com/garnish/cards"
	"example.com/garnish/conformance"
	"example.com/garnish/conformance/pagecheck"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// pageRules runs every page rule pagecheck.CheckDocument runs, over a widget
// tree the caller has already driven (a tab selected, every section opened).
// CheckDocument itself can only look at the page as Build leaves it, which for
// a TabView is its first tab; the rules and their order are the same.
func pageRules(root core.Widget, file string, w, h int) []conformance.Finding {
	root.Measure(render.Constraints{MaxW: w, MaxH: h})
	root.Layout(render.Rect{X: 0, Y: 0, W: w, H: h})
	var out []conformance.Finding
	if esc := pagecheck.Escapes(root); len(esc) > 0 {
		out = append(out, conformance.Finding{
			File: file, Rule: conformance.RuleClipping, Severity: conformance.Advisory,
			Message: fmt.Sprintf("page clipping at %dx%d: %s", w, h, esc[0].Describe()),
		})
	}
	for _, check := range []func(core.Widget, string) []conformance.Finding{
		pagecheck.CheckChipContrast, pagecheck.CheckRedundantNesting, pagecheck.CheckRaggedWidth,
		pagecheck.CheckWidgetOverlap, pagecheck.CheckOffGridSpacing, pagecheck.CheckTextTruncation,
		pagecheck.CheckTextContrast, pagecheck.CheckUnboundView, pagecheck.CheckEmptyContainer,
		pagecheck.CheckTouchingButtons, pagecheck.CheckSinglePrimary, pagecheck.CheckActionRun,
		pagecheck.CheckIconFirstAction, pagecheck.CheckIconNeedsLabel, pagecheck.CheckIconButtonTooltip,
		pagecheck.CheckButtonAreaBudget,
	} {
		out = append(out, check(root, file)...)
	}
	return out
}

// designerPage builds the page the way the designer's canvas does: the glimmer
// file parsed by its reader, materialized, and seeded with preview rows.
func designerPage(t *testing.T, file string) core.Widget {
	t.Helper()
	reg := appcatalog.New()
	projectwidgets.RegisterAll(reg)
	doc, err := goread.ParseLenient(file, reg)
	if err != nil {
		t.Fatalf("the designer's reader refuses %s: %v", file, err)
	}
	root := cards.Materialize(reg, doc)
	if root == nil {
		t.Fatalf("%s materializes to nothing", file)
	}
	core.PreviewTree(root)
	return root
}

// tabsAndSections lists every TabView and Accordion under root, including the
// pages a TabView is not showing.
func tabsAndSections(root core.Widget) (tabs []*inputs.TabView, sections []*inputs.Accordion) {
	var visit func(w core.Widget)
	visit = func(w core.Widget) {
		switch v := w.(type) {
		case *inputs.TabView:
			tabs = append(tabs, v)
		case *inputs.Accordion:
			sections = append(sections, v)
		}
		kids := w.Children()
		if o, ok := w.(core.AllChildrenOwner); ok {
			kids = o.AllChildren()
		}
		for _, c := range kids {
			visit(c)
		}
	}
	visit(root)
	return tabs, sections
}

// sweepPage runs the page rules on build() once per tab of every TabView, with
// every Accordion section open, and fails on any finding. build must return a
// fresh page each call.
func sweepPage(t *testing.T, file string, w, h int, build func() core.Widget) {
	t.Helper()
	open := func(root core.Widget) {
		_, sections := tabsAndSections(root)
		for _, a := range sections {
			a.SetExpanded(true)
		}
	}
	report := func(where string, findings []conformance.Finding) {
		for _, f := range findings {
			sev := "advisory"
			if f.Severity == conformance.Blocking {
				sev = "blocking"
			}
			t.Errorf("%s [%s %s] %s", where, sev, f.Rule, f.Message)
		}
	}

	first := build()
	t.Cleanup(func() { core.FireUnmount(first) })
	open(first)
	report("(first tabs)", pageRules(first, file, w, h))

	tabs, _ := tabsAndSections(build())
	for _, tv := range tabs {
		id, n := tv.ID(), tv.Stack().Count()
		for i := 0; i < n; i++ {
			root := build()
			open(root)
			view, _ := core.FindByID(root, id).(*inputs.TabView)
			if view == nil {
				t.Fatalf("tab view %q vanished", id)
			}
			view.Select(i)
			label := fmt.Sprintf("tab %q #%d", id, i)
			if b := view.HeaderButton(i); b != nil {
				label = fmt.Sprintf("tab %q %q", id, b.Text)
			}
			t.Logf("checked %s", label)
			report(label, pageRules(root, file, w, h))
			core.FireUnmount(root)
		}
	}
}
