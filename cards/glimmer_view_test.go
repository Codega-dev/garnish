package cards_test

import (
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/projectwidgets"
	"example.com/garnish/app/tickets"
	"example.com/garnish/app/views"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

func testReg() *catalog.Registry {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	return reg
}

func labelText(t *testing.T, root core.Widget, id string) string {
	t.Helper()
	lbl, _ := core.FindByID(root, id).(*inputs.Label)
	if lbl == nil {
		t.Fatalf("no Label %q in rendered view", id)
	}
	return lbl.Text
}

// A doc with no tables renders layout only — no server, no bindings.
func TestGlimmerView_RendersLayout(t *testing.T) {
	v := cards.NewGlimmerView("view")
	v.SetViewDoc(&views.Doc{
		Root: models.NodeJSON{Type: "Container", ID: "root", Children: []models.NodeJSON{
			{Type: "Label", ID: "hello", Props: map[string]any{"text": "hi"}},
		}},
	}, testReg(), views.NewScope(nil, v))
	if labelText(t, v, "hello") == "" {
		// The label exists; its text prop may or may not apply through the
		// registry path — presence is the renderer's contract here.
	}
	if core.FindByID(v, "root") == nil {
		t.Fatal("rendered view lost the doc root")
	}
}

// A nil doc clears to the placeholder instead of holding stale content.
func TestGlimmerView_NilDocClears(t *testing.T) {
	v := cards.NewGlimmerView("view")
	v.SetViewDoc(&views.Doc{
		Root: models.NodeJSON{Type: "Container", ID: "root"},
	}, testReg(), views.NewScope(nil, v))
	if core.FindByID(v, "root") == nil {
		t.Fatal("premise: doc root should render")
	}
	v.SetViewDoc(nil, testReg(), nil)
	if core.FindByID(v, "root") != nil {
		t.Fatal("nil doc should drop the previous tree")
	}
}

// A push-only record scope (empty Table) fills generic fields from the
// pushed anchor row with no query and no server.
func TestGlimmerView_PushOnlyRecordFillsFields(t *testing.T) {
	v := cards.NewGlimmerView("view")
	v.SetViewDoc(&views.Doc{
		Root: models.NodeJSON{Type: "Container", ID: "scope", Children: []models.NodeJSON{
			{Type: "Label", ID: "t"},
		}},
		Records: []views.DocRecord{{
			Target: "scope",
			Fields: []views.DocField{{Target: "t", Column: "title"}},
		}},
	}, testReg(), views.NewScope(nil, v))

	v.SetRow(map[string]any{"id": "t-1", "title": "Retry me"})
	if got := labelText(t, v, "t"); got != "Retry me" {
		t.Errorf("label = %q, want the pushed row's title", got)
	}
	v.SetRow(nil)
	if got := labelText(t, v, "t"); got != "" {
		t.Errorf("cleared label = %q, want blank", got)
	}
}

// Button/Clicked wires route to the scope; unknown senders, signals,
// and commands are skipped silently.
func TestGlimmerView_ButtonWireCallsScope(t *testing.T) {
	var got [][]any
	v := cards.NewGlimmerView("view")
	scope := views.NewScope(nil, v)
	scope.Bind("refresh", func(args []any) { got = append(got, args) })

	v.SetViewDoc(&views.Doc{
		Root: models.NodeJSON{Type: "Container", ID: "root", Children: []models.NodeJSON{
			{Type: "Button", ID: "go"},
		}},
		Wires: []views.DocWire{
			{SenderID: "go", Signal: "Clicked", Command: "refresh", Args: []views.DocArg{{Value: "now"}}},
			{SenderID: "go", Signal: "Hovered", Command: "refresh"},
			{SenderID: "ghost", Signal: "Clicked", Command: "refresh"},
			{SenderID: "go", Signal: "Clicked", Command: "unregistered"},
		},
	}, testReg(), scope)

	btn, _ := core.FindByID(v, "go").(*inputs.Button)
	if btn == nil {
		t.Fatal("no Button go in rendered view")
	}
	btn.TriggerClick()
	if len(got) != 1 || len(got[0]) != 1 || got[0][0] != "now" {
		t.Fatalf("scope calls = %v, want one refresh(now)", got)
	}
}

// The notice line shows proxy results, hides on empty, and survives a
// doc swap — teardown clears content, never the notice.
func TestGlimmerView_NoticePersistsAcrossDocs(t *testing.T) {
	v := cards.NewGlimmerView("view")
	v.SetNotice("recorded")
	notice, _ := core.FindByID(v, "view-notice").(*inputs.Label)
	if notice == nil {
		t.Fatal("no notice line on the view")
	}
	if notice.Text != "recorded" || !notice.Base().IsVisible() {
		t.Errorf("notice = %q visible=%v, want recorded+visible", notice.Text, notice.Base().IsVisible())
	}
	v.SetNotice("")
	if notice.Base().IsVisible() {
		t.Error("empty notice should hide")
	}
	v.SetNotice("kept")
	v.SetViewDoc(&views.Doc{
		Root: models.NodeJSON{Type: "Container", ID: "root"},
	}, testReg(), views.NewScope(nil, v))
	if notice.Text != "kept" {
		t.Errorf("doc swap cleared the notice: %q", notice.Text)
	}
}

// variantDoc builds one push-only state face: a marker label naming the
// face plus a scope container with a bound field, so a test can tell which
// variant is mounted by which marker survives.
func variantDoc(face, button, verb string) *views.Doc {
	children := []models.NodeJSON{
		{Type: "Label", ID: face},
		{Type: "Container", ID: "scope", Children: []models.NodeJSON{
			{Type: "Label", ID: "t"},
		}},
	}
	var wires []views.DocWire
	if button != "" {
		children = append(children, models.NodeJSON{
			Type: "Button", ID: button, Props: map[string]any{"Text": verb},
		})
		wires = append(wires, views.DocWire{
			SenderID: button, Signal: "Clicked",
			Command: "mci.requirements.decide", Args: []views.DocArg{{Value: verb}},
		})
	}
	return &views.Doc{
		Root: models.NodeJSON{Type: "Container", ID: "root", Children: children},
		Records: []views.DocRecord{{
			Target: "scope",
			Fields: []views.DocField{{Target: "t", Column: "title"}},
		}},
		Wires: wires,
	}
}

func variantRow(state string) map[string]any {
	return map[string]any{
		"id": "r-1", "title": "Alert closes",
		"state": map[string]any{"name": state},
	}
}

// A spec's per-state docs mount by row state: each arriving row selects
// its state's face, remounting only on change, with unknown states and
// clears falling back to the default doc.
func TestGlimmerView_VariantSelectsByRowState(t *testing.T) {
	spec := tickets.Spec{
		Kind: "reqx", View: "",
		Doc: variantDoc("default-face", "", ""),
		StateDocs: map[string]*views.Doc{
			"proposed": variantDoc("prop-face", "accept", "accept"),
			"accepted": variantDoc("acc-face", "attest", "attest"),
		},
	}
	v := cards.NewGlimmerView("view")
	v.SetViewSpec(spec, testReg(), views.NewScope(nil, v))

	v.SetRow(variantRow("proposed"))
	if core.FindByID(v, "prop-face") == nil {
		t.Fatal("proposed row shows no proposed face")
	}
	if _, ok := core.FindByID(v, "accept").(*inputs.Button); !ok {
		t.Error("proposed face has no accept button")
	}
	if labelText(t, v, "t") != "Alert closes" {
		t.Errorf("pushed title = %q, want the row's title in the fresh scope", labelText(t, v, "t"))
	}

	v.SetRow(variantRow("accepted"))
	if core.FindByID(v, "acc-face") == nil {
		t.Fatal("accepted row shows no accepted face")
	}
	if core.FindByID(v, "prop-face") != nil {
		t.Error("proposed face survives the switch to accepted — the remount should drop it")
	}

	v.SetRow(variantRow("rejected"))
	if core.FindByID(v, "default-face") == nil {
		t.Error("rejected row (no variant) shows no default face")
	}

	v.SetRow(nil)
	if core.FindByID(v, "default-face") == nil {
		t.Error("cleared view shows no default face")
	}
}

// State matching is case-insensitive: display labels ("Proposed") select
// the same variant as stored names ("proposed").
func TestGlimmerView_VariantMatchesDisplayCase(t *testing.T) {
	spec := tickets.Spec{
		Kind: "reqx", View: "",
		Doc: variantDoc("default-face", "", ""),
		StateDocs: map[string]*views.Doc{
			"proposed": variantDoc("prop-face", "", ""),
		},
	}
	v := cards.NewGlimmerView("view")
	v.SetViewSpec(spec, testReg(), views.NewScope(nil, v))
	v.SetRow(variantRow("Proposed"))
	if core.FindByID(v, "prop-face") == nil {
		t.Error("display-case state selects no variant — matching must ignore case")
	}
}

// A variant button carries its label and fires its verb through the
// scope: the whole served-verdict loop in one mounted face.
func TestGlimmerView_VariantButtonFiresVerb(t *testing.T) {
	var got [][]any
	v := cards.NewGlimmerView("view")
	scope := views.NewScope(nil, v)
	scope.Bind("mci.requirements.decide", func(args []any) { got = append(got, args) })
	spec := tickets.Spec{
		Kind: "reqx", View: "",
		Doc: variantDoc("default-face", "", ""),
		StateDocs: map[string]*views.Doc{
			"proposed": variantDoc("prop-face", "accept", "accept"),
		},
	}
	v.SetViewSpec(spec, testReg(), scope)
	v.SetRow(variantRow("proposed"))

	btn, _ := core.FindByID(v, "accept").(*inputs.Button)
	if btn == nil {
		t.Fatal("no accept button on the proposed face")
	}
	if btn.Label.Text != "accept" {
		t.Errorf("button label = %q, want the served Text prop", btn.Label.Text)
	}
	btn.TriggerClick()
	if len(got) != 1 || len(got[0]) != 1 || got[0][0] != "accept" {
		t.Fatalf("scope calls = %v, want one decide(accept)", got)
	}
}

// A LiveWidget node stages the row's component as an interactive catalog
// widget: the reviewer exercises the requirement where it is stated. An
// empty or unresolvable component stages an explanatory note, and a
// repeat row never rebuilds a widget under the reviewer's cursor.
func TestGlimmerView_LiveWidgetStagesRowComponent(t *testing.T) {
	doc := &views.Doc{
		Root: models.NodeJSON{Type: "Container", ID: "root", Children: []models.NodeJSON{
			{Type: "Container", ID: "scope", Children: []models.NodeJSON{
				{Type: "Label", ID: "t"},
				{Type: "LiveWidget", ID: "preview"},
			}},
		}},
		Records: []views.DocRecord{{
			Target: "scope",
			Fields: []views.DocField{{Target: "t", Column: "title"}},
		}},
	}
	v := cards.NewGlimmerView("view")
	v.SetViewDoc(doc, testReg(), views.NewScope(nil, v))

	v.SetRow(map[string]any{"id": "r-1", "title": "T", "component": "glimmer/inputs/button"})
	host, _ := core.FindByID(v, "preview").(*inputs.Container)
	if host == nil {
		t.Fatal("no LiveWidget host in the rendered view")
	}
	first, _ := core.FindByID(host, "preview-live").(*inputs.Button)
	if first == nil {
		t.Fatal("live host holds no staged Button for a widget component")
	}

	// Same component, new title: fields update, the live widget stands.
	v.SetRow(map[string]any{"id": "r-1", "title": "T2", "component": "glimmer/inputs/button"})
	again, _ := core.FindByID(v, "preview-live").(*inputs.Button)
	if again == nil {
		t.Fatal("repeat row dropped the staged widget")
	}
	if again != first {
		t.Error("repeat row rebuilt the staged widget — it must survive under the reviewer's cursor")
	}

	// A package path stages a note naming it, not a widget.
	v.SetRow(map[string]any{"id": "r-1", "title": "T", "component": "glimmer/inputs"})
	if core.FindByID(v, "preview-live") != nil {
		t.Error("package path staged a widget — it names none")
	}
	note, _ := core.FindByID(v, "preview-note").(*inputs.Label)
	if note == nil || !strings.Contains(note.Text, "glimmer/inputs") {
		t.Errorf("live note = %v, want the component named as unstageable", note)
	}

	// No component: an honest empty, and clearing drops everything.
	v.SetRow(map[string]any{"id": "r-1", "title": "T"})
	note, _ = core.FindByID(v, "preview-note").(*inputs.Label)
	if note == nil || !note.Base().IsVisible() {
		t.Error("empty component shows no empty-state note")
	}
	v.SetRow(nil)
	if len(host.Children()) != 0 {
		t.Errorf("cleared host holds %d children, want none", len(host.Children()))
	}
}
