package pages

import (
	"encoding/json"
	"os"
	"sync"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/databinding"
	"example.com/garnish/app/fixevidence"
	"example.com/garnish/app/models"
	"example.com/garnish/app/projectwidgets"
	"example.com/garnish/app/review"
	"example.com/garnish/app/server/gqlsource"
	"example.com/garnish/app/sourcetrip"
	"example.com/garnish/app/tickets"
	"example.com/garnish/app/views"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

func init() {
	cards.RegisterStagedNode(views.BeforeAfterType, stageBeforeAfter)
}

// pairReg is the registry staged pairs build against: glimmer builtins
// plus every project widget, the same pairing the roundtrip gate parses
// with. Built once — registration is process-wide.
var (
	pairRegOnce sync.Once
	pairReg     *catalog.Registry
)

func pairRegistry() *catalog.Registry {
	pairRegOnce.Do(func() {
		reg := catalog.New()
		projectwidgets.RegisterAll(reg)
		pairReg = reg
	})
	return pairReg
}

// stageBeforeAfter renders one ticket's before/after pair into host from
// the scope row: the component as it is beside the component with the
// ticket's proposed fix applied. The component always comes from the
// row's component column — the cross-kind contract every ticket file
// already binds. Display only — both sides are live widgets the reviewer
// can poke, neither edits.
func stageBeforeAfter(hostID, id string, row map[string]any) core.Widget {
	ticketID := databinding.AsString(gqlsource.RecordValue(row, "id"))
	if ticketID == "" {
		ticketID = id
	}
	if tickets.NormalizeKind(row) == "bugs" {
		state, stateID := beforeAfterRowState(row)
		data := beforeAfterRowData(row)
		if rec, ok := fixevidence.Decode(data); ok {
			block := NewFixEvidence(hostID + "-fix-evidence")
			block.SetRecord(rec, ticketID, state, stateID)
			return block
		}
		if state == "fix_proposed" || state == "applied" {
			patch := ""
			if raw, ok := data["patch"].(string); ok {
				patch = raw
			}
			block := NewFixEvidence(hostID + "-fix-evidence")
			block.SetEmptyForm(patch, ticketID, state, stateID)
			return block
		}
	}
	component := databinding.AsString(gqlsource.RecordValue(row, "component"))
	p := NewBeforeAfterPair(hostID + "-pair")
	note := p.Note()
	beforeLabel := p.BeforeLabel()
	before := p.Before()
	afterLabel := p.AfterLabel()
	after := p.After()
	afterNote := p.AfterNote()
	if component == "" {
		note.SetVisible(true)
		beforeLabel.SetVisible(false)
		before.SetVisible(false)
		return p
	}
	before.SetContent(stageBefore(p.ID()+"-before-content", component))
	// A label suggestion stages the same way: the component rebuilt with the
	// filer's guess applied, so the triager compares the input bare against
	// the input labeled instead of imagining the difference.
	if widgetID, label := suggestionOf(row); widgetID != "" && label != "" {
		if w := stageSuggestedLabel(p.ID()+"-after-content", component, widgetID, label); w != nil {
			afterLabel.SetText("After (suggested label)")
			afterLabel.SetVisible(true)
			after.SetVisible(true)
			after.SetContent(w)
			return p
		}
	}
	afterNote.SetVisible(true)
	return p
}

// stageBefore builds the before side: the component's declarative source
// off disk (always pre-fix — grafts live outside the tree), falling back
// to the catalog-default constructor where no declarative source exists.
func stageBefore(id, component string) core.Widget {
	if abs, ok := resolveComponentFile(component); ok {
		if src, err := os.ReadFile(abs); err == nil {
			if doc, drops, err := parseStaged(pairRegistry(), abs, src); err == nil && len(drops) == 0 {
				if w := cards.Materialize(pairRegistry(), doc); w != nil {
					return w
				}
			}
		}
	}
	if w, ok := constructDefault(id, component); ok {
		return w
	}
	return stagedNote(id+"-note", "No component — nothing to stage.")
}

// beforeAfterRowData reads the row's data side-channel as a map, accepting
// either a decoded object or its JSON string form. A missing or malformed
// value yields nil (evidence and patch both read as absent).
func beforeAfterRowData(row map[string]any) map[string]any {
	switch raw := gqlsource.RecordValue(row, "data").(type) {
	case map[string]any:
		return raw
	case string:
		if raw == "" {
			return nil
		}
		var data map[string]any
		if err := json.Unmarshal([]byte(raw), &data); err != nil {
			return nil
		}
		return data
	}
	return nil
}

// beforeAfterRowState reads the bug's normalized workflow state name and its
// state id (used to look up the human transitions out of that state).
func beforeAfterRowState(row map[string]any) (state, stateID string) {
	state = tickets.NormalizeState(row)
	stateID = databinding.AsString(gqlsource.RecordValue(row, "stateId"))
	if stateID == "" {
		stateID = databinding.AsString(gqlsource.RecordValue(row, "state.id"))
	}
	return state, stateID
}

// suggestionOf reads a label suggestion from the scope row: the widget id
// plus the filer's guessed label, both riding the data side-channel. Either
// missing means no after to stage — an unguessable input shows the before
// side with the usual note.
func suggestionOf(row map[string]any) (widget, label string) {
	var data map[string]any
	switch raw := gqlsource.RecordValue(row, "data").(type) {
	case map[string]any:
		data = raw
	case string:
		if raw == "" {
			return "", ""
		}
		if err := json.Unmarshal([]byte(raw), &data); err != nil {
			return "", ""
		}
	}
	if data == nil {
		return "", ""
	}
	return databinding.AsString(data["widget"]), databinding.AsString(data["suggested_label"])
}

// stageSuggestedLabel builds the after side for a label suggestion: the
// component rebuilt with the guessed label applied to the named widget.
// Same shape as a fix pair (whole component, prefixed ids, display only),
// but the "fix" is the filer's guess staged for comparison — confirming
// the ticket still goes through a human applying it in the designer. A nil
// return leaves the caller on the no-fix note.
func stageSuggestedLabel(id, component, widgetID, label string) core.Widget {
	abs, ok := resolveComponentFile(component)
	if !ok {
		return nil
	}
	return stageSuggestedLabelFromFile(id, abs, widgetID, label)
}

// stageSuggestedLabelFromFile is stageSuggestedLabel on an explicit file,
// so tests stage fixture trees instead of module checkouts.
func stageSuggestedLabelFromFile(id, abs, widgetID, label string) core.Widget {
	src, err := os.ReadFile(abs)
	if err != nil {
		return nil
	}
	doc, drops, err := parseStaged(pairRegistry(), abs, src)
	if err != nil || len(drops) > 0 {
		return nil
	}
	after := *doc
	after.Root.Type = "Container"
	after.Root.ID = id + "-after-root"
	prefixNodeIDs(&after.Root, "after/")
	w := cards.Materialize(pairRegistry(), &after)
	if w == nil {
		return nil
	}
	target := core.FindByID(w, "after/"+widgetID)
	if target == nil || !setWidgetLabel(target, label) {
		return nil
	}
	return w
}

// setWidgetLabel writes a suggested label onto a staged input. The four
// text-like inputs take it through SetLabel. A switch group has no label
// surface (renaming a member would corrupt the Off/On choice), a Slider
// has none either (its caption is tick marks), and anything else cannot
// show one — those fall back to the no-fix note, and the label still lands
// through the designer on Confirm.
func setWidgetLabel(w core.Widget, label string) bool {
	switch t := w.(type) {
	case *inputs.TextInput:
		t.SetLabel(label)
		return true
	case *inputs.ComboBox:
		t.SetLabel(label)
		return true
	case *inputs.NumberInput:
		t.SetLabel(label)
		return true
	case *inputs.ColorField:
		t.SetLabel(label)
		return true
	}
	return false
}

// prefixNodeIDs rewrites a parsed tree's ids in place so a staged copy
// never collides with the live tree it renders beside.
func prefixNodeIDs(n *models.NodeJSON, prefix string) {
	if n == nil {
		return
	}
	n.ID = prefix + n.ID
	for i := range n.Children {
		prefixNodeIDs(&n.Children[i], prefix)
	}
}

// constructDefault builds one catalog-default widget instance for a
// component without declarative source — the same fallback the live
// preview uses. A panicking constructor degrades to a failed build,
// never a dead panel.
func constructDefault(id, component string) (w core.Widget, ok bool) {
	defer func() {
		_ = recover()
	}()
	name, known := review.ComponentWidget(component)
	if !known {
		return nil, false
	}
	reg := pairRegistry()
	entry := reg.Get(name)
	if entry == nil {
		return nil, false
	}
	w = sourcetrip.Construct(entry.ConstructKey(), id, reg.DefaultProps(name))
	return w, w != nil
}

// stagedNote explains an unstageable side instead of leaving a blank.
func stagedNote(id, text string) *inputs.Label {
	return inputs.NewLabel(id, text)
}
