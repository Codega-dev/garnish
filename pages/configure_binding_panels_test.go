package pages

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestBindStepPanelsAreDeclared pins the owner rule across the binding
// dialog's nine step pages: each declares its <P>Panel as first child holding
// exactly one body, and the rail swaps bodies through mountBody without ever
// touching a child list.
func TestBindStepPanelsAreDeclared(t *testing.T) {
	ct := NewConfigureBinding()

	specs := []struct {
		step        BindStep
		page, panel string
		empty       string
	}{
		{BindStep{Name: StepSource}, "SourceStep", "SourceStepPanel", "SourceStepPanelEmpty"},
		{BindStep{Name: StepFilter}, "FilterStep", "FilterStepPanel", "FilterStepPanelEmpty"},
		{BindStep{Name: StepBind}, "ColumnsStep", "ColumnsStepPanel", "ColumnsStepPanelEmpty"},
		{BindStep{Name: StepActions}, "BehaviorStep", "BehaviorStepPanel", "BehaviorStepPanelEmpty"},
		{BindStep{Name: StepSections}, "SectionsStep", "SectionsStepPanel", "SectionsStepPanelEmpty"},
		{BindStep{Name: StepContent}, "ContentStep", "ContentStepPanel", "ContentStepPanelEmpty"},
		{BindStep{Name: StepSteps}, "StepsStep", "StepsStepPanel", "StepsStepPanelEmpty"},
		{BindStep{Name: StepFields}, "FieldsStep", "FieldsStepPanel", "FieldsStepPanelEmpty"},
		{BindStep{Name: StepPages}, "PagesStep", "PagesStepPanel", "PagesStepPanelEmpty"},
	}
	panels := map[string]*inputs.Container{}
	for _, s := range specs {
		page := ct.stepPage(s.step.Name)
		if page == nil {
			t.Fatalf("%s: the step page is missing", s.page)
		}
		panel, _ := core.FindByID(page, s.panel).(*inputs.Container)
		if panel == nil {
			t.Fatalf("%s: the panel is missing", s.panel)
		}
		panels[s.panel] = panel
		if kids := page.Children(); len(kids) == 0 || kids[0] != core.Widget(panel) {
			t.Errorf("%s: the panel must be the page's first child", s.page)
		}
		switch s.step.Name {
		case StepSource, StepFilter:
			// mountSharedPanels mounts the shared body ahead of the panel at
			// construction, so a fresh dialog holds the body, not the empty
			// state.
			body := ct.bindPanelFor(s.step, TargetRows)
			if body == nil {
				t.Fatalf("%s: bindPanelFor returned nil", s.panel)
			}
			if kids := panel.Children(); len(kids) != 1 || kids[0] != body {
				t.Errorf("%s: a fresh dialog must hold the shared %s body", s.panel, s.step.Name)
			}
		default:
			empty, _ := core.FindByID(page, s.empty).(*inputs.EmptyState)
			if empty == nil {
				t.Fatalf("%s: the empty state is missing", s.empty)
			}
			if kids := panel.Children(); len(kids) != 1 || kids[0] != core.Widget(empty) {
				t.Errorf("%s: a fresh dialog must hold exactly its %s", s.panel, s.empty)
			}
		}
	}

	ct.SetTarget(TargetRows)
	doc := tableBindingDoc()
	committed := 0
	ct.Configure("grid", testBindingContext(doc, "grid", bindRows, &committed))
	body := ct.bindPanelFor(BindStep{Name: StepSource}, TargetRows)
	if kids := panels["SourceStepPanel"].Children(); len(kids) != 1 || kids[0] != body {
		t.Error("SourceStepPanel: its only child must be the rows Source panel")
	}

	ct.SetTarget(TargetToolbar)
	sections := ct.bindPanelFor(BindStep{Name: StepSections}, TargetToolbar)
	if sections == nil {
		t.Fatal("bindPanelFor(StepSections, TargetToolbar) = nil")
	}
	if kids := panels["SectionsStepPanel"].Children(); len(kids) != 1 || kids[0] != sections {
		t.Error("SectionsStepPanel: the toolbar rail must mount its sections body")
	}
	if kids := panels["SourceStepPanel"].Children(); len(kids) != 1 {
		t.Errorf("SourceStepPanel: the toolbar rail must not touch it, got %d children", len(kids))
	}

	ct.SetTarget(TargetRows)
	for _, s := range specs {
		if kids := panels[s.panel].Children(); len(kids) != 1 {
			t.Errorf("%s: switching back to rows must leave exactly one child, got %d", s.panel, len(kids))
		}
	}
}
