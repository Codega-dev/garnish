package cards

import (
	"slices"
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// bindFormIDs are the card's direct children in declaration order: the hint
// ahead of the four bind forms.
var bindFormIDs = []string{"ip-bind-hint", "ip-bind-text", "ip-bind-icon", "ip-bind-bool", "ip-bind-int"}

// bindControlIDs are the four bind forms, hint aside.
var bindControlIDs = []string{"ip-bind-text", "ip-bind-icon", "ip-bind-bool", "ip-bind-int"}

// TestInspectorBindPopoverDeclaresEveryControl: the card declares the hint and
// the four bind forms as direct children in order; each Show* offers exactly
// its own form and hides the other three; the hint follows its text; and
// ShowInt seeds the static number without publishing.
func TestInspectorBindPopoverDeclaresEveryControl(t *testing.T) {
	p := NewInspectorBindPopover()

	var ids []string
	for _, w := range p.Children() {
		ids = append(ids, w.ID())
	}
	if !slices.Equal(ids, bindFormIDs) {
		t.Fatalf("direct children = %v, want %v", ids, bindFormIDs)
	}

	forms := []struct {
		name string
		show func()
		want string
	}{
		{"ShowText", func() { p.ShowText("", "", false, []string{"name"}) }, "ip-bind-text"},
		{"ShowIcon", func() { p.ShowIcon("", "", false, []string{"name"}) }, "ip-bind-icon"},
		{"ShowBool", func() { p.ShowBool(false, []string{"enabled"}, "") }, "ip-bind-bool"},
		{"ShowInt", func() { p.ShowInt("", []string{"stage"}, "") }, "ip-bind-int"},
	}
	for _, f := range forms {
		f.show()
		for _, id := range bindControlIDs {
			w := core.FindByID(p, id)
			if w == nil {
				t.Fatalf("%s: the card holds no %q", f.name, id)
			}
			if got := w.Base().IsVisible(); got != (id == f.want) {
				t.Errorf("%s: %s visible = %v, want %v", f.name, id, got, id == f.want)
			}
		}
	}

	hint := core.FindByID(p, "ip-bind-hint")
	if hint == nil {
		t.Fatal("the card holds no ip-bind-hint")
	}
	if hint.Base().IsVisible() {
		t.Error("the hint must start hidden")
	}
	p.SetHint(`Bound to record column "name"`)
	if !hint.Base().IsVisible() {
		t.Error("SetHint with text must show the hint")
	}
	p.SetHint("")
	if hint.Base().IsVisible() {
		t.Error("SetHint with empty text must hide the hint")
	}

	// Seeding publishes nothing: subscribe first, then ShowInt a value.
	fresh := NewInspectorBindPopover()
	var edits []string
	fresh.SubscribeStaticInt(func(s string) { edits = append(edits, s) })
	fresh.ShowInt("3", []string{"stage"}, "")
	ti, _ := core.FindByID(fresh, "ip-bind-int-static").(*inputs.TextInput)
	if ti == nil {
		t.Fatal("the card holds no ip-bind-int-static")
	}
	if got := ti.Text(); got != "3" {
		t.Errorf("ShowInt seeded %q, want 3", got)
	}
	if len(edits) != 0 {
		t.Errorf("seeding published %v, want nothing", edits)
	}
}

// TestInspectorBindPopoverOptionsFollowHost: the bind combos rebuild their
// options from the host's set on every open — a bound display the set no
// longer holds rides at the end, unbound never does — and the icon form leads
// with "(none)", which commits "".
func TestInspectorBindPopoverOptionsFollowHost(t *testing.T) {
	p := NewInspectorBindPopover()
	cb, _ := core.FindByID(p, "ip-bind-text").(*inputs.ComboBox)
	if cb == nil {
		t.Fatal("the card holds no ip-bind-text")
	}

	p.ShowText("", "old", true, []string{"a", "b", "c"})
	if got := cb.Options(); !slices.Equal(got, []string{"a", "b", "c", "old"}) {
		t.Errorf("three host options: got %v, want [a b c old]", got)
	}
	p.ShowText("", "old", true, []string{"b"})
	if got := cb.Options(); !slices.Equal(got, []string{"b", "old"}) {
		t.Errorf("one host option: got %v, want [b old]", got)
	}
	p.ShowText("", "old", true, nil)
	if got := cb.Options(); !slices.Equal(got, []string{"old"}) {
		t.Errorf("no host options: got %v, want [old] — the host set is empty and the stale value rides", got)
	}
	p.ShowText("", "old", false, nil)
	if got := cb.Options(); len(got) != 0 {
		t.Errorf("unbound empty set: got %v, want none — the stale value never rides unbound", got)
	}

	p.ShowIcon("", "old", true, []string{"home", "star"})
	ic, _ := core.FindByID(p, "ip-bind-icon").(*inputs.ComboBox)
	if ic == nil {
		t.Fatal("the card holds no ip-bind-icon")
	}
	icons := iconNameOptions()
	want := append([]string{iconNone, "home", "star", "old"}, icons[1:]...)
	if got := ic.Options(); !slices.Equal(got, want) {
		t.Errorf("icon options = %v, want %v", got, want)
	}
	var commits []string
	p.SubscribeCommitted(func(s string) { commits = append(commits, s) })
	ic.Trigger().SetText(iconNone)
	ic.CommitPendingText()
	if len(commits) != 1 || commits[0] != "" {
		t.Errorf("selecting %q committed %v, want one \"\"", iconNone, commits)
	}
}

// TestInspectorBindPopoverCommits: the declared wires carry host values — a
// picked column commits it and dismisses the editor, while the static
// checkbox and the static number write their props without committing.
func TestInspectorBindPopoverCommits(t *testing.T) {
	t.Run("string", func(t *testing.T) {
		in := NewInspector()
		in.SetSelection(accordionNode())
		var commits [][3]string
		bindTestHost(in, nil, &commits)
		in.OnPropertyAction(inputs.PropertyActionEvent{Key: "f:Title", Action: inspectorBindAction, Anchor: laidOutAnchor()})
		if in.bindPopover == nil {
			t.Fatal("the bind action opened no editor")
		}
		cb, _ := core.FindByID(in.bindPopover, "ip-bind-text").(*inputs.ComboBox)
		if cb == nil {
			t.Fatal("the editor holds no ip-bind-text")
		}
		cb.Trigger().SetText("title")
		cb.CommitPendingText()
		if len(commits) != 1 || commits[0] != [3]string{"acc1", "Title", "title"} {
			t.Fatalf("picking title committed %v, want one (acc1, Title, title)", commits)
		}
		if in.bindPopover != nil {
			t.Error("a commit must dismiss the editor")
		}
	})

	t.Run("bool", func(t *testing.T) {
		in := NewInspector()
		in.SetSelection(&models.NodeJSON{Type: "Checkbox", ID: "cb1", Props: map[string]interface{}{}})
		var commits [][3]string
		checkboxCheckedTestHost(in, nil, &commits)
		in.OnPropertyAction(inputs.PropertyActionEvent{Key: "f:Checked", Action: inspectorBindAction, Anchor: laidOutAnchor()})
		if in.bindPopover == nil {
			t.Fatal("the bind action opened no editor")
		}
		box, _ := core.FindByID(in.bindPopover, "ip-bind-bool-static").(*inputs.Checkbox)
		if box == nil {
			t.Fatal("the editor holds no ip-bind-bool-static")
		}
		body := core.FindByID(in.bindPopover, "ip-bind-pop-body")
		if body == nil {
			t.Fatal("the editor holds no body")
		}
		body.Measure(render.Constraints{MaxW: 400, MaxH: 300})
		body.Layout(render.Rect{W: 400, H: 300})
		r, ok := box.OptionRect(0)
		if !ok || r.W <= 0 || r.H <= 0 {
			t.Fatalf("the static checkbox has no laid-out option rect (%v, %v)", r, ok)
		}
		box.OnMouseDown(&core.MouseEvent{Button: core.MouseButtonLeft, Pos: render.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}})
		if got := in.node.Props["Checked"]; got != true {
			t.Errorf("checking wrote Props[Checked] = %v (%T), want true", got, got)
		}
		if len(commits) != 0 {
			t.Errorf("a static check committed %v, want none", commits)
		}
		if in.bindPopover == nil {
			t.Error("a static write must keep the editor open for the column pick")
		}
	})

	t.Run("int", func(t *testing.T) {
		in := NewInspector()
		in.SetSelection(&models.NodeJSON{Type: "Stepper", ID: "step1", Props: map[string]interface{}{}})
		var commits [][3]string
		intFieldTestHost(in, &commits)
		in.OnPropertyAction(inputs.PropertyActionEvent{Key: "f:CompletedThrough", Action: inspectorBindAction, Anchor: laidOutAnchor()})
		if in.bindPopover == nil {
			t.Fatal("the bind action opened no editor")
		}
		ti, _ := core.FindByID(in.bindPopover, "ip-bind-int-static").(*inputs.TextInput)
		pick, _ := core.FindByID(in.bindPopover, "ip-bind-int-pick").(*inputs.ComboBox)
		if ti == nil || pick == nil {
			t.Fatal("the editor holds no int form")
		}
		ti.SetText("2")
		if got := in.node.Props["CompletedThrough"]; got != 2 {
			t.Errorf("typing 2 wrote Props[CompletedThrough] = %v (%T), want int 2", got, got)
		}
		if len(commits) != 0 {
			t.Errorf("static typing committed %v, want none", commits)
		}
		pick.Trigger().SetText("stage")
		pick.CommitPendingText()
		if len(commits) != 1 || commits[0] != [3]string{"step1", "CompletedThrough", "stage"} {
			t.Fatalf("picking stage committed %v, want one (step1, CompletedThrough, stage)", commits)
		}
		if in.bindPopover != nil {
			t.Error("a commit must dismiss the editor")
		}
	})
}
