package pages

import (
	"testing"

	"example.com/garnish/app/catalog"
	glimcat "github.com/ricochet2200/glimmer/catalog"
)

// No target may show a Preview step: the canvas draws Preview() and sample
// snapshots were cut. A step that regresses back in fails here first.
func TestBindSteps_NoPreviewAnywhere(t *testing.T) {
	t.Parallel() // reads the immutable step table; no shared state
	for _, target := range AllBindTargets() {
		for _, s := range BindSteps(target) {
			if s.Name == "Preview" {
				t.Fatalf("target %d lists a Preview step", target)
			}
		}
	}
}

// The hardcoded actions ruling: an Actions step exists exactly where
// row-level behaviour is authored (row clicks and action columns, stamped
// template signals, board moves, button-rail actions, notice actions).
// Choices, plotted points, aggregates, field lists, headers and record
// scopes wire elsewhere (Connect tab) or not at all.
func TestNeedsActions_Matrix(t *testing.T) {
	t.Parallel() // pure lookup over the immutable step table
	with := map[BindTarget]bool{
		TargetRows:          true,
		TargetOptions:       false,
		TargetValue:         false,
		TargetContainer:     true,
		TargetBoard:         true,
		TargetGraph:         false,
		TargetDiagram:       false,
		TargetChart:         false,
		TargetTabs:          false,
		TargetStepper:       false,
		TargetCondition:     false,
		TargetButtonGroup:   true,
		TargetToolbar:       true,
		TargetNotifications: true,
	}
	for target, want := range with {
		if got := NeedsActions(target); got != want {
			t.Fatalf("NeedsActions(%d) = %v, want %v", target, got, want)
		}
	}
}

// Pages comes last, and only for the tab target (per-tab sub-bindings).
func TestBindSteps_PagesLastAndScoped(t *testing.T) {
	t.Parallel() // reads the immutable step table; no shared state
	for _, target := range AllBindTargets() {
		steps := BindSteps(target)
		for i, s := range steps {
			if s.Name == StepPages && i != len(steps)-1 {
				t.Fatalf("target %d has Pages at %d of %d — Pages is last", target, i, len(steps))
			}
		}
	}
	steps := BindSteps(TargetTabs)
	if len(steps) == 0 || steps[len(steps)-1].Name != StepPages {
		t.Fatal("tab target must end in Pages")
	}
}

// Bind subtitles carry the old wizard names so nobody loses bearings;
// stepper (Steps) and condition (Fields) keep their own names because they
// never bind rows at all.
func TestBindSteps_OneBindPerTarget(t *testing.T) {
	t.Parallel() // reads the immutable step table; no shared state
	bound := map[BindTarget]bool{
		TargetRows:          true,
		TargetOptions:       true,
		TargetContainer:     true,
		TargetBoard:         true,
		TargetGraph:         true,
		TargetDiagram:       true,
		TargetChart:         true,
		TargetButtonGroup:   true,
		TargetNotifications: true,
		TargetTimeline:      true,
	}
	for _, target := range AllBindTargets() {
		n := 0
		for _, s := range BindSteps(target) {
			if s.Name == StepBind {
				n++
				if s.Subtitle == "" {
					t.Fatalf("target %d has a Bind step with no subtitle", target)
				}
			}
		}
		want := 0
		if bound[target] {
			want = 1
		}
		if n != want {
			t.Fatalf("target %d has %d Bind steps, want %d", target, n, want)
		}
	}
}

// The rail vocabulary is closed: every step name is a declared constant.
func TestBindSteps_ClosedVocabulary(t *testing.T) {
	t.Parallel() // reads the immutable step table; no shared state
	open := map[string]bool{
		StepSource: true, StepFilter: true, StepBind: true,
		StepActions: true, StepPages: true, StepSteps: true,
		StepFields: true, StepSections: true, StepContent: true,
	}
	for _, target := range AllBindTargets() {
		for _, s := range BindSteps(target) {
			if !open[s.Name] {
				t.Fatalf("target %d uses step name %q outside the vocabulary", target, s.Name)
			}
		}
	}
}

// The routing table agrees with the catalog declarations: each DataShape
// and widget-key flow resolves to its owning target.
func TestBindTargetFor_Routing(t *testing.T) {
	t.Parallel() // bindTargetFor + bindKindFor are pure routing switches
	for _, c := range []struct {
		entry *catalog.Entry
		node  string
		want  BindTarget
	}{
		{&catalog.Entry{DataShape: glimcat.DataShapeSeries}, "Chart", TargetChart},
		{&catalog.Entry{DataShape: glimcat.DataShapeBoard}, "Kanban", TargetBoard},
		{&catalog.Entry{DataShape: glimcat.DataShapeDiagram}, "Diagram", TargetDiagram},
		{&catalog.Entry{DataShape: glimcat.DataShapeSchema}, "Condition", TargetCondition},
		{&catalog.Entry{DataShape: glimcat.DataShapeOptions}, "ComboBox", TargetOptions},
		{&catalog.Entry{DataShape: glimcat.DataShapeValue}, "Label", TargetValue},
		{&catalog.Entry{DataShape: glimcat.DataShapeNotifications}, "NotificationList", TargetNotifications},
		{&catalog.Entry{Type: "Container", Qualifier: "inputs"}, "Container", TargetContainer},
		{&catalog.Entry{Type: "Stepper", Qualifier: "inputs"}, "Stepper", TargetStepper},
		{&catalog.Entry{Type: "Graph", Qualifier: "graphs"}, "Graph", TargetGraph},
		{&catalog.Entry{Type: "ButtonGroup", Qualifier: "inputs"}, "ButtonGroup", TargetButtonGroup},
		{&catalog.Entry{Type: "Toolbar", Qualifier: "inputs"}, "Toolbar", TargetToolbar},
		{&catalog.Entry{Type: "Timeline", Qualifier: "inputs"}, "Timeline", TargetTimeline},
		{nil, "Tree", TargetRows},
		{nil, "Table", TargetRows},
	} {
		if got := bindTargetFor(c.entry, c.node); got != c.want {
			t.Errorf("route(%v, %q) = %d, want %d", c.entry, c.node, got, c.want)
		}
	}
}

// TestBindTargetFor_Timeline routes the event feed and pins its rail: the
// Timeline entry carries no DataShape, so the registry key resolves it, and
// the feed's rail is Source · Filter · Bind — table-only, no Actions step.
func TestBindTargetFor_Timeline(t *testing.T) {
	t.Parallel()
	entry := &catalog.Entry{Type: "Timeline", Qualifier: "inputs"}
	if got := bindTargetFor(entry, "Timeline"); got != TargetTimeline {
		t.Fatalf("route(Timeline) = %d, want TargetTimeline", got)
	}
	steps := BindSteps(TargetTimeline)
	want := []BindStep{
		{Name: StepSource, Subtitle: "Omni table"},
		{Name: StepFilter, Subtitle: "Conditions"},
		{Name: StepBind, Subtitle: "Event fields"},
	}
	if len(steps) != len(want) {
		t.Fatalf("Timeline rail has %d steps, want %d: %+v", len(steps), len(want), steps)
	}
	for i, w := range want {
		if steps[i] != w {
			t.Errorf("Timeline step %d = %+v, want %+v", i, steps[i], w)
		}
	}
	if NeedsActions(TargetTimeline) {
		t.Error("Timeline must not carry an Actions step — an event is not acted on")
	}
	modes := SourceModesFor(TargetTimeline)
	if !modes.Table || modes.Function || modes.Notifications || modes.Workflow {
		t.Errorf("Timeline source modes = %+v, want a table-only origin", modes)
	}
}

// TestBindPanelFor_Matrix walks AllBindTargets() × BindSteps(target): every
// (step, target) pair of a target the one dialog serves resolves to a panel —
// an unresolved pair would be a step the rail promises and cannot fill. The
// targets it does not serve yet keep their own wizards (Plan 9 folds them in),
// so their pairs are not asked of the registry.
func TestBindPanelFor_Matrix(t *testing.T) {
	ct := NewConfigureData()
	served := 0
	for _, target := range AllBindTargets() {
		if !shellServes(target) {
			continue
		}
		served++
		for _, step := range BindSteps(target) {
			if ct.bindPanelFor(step, target) == nil {
				t.Errorf("target %d step %s (%s) resolves to no panel", target, step.Name, step.Subtitle)
			}
		}
	}
	for _, target := range []BindTarget{TargetRows, TargetOptions, TargetValue} {
		if !shellServes(target) {
			t.Errorf("target %d must be served by the one dialog", target)
		}
	}
	if served == 0 {
		t.Fatal("the matrix walked no served target — the test would pass vacuously")
	}
	// A step outside the vocabulary never resolves: the registry is a closed
	// switch, not a lookup that invents pages.
	if ct.bindPanelFor(BindStep{Name: "Preview"}, TargetRows) != nil {
		t.Error("an unknown step resolved to a panel")
	}
}
