package pages

import (
	"context"
	"encoding/json"
	"log"
	"os"
	"sync"

	"example.com/garnish/app/bugfeed"
	"example.com/garnish/app/catalog"
	"example.com/garnish/app/databinding"
	"example.com/garnish/app/fixevidence"
	"example.com/garnish/app/fixset"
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

// fixCache remembers each ticket's proposed fix across selections of one
// run: fixes keyed by ticket id, ids with a fetch in flight (never
// fetched twice at once), and ids already sent back for changes (the
// status write fires once per ticket per run, never per poll).
var fixCache = struct {
	sync.Mutex
	fixes     map[string]fixset.Fix
	pending   map[string]bool
	requested map[string]bool
}{fixes: map[string]fixset.Fix{}, pending: map[string]bool{}, requested: map[string]bool{}}

// maybeFetchFix starts one background fetch of the ticket's proposed fix.
// Only bugs rows link fixes today (bugfeed serves them); anything else
// renders its before side with a note. Cached and in-flight ids never
// refetch — a selection costs at most the same class of query the typed
// fetch already spends. On arrival the showing selection re-drives when
// it is still current, so the pair lands without another click.
func (page *ticketDetail) maybeFetchFix(id, kind string) {
	if id == "" || kind != "bugs" {
		return
	}
	fixCache.Lock()
	if _, ok := fixCache.fixes[id]; ok {
		fixCache.Unlock()
		return
	}
	if fixCache.pending[id] {
		fixCache.Unlock()
		return
	}
	fixCache.pending[id] = true
	fixCache.Unlock()
	go func() {
		fix, ok, err := bugfeed.FixFor(context.Background(), bugfeed.FromAppSettings(), id)
		fixCache.Lock()
		delete(fixCache.pending, id)
		if err == nil && ok {
			fixCache.fixes[id] = fix
		}
		fixCache.Unlock()
		if err != nil {
			log.Printf("tickets: fix fetch for %s failed: %v", id, err)
			return
		}
		if !ok {
			return
		}
		page.enqueue(func() {
			if page.currentID == id {
				page.selectTicket(id)
			}
		})
	}()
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
	dropsNote := p.DropsNote()
	if component == "" {
		note.SetVisible(true)
		beforeLabel.SetVisible(false)
		before.SetVisible(false)
		return p
	}
	before.SetContent(stageBefore(p.ID()+"-before-content", component))
	fixCache.Lock()
	fix, ok := fixCache.fixes[ticketID]
	fixCache.Unlock()
	if !ok || ticketID == "" {
		// No fetched fix — but a label suggestion stages the same way:
		// the component rebuilt with the filer's guess applied, so the
		// triager compares the input bare against the input labeled
		// instead of imagining the difference.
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
	w, drops := stageAfter(p.ID()+"-after-content", component, fix)
	afterLabel.SetVisible(true)
	after.SetVisible(true)
	after.SetContent(w)
	if len(drops) > 0 {
		dropsNote.SetText("The fix changes code outside the declarative layout (" + dropReport(drops) + ") — sent back for changes.")
		dropsNote.SetVisible(true)
		if shouldRequestChanges(row, ticketID) {
			requestChangesAsync(ticketID)
		}
	}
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

// stageAfter builds the after side: the before source with the fix files
// overlaid. It returns the drops the overlay parse skipped — non-empty
// means the fix smuggled code past the declarative subset and must never
// stage silently. A fix that names no file of this component is an
// ordinary miss, not drops.
func stageAfter(id, component string, fix fixset.Fix) (core.Widget, []sourcetrip.Drop) {
	abs, ok := resolveComponentFile(component)
	if !ok {
		return stagedNote(id+"-note", "No declarative source — the fix needs a build to compare."), nil
	}
	afterSrc, matched := overlayFix(abs, fix)
	if !matched {
		return stagedNote(id+"-note", "The fix touches no file of this component."), nil
	}
	doc, drops, err := parseStaged(pairRegistry(), abs, afterSrc)
	if err != nil {
		return stagedNote(id+"-note", "The fix did not parse."), nil
	}
	if len(drops) > 0 {
		return stagedNote(id+"-note", "The fix changes code outside the declarative layout."), drops
	}
	// The overlaid tree must render as parsed, not as constructed: a
	// project widget's constructor would rebuild the pre-fix children
	// and drop the overlay, so the after root mounts as a plain
	// container with prefixed ids instead. The prefix is constant: the
	// root id already scopes the tree to its host.
	after := *doc
	after.Root.Type = "Container"
	after.Root.ID = id + "-after-root"
	prefixNodeIDs(&after.Root, "after/")
	if w := cards.Materialize(pairRegistry(), &after); w != nil {
		return w, nil
	}
	return stagedNote(id+"-note", "The fix did not build a preview."), nil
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

// shouldRequestChanges reports whether a drops-gated fix sends its ticket
// back: a ticket id to write, a state other than the target (no write
// for a ticket already sent back), and no earlier request this run.
func shouldRequestChanges(row map[string]any, ticketID string) bool {
	if ticketID == "" {
		return false
	}
	if tickets.NormalizeState(row) == "changes_requested" {
		return false
	}
	fixCache.Lock()
	defer fixCache.Unlock()
	return !fixCache.requested[ticketID]
}

// requestChangesAsync records the parser's verdict against the store: the
// fix is uninterpretable, so the ticket goes back with its finding still
// open. It marks the ticket first, so the write fires once per run even
// if the store is unreachable. Failures log — the slot already shows why.
func requestChangesAsync(ticketID string) {
	fixCache.Lock()
	if fixCache.requested[ticketID] {
		fixCache.Unlock()
		return
	}
	fixCache.requested[ticketID] = true
	fixCache.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), bugfeed.Timeout)
		defer cancel()
		if err := bugfeed.FromAppSettings().Decide(ctx, ticketID, false); err != nil {
			log.Printf("tickets: requesting changes on %s failed: %v", ticketID, err)
		}
	}()
}

// stagedNote explains an unstageable side instead of leaving a blank.
func stagedNote(id, text string) *inputs.Label {
	return inputs.NewLabel(id, text)
}
