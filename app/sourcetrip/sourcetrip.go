// Package sourcetrip is the canvas ↔ .glimmer.go round-trip: it
// instantiates a live glimmer widget from a node's props (Construct),
// emits the Go source that reproduces a node (Emit), and parses such Go
// back into props (Parse). All three are generic — driven by the
// widgetschema registry — so adding a glimmer widget needs no code here;
// the registry (and a generated Constructors entry) is enough.
//
// A small number of widgets have a property with no exported struct
// field — Container's layout (it's SetLayout(layout.New…)), Button's
// onClick (a list of btn.SubscribeClicked(funcName) calls),
// StackedWidget's active, FileExplorer's root.
// Those are handled by explicit per-widget hooks below; everything else
// flows through the registry.
//
// Prop keys: this package uses the *Go field name* (CamelCase, e.g.
// "Variant") for registry-backed properties — the same keys the
// inspector writes and ApplyProps reads. The reserved sub-map keys
// "style" and "hints" hold render.Style / core.SizeHints overrides.
package sourcetrip

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/printer"
	"go/token"
	"image/color"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"sync"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/widgetschema"
	glimcat "github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/command"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/editors"
	// The GoEditor catalog widget is registered by the golang leaf, not the
	// base editors package: without this import the "*golang.GoEditor"
	// catalog fallback in Construct/Emit finds no entry and drops the widget.
	// The app-wide catalog aggregation (app/catalog) imports all three editor
	// leaves; this import keeps the fallback working when this package is
	// linked standalone (including its own tests).
	_ "github.com/ricochet2200/glimmer/editors/golang"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// Reserved Props sub-map keys for cross-cutting overrides.
const (
	StyleKey = "style"
	HintsKey = "hints"
)

// migrateLegacySegmented maps a retired segmented GoType to its ButtonGroup
// equivalent (props converted by catalog.MigrateLegacySegmentedProps), so a
// NodeJSON saved with a ToggleButtonGroup — or a RadioButton wearing the
// Segmented variant — still constructs after the old widgets leave the
// catalog. ok is false for every other typeName, and for a Ring (or
// variant-less) RadioButton, which keeps constructing as itself.
func migrateLegacySegmented(typeName string, props map[string]interface{}) (string, map[string]interface{}, bool) {
	const prefix = "*inputs."
	if !strings.HasPrefix(typeName, prefix) {
		return "", nil, false
	}
	mapped, mprops, ok := catalog.MigrateLegacySegmentedProps(strings.TrimPrefix(typeName, prefix), props)
	if !ok {
		return "", nil, false
	}
	return prefix + mapped, mprops, true
}

// --- Construct -------------------------------------------------------------

// ProjectWidget describes a runtime-registered composite widget the user
// defined as Build<Name>() in a .glimmer.go file. Build returns the live
// widget; EmitGoCall is the single Go source line the writer emits when
// the canvas saves a page that references this widget (e.g.
// `id := widgets.BuildLoginForm()`).
type ProjectWidget struct {
	Build func(id string) core.Widget
	// EmitGoCall produces a single Go source line constructing this widget.
	// targetPkg is the Go package the file being written belongs to —
	// implementations should drop the package qualifier when targetPkg
	// matches the widget's own package (Go disallows self-imports, so
	// "widgets.NewFoo()" inside the widgets package itself won't compile).
	EmitGoCall func(varName, id, targetPkg string) string
	// Qualifier is the Go package identifier the widget's constructor lives in
	// ("widgets", "pages"). It exists so RegisterProjectWidget can also enrol
	// the widget under the catalog key a self-registered entry produces —
	// "*cards.FontCard" rather than the "*glimmer.FontCard" a qualifier-less
	// entry yields. Empty keeps the historical "*glimmer." key only.
	Qualifier string
}

// projectWidgets holds runtime-registered project widgets keyed by their
// catalog node Type (the bare name, not the pointer-typed registry key —
// these have no pointer type the generator can scan).
//
// Guarded by projectWidgetsMu: RegisterAll runs per MCP tool call, and the
// MCP server serves each request on its own goroutine, so concurrent
// glimmer_drops calls wrote this map concurrently (fatal "concurrent map
// writes"). Reads take RLock; writes take Lock; Build/Emit callbacks run
// outside the lock since they are user code that may re-enter.
var (
	projectWidgetsMu sync.RWMutex
	projectWidgets   = map[string]ProjectWidget{}
)

// lookupProjectWidget returns the entry for typeName under RLock.
func lookupProjectWidget(typeName string) (ProjectWidget, bool) {
	projectWidgetsMu.RLock()
	defer projectWidgetsMu.RUnlock()
	pw, ok := projectWidgets[typeName]
	return pw, ok
}

// IsProjectWidget reports whether typeName is a registered project widget.
// Accepts either the bare type ("Workflow") or the pointer-qualified key
// ("*glimmer.Workflow") since RegisterProjectWidget enrols both.
func IsProjectWidget(typeName string) bool {
	_, ok := lookupProjectWidget(typeName)
	return ok
}

// RegisterProjectWidget makes a project widget addressable by typeName
// from Construct/Emit/Parse. Idempotent: replaces any prior entry.
//
// The widget is registered under both the bare type ("Workflow") and the
// pointer-qualified registry key the catalog produces ("*glimmer.Workflow")
// because callers reach this map via either route — Construct/Emit accept
// the bare name historically, while goread routes through
// catalog.Entry.ConstructKey() which always yields a "*qualifier.Type"
// form. Registering both keeps the call sites uniform without forcing each
// caller to know which form to use.
//
// "*glimmer.<Type>" is the key a catalog entry with no Qualifier produces, which
// covers a widget this package invented an entry for. A widget that registered
// its OWN richer entry carries a real qualifier, so its key is
// "*widgets.<Type>"; pw.Qualifier adds that third key. Without it the lookup
// missed and the emitter fell through to the generic constructor path.
func RegisterProjectWidget(typeName string, pw ProjectWidget) {
	projectWidgetsMu.Lock()
	defer projectWidgetsMu.Unlock()
	projectWidgets[typeName] = pw
	projectWidgets["*glimmer."+typeName] = pw
	if pw.Qualifier != "" {
		projectWidgets["*"+pw.Qualifier+"."+typeName] = pw
	}
}

// Construct builds a live glimmer widget of the given pointer-typed name
// (e.g. "*inputs.Button"), id, and props. It calls the generated
// constructor (defaults for extra ctor args), applies any per-widget
// special-prop hook, then applies every registry field present in props,
// then the style/hints sub-maps. Returns nil when the type has no
// registered constructor.
//
// typeName falls through to projectWidgets (runtime-registered composite
// widgets defined as Build<Name>() in user .glimmer.go files) when not in
// widgetschema.Constructors — those skip the registry-field /
// style-and-hints pass since they're opaque atoms with no props of their
// own.
func Construct(typeName, id string, props map[string]interface{}) core.Widget {
	// Fold pre-removal Alert props (Severity / legacy surface) into the
	// unified tone variant name before any pass reads them, so direct
	// NodeJSON loads get the same migration as parsed sources.
	migrateAlertToneVariant(typeName, props)
	// Alert, AlertGroup and Snackbar retired in favour of NotificationList:
	// a NodeJSON saved under one of the three before the removal still
	// names that Type directly — not every saved project round-trips
	// through goread's .glimmer.go source — so Construct accepts it too.
	if w := constructLegacyNotice(typeName, id, props); w != nil {
		return w
	}
	// A NodeJSON saved with a retired segmented form (ToggleButtonGroup, or
	// a RadioButton wearing the Segmented variant) still names that Type
	// directly — not every saved project round-trips through goread's
	// .glimmer.go source — so Construct accepts it too: the same props
	// migration goread applies to sources (see
	// catalog.MigrateLegacySegmentedProps) runs here, and the ButtonGroup
	// path below builds it.
	if mapped, mprops, ok := migrateLegacySegmented(typeName, props); ok {
		typeName, props = mapped, mprops
	}
	if pw, ok := lookupProjectWidget(typeName); ok {
		if pw.Build == nil {
			return nil
		}
		return pw.Build(id)
	}
	if ctor, ok := widgetschema.Constructors[typeName]; ok {
		w := ctor(id)
		if w == nil {
			return nil
		}
		if props == nil {
			props = map[string]interface{}{}
		}
		applySpecialProps(typeName, w, props)
		ApplyProps(w, props)
		applyVariant(typeName, w, props)
		// Editor content is method-derived (not a generated-schema
		// struct field): load it after the variant so the source parses
		// through the selected flavor. See applyEditorSource.
		applyEditorSource(w, props)
		// Re-fresh widgets whose derived state (flattened visible list,
		// cell cache) depends on schema-applied props like HideRoot or
		// SuppressHierarchy. applyTreeRows already ran a Refresh in the
		// special-props pass, but that ran before ApplyProps assigned
		// those bools — so without this second pass an inspector toggle
		// would leave the cached visible slice stale and the canvas
		// would keep painting the old layout.
		refreshDerivedState(w)
		return w
	}
	// Catalog fallback: widgets registered in glimmer.catalog with a New
	// function but no generated constructor. Such a widget can still
	// have a curated schema entry, so it goes through the same passes as
	// any other: special props, registry props, variant, then the
	// Editor content load.
	if w := constructFromCatalog(typeName, id); w != nil {
		if props == nil {
			props = map[string]interface{}{}
		}
		// Same special-prop pass as the generated-constructor path above:
		// fallback widgets (Kanban's lanes, an Editor's flavor rows) carry
		// no-field properties too, and dropping them here renders a blank.
		applySpecialProps(typeName, w, props)
		ApplyProps(w, props)
		// Same variant pass as the generated path: a bare VariantName
		// assignment from ApplyProps would not rebuild (flavor swap,
		// chrome, row bounds), so flavor-backed Editor variants route
		// through catalog.ApplyVariant here too.
		applyVariant(typeName, w, props)
		// Editor content rides outside the generated schema (Source is a
		// method-derived document, not a struct field), so it is applied
		// after the variant: the variant selects the behavior, then the
		// source loads through it. SetFlavorKind preserves text across a
		// swap either way; applying last keeps the order obvious.
		applyEditorSource(w, props)
		return w
	}
	return nil
}

// applyVariant configures w for its selected variant (props["VariantName"]),
// when set. It runs after ApplyProps so the variant's field overrides win over
// the widget's defaults, and — for a style-carrying variant — rebuilds the
// widget's cached styles through its SetVariantName seam (a bare-field
// VariantName assignment from ApplyProps would not trigger the rebuild).
// Best-effort: an unknown variant or base is ignored so a stale saved reference
// can't break the canvas.
//
// Known limitation: a structural-only variant (no style half) still has its
// name in props["VariantName"], which ApplyProps writes to the widget's bare
// VariantName field — so a widget whose name resolver falls through to a default
// style (e.g. Button) can restyle. Every shipped premade variant carries a
// style half, so this only affects user-authored structural-only variants; the
// authoring UI is where selection will be stored separately to close this.
func applyVariant(typeName string, w core.Widget, props map[string]interface{}) {
	name, _ := props["VariantName"].(string)
	if name == "" {
		return
	}
	_ = glimcat.ApplyVariant(w, catalogBaseName(typeName), name)
}

// catalogBaseName maps a widgetschema construct key ("*inputs.Button") to the
// catalog widget Name ("Button") — the same derivation constructFromCatalog
// uses. For glimmer widgets the catalog Name equals the Go type's base name.
func catalogBaseName(typeName string) string {
	short := strings.TrimPrefix(typeName, "*")
	if i := strings.LastIndex(short, "."); i >= 0 {
		short = short[i+1:]
	}
	return short
}

// constructFromCatalog converts a pointer-typed name ("*golang.GoEditor")
// to the catalog's short name ("GoEditor") and calls the catalog's New
// function. Returns nil when the type isn't in the catalog or its New is
// missing.
func constructFromCatalog(typeName, id string) core.Widget {
	short := strings.TrimPrefix(typeName, "*")
	if i := strings.LastIndex(short, "."); i >= 0 {
		short = short[i+1:]
	}
	w, ok := glimcat.Get(short)
	if !ok || w.New == nil {
		return nil
	}
	return w.New(id)
}

// applyEditorSource loads static document content onto a catalog-fallback
// Editor after its variant is applied: the variant selects the behavior
// (flavor + chrome) and the source then parses through it. Source is a
// method-derived document, not a generated-schema struct field, so it
// cannot ride ApplyProps. Uses SetSource (the programmatic load path:
// no OpLog edit, no Changed event, selection to document start).
func applyEditorSource(w core.Widget, props map[string]interface{}) {
	e, ok := w.(*editors.Editor)
	if !ok {
		return
	}
	src, _ := props["Source"].(string)
	if src == "" {
		return
	}
	e.SetSource(src)
}

// applyRenameMap migrates any props key listed in renames to its current
// name. The old key is moved to the new key; if the new key is already set,
// the old is dropped without overwriting. Inner function so tests can call
// it directly without needing a live catalog entry.
func applyRenameMap(renames map[string]string, props map[string]interface{}) {
	for old, cur := range renames {
		v, present := props[old]
		if !present {
			continue
		}
		if _, alreadySet := props[cur]; !alreadySet {
			props[cur] = v
		}
		delete(props, old)
	}
}

// fieldRenames maps former field names to their current names, owned here
// in the consumer so glimmer carries no migration state:
// Button.StartIcon → IconName, Button.EndIcon → EndIconName,
// Label.Variant → Typography. Old .glimmer.go files assigning by the former
// name land under the live key instead of being dropped as unknown.
var fieldRenames = map[string]map[string]string{
	"Button": {"StartIcon": "IconName", "EndIcon": "EndIconName"},
	"Label":  {"Variant": "Typography"},
}

// applyRenames looks up w's rename table and calls applyRenameMap
// with it. No-op when the widget has no renames declared.
func applyRenames(w core.Widget, props map[string]interface{}) {
	short := strings.TrimPrefix(fmt.Sprintf("%T", w), "*")
	if i := strings.LastIndex(short, "."); i >= 0 {
		short = short[i+1:]
	}
	renames, ok := fieldRenames[short]
	if !ok || len(renames) == 0 {
		return
	}
	applyRenameMap(renames, props)
}

// ApplyProps applies the registry-backed fields (Tier 1 BaseWidget bools
// + Tier 2 widget-specific fields), then style and hints. Exported so the
// canvas can re-apply props onto a freshly-rebuilt widget without going
// through Construct (which would also re-run the ctor).
func ApplyProps(w core.Widget, props map[string]interface{}) {
	if w == nil || props == nil {
		return
	}
	applyRenames(w, props)
	typeName := fmt.Sprintf("%T", w)
	migrateIconProps(typeName, props)
	// Tier 1: BaseWidget bools (Focusable, Resizable). Hints is also a
	// BaseWidgetSchema field but it's a core.SizeHints struct handled via
	// the dedicated "hints" sub-map (applyHintsProps), so skip it here.
	for _, f := range widgetschema.BaseWidgetSchema.ConfigFields {
		if f.MethodBacked {
			if raw, present := props[f.Name]; present {
				applyField(w, f, raw)
			}
			continue
		}
		if f.GoType != "bool" {
			continue
		}
		if raw, present := props[f.Name]; present {
			if b, ok := raw.(bool); ok {
				f.Set(w, b)
			}
		}
	}
	if schema, ok := widgetschema.WidgetRegistry[typeName]; ok {
		for _, f := range schema.ConfigFields {
			// LayoutKind is owned by the layout-host round-trip (applyLayoutHost),
			// which applies engine kind + spacing + cols + cross-align together;
			// don't also apply it here from the kind alone (it would reset spacing
			// to the SetLayoutKind default).
			if f.Name == "LayoutKind" {
				continue
			}
			// VariantName is applied by applyVariant (via catalog.ApplyVariant),
			// the sole authority so a structural-only variant doesn't restyle
			// through a bare VariantName assignment here.
			if f.Name == "VariantName" {
				continue
			}
			// An AppShell's chrome is the same fact spelled twice: the variant
			// name applyVariant applied through catalog.ApplyVariant, and the
			// Nav field that variant overrides. Writing the field after the
			// variant would undo it, so a shell whose variant is recorded
			// takes its chrome from the variant alone.
			if typeName == "*inputs.AppShell" && f.Name == "Nav" {
				if _, hasVariant := props["VariantName"].(string); hasVariant {
					continue
				}
			}
			raw, present := props[f.Name]
			if !present {
				continue
			}
			applyField(w, f, raw)
		}
	}
	// A Card's Selectable is a special prop (skipped from the schema), so the
	// canvas's re-apply via ApplyProps must set it here as well as
	// applySpecialProps does on Construct.
	if c, ok := w.(*inputs.Card); ok {
		if sel, ok := props["Selectable"].(bool); ok {
			c.Selectable = sel
		}
	}
	applyStyleProps(w, props)
	applyHintsProps(w, props)
}

// applyField sets one registry field on w from a JSON-shaped prop value,
// handling the four shapes the inspector stores: tree-shape ([]map →
// typed []struct), enum (name string → typed enum value), []string, and
// scalars (string/int/bool/float/*color.RGBA).
func applyField(w core.Widget, f widgetschema.Field, raw interface{}) {
	switch {
	case f.Element != nil:
		if v, ok := mapsToTypedSlice(f.Get(w), raw); ok {
			f.Set(w, v)
		}
	case f.GoType == "[]string":
		f.Set(w, stringsFromAny(raw))
	case len(f.EnumOptions) > 0:
		if v, ok := enumValueFromAny(f, raw, w); ok {
			setField(w, f, v)
		}
	default:
		if v, ok := coerceScalar(raw, f.GoType); ok {
			setField(w, f, v)
		}
	}
}

// writesSetter reports whether field f is written to a Build() as a call
// to its setter (x.SetF(v)) and not as an assignment (x.F = v): true when
// the field has no public form (MethodBacked) or its type has a qualifying
// Set<Name> method (CallSetter). The canvas applies a prop through the same
// setter (setField), so the saved file and the canvas run the same code.
func writesSetter(f widgetschema.Field) bool {
	return f.MethodBacked || f.CallSetter != nil
}

// setField writes v to widget field f. When the schema carries a typed
// setter call for the field (Field.CallSetter, generated by
// cmd/genwidgetschema for every widget whose Set<FieldName> method takes
// exactly one non-variadic argument the field's type is assignable to),
// that call runs instead of the generated direct-assignment closure — so
// side effects the setter performs (re-resolving styles, allocating a
// loading spinner, adjusting stretch, repainting) actually run. The
// generated f.Set assigns the bare struct field, which on a
// freshly-rebuilt widget leaves derived state stale (e.g. a Button whose
// Variant changed but whose resolved per-state styles weren't rebuilt).
// Falls back to f.Set when CallSetter is nil or reports a type mismatch
// (the common case).
func setField(w core.Widget, f widgetschema.Field, v interface{}) {
	if f.CallSetter != nil && f.CallSetter(w, v) {
		return
	}
	f.Set(w, v)
}

// The setter call is generated, not reflected: cmd/genwidgetschema emits it
// as Field.CallSetter, a typed closure over the widget's Set<Name> method.
// There is no reflective method lookup anywhere in the program on purpose —
// one reflect.Value.MethodByName call anywhere would make the Go linker keep
// every exported method of every type (about 20 MB of the browser binary),
// because it cannot tell which methods the lookup might ask for. A widget
// not in the widgetschema registry never reaches this function: setField is
// only called for fields from WidgetRegistry, and the generator scans
// glimmer packages only, so project widgets, opaque builders and other
// non-registry widgets keep their own paths untouched.

// --- per-widget special props ----------------------------------------------

// applySpecialProps handles the handful of properties that don't map to
// an exported struct field. Called before the generic registry pass so a
// later registry field can still override (none currently overlap).
func applySpecialProps(typeName string, w core.Widget, props map[string]interface{}) {
	switch typeName {
	case "*inputs.Container":
		if c, ok := w.(*inputs.Container); ok {
			// No blanket min size: a Container sizes to its content (and a
			// chrome-free Plain container must be able to shrink to it). The
			// canvas keeps an *empty* container visible/grabbable via
			// CanvasNode.canvasEmptyBox, and floors every node at
			// canvasNodeMinSize — so a designer min here only prevented
			// content-sized containers from shrinking (e.g. switching to the
			// no-padding Plain variant left the old padded height pinned).
			applyLayoutProps(c.BaseWidget, props)
		}
	case "*core.BaseWidget":
		// Bare BaseWidget used as a layout host (page roots). Same synthetic
		// layout/spacing/cols props as Container, minus the default min-size.
		if b, ok := w.(*core.BaseWidget); ok {
			applyLayoutProps(b, props)
		}
	case "*dialogs.Dialog":
		// Dialog is a layout host: its SetLayout/AddChild overrides route to
		// an internal body container, so the same synthetic layout props that
		// drive a Container arrange the dialog body's children.
		if dlg, ok := w.(*dialogs.Dialog); ok {
			applyLayoutProps(dlg, props)
		}
	case "*inputs.StackedWidget":
		if sw, ok := w.(*inputs.StackedWidget); ok {
			sw.SetMinSize(160, 80)
			sw.Active = intProp(props, "active", 0)
		}
	case "*inputs.Label":
		if l, ok := w.(*inputs.Label); ok {
			l.Text = stringProp(props, "text", "Label")
			applyTextAttr(l, props)
		}
	case "*inputs.Link":
		// Text rides the ctor arg (the "text" prop, like Label); custom
		// text style rides the special TextAttr decode.
		if l, ok := w.(*inputs.Link); ok {
			l.Text = stringProp(props, "text", "Link")
			applyTextAttr(l.Label, props)
		}
	case "*inputs.Button":
		if b, ok := w.(*inputs.Button); ok {
			b.Label.Text = stringProp(props, "text", "Button")
			applyTextAttr(b.Label, props)
			applyButtonStateStyles(b, props)
			// props["onClick"] (a []string of project func() names) can't be
			// invoked on the canvas — those functions aren't compiled into the
			// designer — so there's nothing to apply here; it's emitted as
			// btn.SubscribeClicked(name) lines and only runs in the built app.
		}
	case "*inputs.ButtonGroup":
		if bg, ok := w.(*inputs.ButtonGroup); ok {
			for i, m := range buttonGroupMembers(props) {
				btn := bg.AddButton(ButtonGroupChildID(bg.ID(), i), m.Label)
				if m.Icon != "" {
					btn.SetStartIcon(m.Icon)
				}
				// m.OnClick subscribes a project func() that isn't compiled
				// into the designer — it's emitted, not run here (same as a
				// stand-alone Button's onClick).
			}
		}
	case "*inputs.Chip":
		if c, ok := w.(*inputs.Chip); ok {
			// The constructor text rides the "text" prop (like Button/Label);
			// the emitter prefers the inspector's CamelCase "Text" when set
			// (possibly to "" after an edit), so apply prefers it the same
			// way or a cleared text would restore the stale ctor text.
			text := stringProp(props, "text", "Chip")
			if v, ok := props["Text"].(string); ok {
				text = v
			}
			c.Label.Text = text
		}
	case "*inputs.FAB":
		if fab, ok := w.(*inputs.FAB); ok {
			// The extended (pill) label rides the private extended field
			// behind SetLabel — there is no schema field for it — so it
			// applies from the synthetic extendedLabel prop (see
			// parseSpecialMethod/emitSpecialProps).
			if s, ok := props["extendedLabel"].(string); ok {
				fab.SetLabel(s)
			}
		}
	case "*inputs.Accordion":
		if a, ok := w.(*inputs.Accordion); ok {
			a.SetTitle(stringProp(props, "Title", ""))
			// Accordion is a layout host: SetLayout/SetLayoutCrossAlign route to
			// its body container, so the same synthetic layout props that drive
			// a Container arrange the section's content.
			applyLayoutProps(a, props)
		}
	case "*files.FileExplorer":
		if fe, ok := w.(*files.FileExplorer); ok {
			if root := stringProp(props, "root", ""); root != "" {
				fe.SetRoot(root)
			}
		}
	case "*inputs.Tree", "*inputs.Table", "*inputs.List":
		tt := underlyingTree(w)
		applyTreeColumns(tt, props)
		applyTreeRows(tt, props)
	case "*inputs.Kanban":
		if kb, ok := w.(*inputs.Kanban); ok {
			applyKanbanLanes(kb, props)
		}
	case "*inputs.Card":
		// A Card's Selectable makes it an option (click-reporting, hover
		// chrome): a plain bool field, distinct from a Label's read-only
		// text selection which rides SetSelectable.
		if c, ok := w.(*inputs.Card); ok {
			if sel, ok := props["Selectable"].(bool); ok {
				c.Selectable = sel
			}
		}
	}
	// Per-child stack alignment: apply when present, mapping the stored
	// string ("Start"/"Center"/"End") to the core.StackAlign value. Stretch
	// is the zero value and needs no call.
	for _, kv := range []struct {
		prop string
		set  func(core.StackAlign)
	}{
		{"StackAlignH", func(a core.StackAlign) { w.Base().SetStackAlignH(a) }},
		{"StackAlignV", func(a core.StackAlign) { w.Base().SetStackAlignV(a) }},
	} {
		if v, ok := props[kv.prop].(string); ok {
			switch v {
			case "Start":
				kv.set(core.StackAlignStart)
			case "Center":
				kv.set(core.StackAlignCenter)
			case "End":
				kv.set(core.StackAlignEnd)
			}
		}
	}
}

// applyKanbanLanes builds a board's lanes from props["Lanes"] (a
// []interface{} of Key / Title / WipLimit maps — the shape a fresh drop
// seeds and the emitter writes back). Lanes are states, not rows, so they
// live in props rather than children; a bound board's dataset lanes win at
// bind time (see applyBoardConfig), these carry the static board.
func applyKanbanLanes(kb *inputs.Kanban, props map[string]interface{}) {
	var cols []inputs.KanbanColumn
	for _, e := range asIfaceSlice(props["Lanes"]) {
		m, ok := e.(map[string]interface{})
		if !ok {
			continue
		}
		key, _ := m["Key"].(string)
		if key == "" {
			continue
		}
		title, _ := m["Title"].(string)
		if title == "" {
			title = key
		}
		wip, _ := intFromAny(m["WipLimit"])
		if wip < 0 {
			wip = 0
		}
		cols = append(cols, inputs.KanbanColumn{Key: data.Key(key), Title: title, WipLimit: wip})
	}
	if len(cols) > 0 {
		kb.SetColumns(cols)
	}
}

// clickFuncNames returns props["onClick"] — the ordered list of project
// func() names a Button subscribes to — as []string, accepting either
// the []string or []interface{} shape (goread round-trips produce the
// latter). Entries that aren't strings or are blank are dropped.
func clickFuncNames(props map[string]interface{}) []string {
	var out []string
	switch v := props["onClick"].(type) {
	case []string:
		for _, s := range v {
			if s != "" {
				out = append(out, s)
			}
		}
	case []interface{}:
		for _, x := range v {
			if s, ok := x.(string); ok && s != "" {
				out = append(out, s)
			}
		}
	}
	return out
}

// migrateIconProps rewrites the retired "icon" / "iconPos" pair onto the
// IconName / EndIconName fields. Those two props were the Label/Button icon
// special case: an icon name in a synthetic prop plus a Leading/Trailing switch
// picking the slot, edited by a hand-built inspector section instead of the
// field path every other property uses. The slots are ordinary catalog fields
// now, so a document written before that carries dead keys — migrate in place
// and the next save emits the field form.
//
// Only Label-family widgets (those with an EndIconName field) are touched; for
// anything else the props are left exactly as found.
func migrateIconProps(typeName string, props map[string]interface{}) {
	_, hasName := props["icon"]
	_, hasPos := props["iconPos"]
	if !hasName && !hasPos {
		return
	}
	if !schemaHasField(typeName, "EndIconName") {
		return
	}
	name := stringProp(props, "icon", "")
	trailing := stringProp(props, "iconPos", "Leading") == "Trailing"
	delete(props, "icon")
	delete(props, "iconPos")
	if name == "" {
		return
	}
	field := "IconName"
	if trailing {
		field = "EndIconName"
	}
	if _, already := props[field]; !already {
		props[field] = name
	}
}

// schemaHasField reports whether the generated schema for typeName declares a
// field of that name.
func schemaHasField(typeName, field string) bool {
	schema, ok := widgetschema.WidgetRegistry[typeName]
	if !ok {
		return false
	}
	for _, f := range schema.ConfigFields {
		if f.Name == field {
			return true
		}
	}
	return false
}

// buttonStateStyleProps maps each per-state style prop key to the Button
// field it drives. The keys mirror what goread emits (lowerFirst of the field
// name); shared by construct (applyButtonStateStyles) and emit.
var buttonStateStyleProps = []struct{ key, field string }{
	{"normalStyle", "NormalStyle"},
	{"hoverStyle", "HoverStyle"},
	{"pressStyle", "PressStyle"},
	{"checkedHoverStyle", "CheckedHoverStyle"},
	{"checkedPressStyle", "CheckedPressStyle"},
}

// applyButtonStateStyles sets b's per-state *render.Style fields from their
// style sub-maps, then forces a re-resolve so the override takes visual effect
// (rebuildResolvedStyles is otherwise lazy and keyed on the active theme).
// No-op when no per-state style props are present.
func applyButtonStateStyles(b *inputs.Button, props map[string]interface{}) {
	any := false
	for _, sp := range buttonStateStyleProps {
		sm, ok := props[sp.key].(map[string]interface{})
		if !ok || len(sm) == 0 {
			continue
		}
		st := buildStyle(sm)
		switch sp.field {
		case "NormalStyle":
			b.NormalStyle = st
		case "HoverStyle":
			b.HoverStyle = st
		case "PressStyle":
			b.PressStyle = st
		case "CheckedHoverStyle":
			b.CheckedHoverStyle = st
		case "CheckedPressStyle":
			b.CheckedPressStyle = st
		}
		any = true
	}
	if any {
		// Force rebuildResolvedStyles to fold the overrides into the live
		// per-state styles (SetVariant is the exported trigger).
		b.SetVariant(b.Variant)
	}
}

// textAttrFamily maps the textAttr sub-map's "family" suffix
// ("Sans"/"Mono"/"Serif") back to the render.Family enum. Defaults to Sans.
func textAttrFamily(name string) render.Family {
	switch name {
	case "Mono":
		return render.FamilyMono
	case "Serif":
		return render.FamilySerif
	default:
		return render.FamilySans
	}
}

// applyTextAttr sets l.TextAttr from props["textAttr"] (the custom-text style
// sub-map). No-op when the prop is absent so a Label keeps its variant-derived
// default text style. Shared by Label and Button (Button embeds *Label).
func applyTextAttr(l *inputs.Label, props map[string]interface{}) {
	tm, _ := props["textAttr"].(map[string]interface{})
	if len(tm) == 0 {
		return
	}
	ta := &render.TextAttr{}
	if b, ok := tm["proportional"].(bool); ok {
		ta.Proportional = b
	}
	if b, ok := tm["bold"].(bool); ok {
		ta.Bold = b
	}
	if b, ok := tm["italic"].(bool); ok {
		ta.Italic = b
	}
	if b, ok := tm["underline"].(bool); ok {
		ta.Underline = b
	}
	if n, ok := styleInt(tm, "fontSize"); ok {
		ta.FontSize = n
	}
	if n, ok := styleInt(tm, "weight"); ok {
		ta.Weight = n
	}
	if fam, ok := tm["family"].(string); ok && fam != "" {
		ta.Family = textAttrFamily(fam)
	}
	l.TextAttr = ta
}

// underlyingTree returns the *inputs.Tree backing w (Table and List are now
// Variants of Tree, not separate types), or nil for anything else.
func underlyingTree(w core.Widget) *inputs.Tree {
	if t, ok := w.(*inputs.Tree); ok {
		return t
	}
	return nil
}

// refreshDerivedState re-runs the widget-local recomputation that
// applySpecialProps performed before ApplyProps assigned schema fields.
// Right now only Tree-like widgets need this — their flattened visible
// list and column-count check depend on HideRoot / SuppressHierarchy /
// Columns — but extend this switch as new widgets gain props that
// derive cached state. Safe no-op for widgets with no derived state.
func refreshDerivedState(w core.Widget) {
	if tt := underlyingTree(w); tt != nil {
		tt.Refresh()
	}
	// An OpenFileDialog materialized with props (Places, Filters, title)
	// builds its listed chrome only on Show/Populate — without this the
	// canvas renders an empty shell. Populate reseeds from config with no
	// I/O and no watcher; entries still require Navigate/Show.
	if d, ok := w.(*files.OpenFileDialog); ok {
		d.Populate()
	}
}

// columnSizingNames is the props-level spelling of inputs.ColumnSizing, in
// enum order. Props carry the name rather than the ordinal so a reordered
// enum can't silently repoint every persisted column at a different mode.
var columnSizingNames = []string{"Auto", "Content", "Fixed", "Stretch"}

// columnSizingFromName resolves a props Sizing string; anything unrecognised
// (including "") falls back to ColumnAuto, the zero value.
func columnSizingFromName(s string) inputs.ColumnSizing {
	for i, n := range columnSizingNames {
		if n == s {
			return inputs.ColumnSizing(i)
		}
	}
	return inputs.ColumnAuto
}

// columnSizingName is the inverse of columnSizingFromName.
func columnSizingName(s inputs.ColumnSizing) string {
	if int(s) < 0 || int(s) >= len(columnSizingNames) {
		return columnSizingNames[0]
	}
	return columnSizingNames[s]
}

// columnSizingIdent reads a Sizing value out of a TreeColumn literal — either
// `inputs.ColumnFixed` or a bare `ColumnFixed` — and returns the bare mode
// name ("Fixed"). Reports false for anything that isn't one of the four.
func columnSizingIdent(e ast.Expr) (string, bool) {
	var name string
	switch v := e.(type) {
	case *ast.Ident:
		name = v.Name
	case *ast.SelectorExpr:
		name = v.Sel.Name
	default:
		return "", false
	}
	mode := strings.TrimPrefix(name, "Column")
	for _, n := range columnSizingNames {
		if n == mode {
			return mode, true
		}
	}
	return "", false
}

// applyTreeColumns replaces the Tree's column slice with the one stored
// in props["Columns"] (a []interface{} of TreeColumn maps — Title / Sizing /
// Width / Flex / MinWidth / MaxWidth / Sortable / Resizable / Align / CellType).
// No-op when the prop is absent so a freshly-constructed Tree keeps the
// columns its constructor seeded. Companion to applyTreeRows, called for
// the same reason: inputs.Tree's Columns field is method-backed and
// []inputs.TreeColumn isn't a shape applyField knows how to coerce, so
// sourcetrip's generic ApplyProps would otherwise silently drop the prop.
func applyTreeColumns(tt *inputs.Tree, props map[string]interface{}) {
	if tt == nil {
		return
	}
	raw := asIfaceSlice(props["Columns"])
	if raw == nil {
		return
	}
	cols := make([]inputs.TreeColumn, 0, len(raw))
	for _, r := range raw {
		m, ok := r.(map[string]interface{})
		if !ok {
			continue
		}
		c := inputs.TreeColumn{}
		if s, ok := m["Title"].(string); ok {
			c.Title = s
		}
		if v, ok := columnWidthPx(m["Width"]); ok {
			c.Width = v
		}
		if v, ok := columnWidthPx(m["MinWidth"]); ok {
			c.MinWidth = v
		}
		if s, ok := m["CellType"].(string); ok {
			c.CellType = s
		}
		if s, ok := m["Field"].(string); ok {
			c.Field = s
		}
		if s, ok := m["ValueKind"].(string); ok {
			c.ValueKind = s
		}
		if b, ok := m["HideTitle"].(bool); ok {
			c.HideTitle = b
		}
		if b, ok := m["RowIcon"].(bool); ok {
			c.RowIcon = b
		}
		if b, ok := m["Sortable"].(bool); ok {
			c.Sortable = b
		}
		if b, ok := m["Resizable"].(bool); ok {
			c.Resizable = b
		}
		if s, ok := m["Sizing"].(string); ok {
			c.Sizing = columnSizingFromName(s)
		}
		if v, ok := intFromAny(m["Flex"]); ok {
			c.Flex = v
		}
		if v, ok := columnWidthPx(m["MaxWidth"]); ok {
			c.MaxWidth = v
		}
		if s, ok := m["Align"].(string); ok {
			switch s {
			case "Left", "ColumnAlignLeft":
				c.Align = inputs.ColumnAlignLeft
			case "Center", "ColumnAlignCenter":
				c.Align = inputs.ColumnAlignCenter
			case "Right", "ColumnAlignRight":
				c.Align = inputs.ColumnAlignRight
			}
		}
		if icons := asIfaceSlice(m["ValueIcons"]); len(icons) > 0 {
			for _, raw := range icons {
				em, _ := raw.(map[string]interface{})
				if em == nil {
					continue
				}
				val, _ := em["Value"].(string)
				ico, _ := em["Icon"].(string)
				vi := inputs.ValueIcon{Value: val, Icon: ico}
				vi.Label, _ = em["Label"].(string)
				if tw, _ := em["Tone"].(string); tw != "" {
					vi.Tone = inputs.ParseTone(tw)
				}
				if cs, _ := em["Color"].(string); cs != "" {
					if cv, ok := theme.ParseColorValue(cs); ok {
						vi.Color = cv
					}
				}
				c.ValueIcons = append(c.ValueIcons, vi)
			}
		}
		if parts := asIfaceSlice(m["TextParts"]); len(parts) > 0 {
			for _, raw := range parts {
				em, _ := raw.(map[string]interface{})
				if em == nil {
					continue
				}
				tp := inputs.TextPart{}
				tp.Field, _ = em["Field"].(string)
				tp.Separator, _ = em["Separator"].(string)
				// An unknown style name reads as Body (the zero value).
				if name, _ := em["Style"].(string); name != "" {
					for i, n := range textPartStyleNames {
						if n == name {
							tp.Style = inputs.TextPartStyle(i)
						}
					}
				}
				c.TextParts = append(c.TextParts, tp)
			}
		}
		if s, ok := m["Aggregate"].(string); ok {
			if i := indexOfName(columnAggregateNames, s); i > 0 {
				c.Aggregate = inputs.ColumnAggregate(i)
			}
		}
		if s, ok := m["ValueStyle"].(string); ok {
			if i := indexOfName(columnValueStyleNames, s); i > 0 {
				c.ValueStyle = inputs.ValueStyle(i)
			}
		}
		if b, ok := m["NoFilter"].(bool); ok {
			c.NoFilter = b
		}
		if s, ok := m["FilterKind"].(string); ok {
			switch strings.TrimPrefix(s, "FilterKind") {
			case "Text":
				c.FilterKind = inputs.FilterKindText
			case "Number":
				c.FilterKind = inputs.FilterKindNumber
			case "Enum":
				c.FilterKind = inputs.FilterKindEnum
			case "Date":
				c.FilterKind = inputs.FilterKindDate
			case "Flag":
				c.FilterKind = inputs.FilterKindFlag
			}
		}
		if tm, ok := m["CellTemplate"].(map[string]interface{}); ok {
			w, _ := tm["Widget"].(string)
			ct := &inputs.CellTemplate{Widget: w}
			if v, ok := tm["Variant"].(string); ok {
				ct.Variant = v
			}
			if sm, ok := tm["Set"].(map[string]interface{}); ok {
				set := map[string]string{}
				for k, v := range sm {
					if s, ok := v.(string); ok {
						set[k] = s
					}
				}
				if len(set) > 0 {
					ct.Set = set
				}
			}
			if pm, ok := tm["Props"].(map[string]interface{}); ok {
				props := map[string]string{}
				for k, v := range pm {
					if s, ok := v.(string); ok {
						props[k] = s
					}
				}
				if len(props) > 0 {
					ct.Props = props
				}
			}
			c.CellTemplate = ct
		}
		if em, ok := m["Editor"].(map[string]interface{}); ok {
			c.Editor = cellEditorFromMap(em)
		}
		cols = append(cols, c)
	}
	tt.SetColumns(cols)
}

// cellEditorKindNames are the inputs.EditKind members by bare name, in value
// order (the "Edit" prefix is dropped; None is the read-only zero value).
var cellEditorKindNames = []string{"None", "Text", "Number", "Choice", "Bool"}

// cellEditorFromMap builds an inputs.CellEditor from its props-level map.
func cellEditorFromMap(em map[string]interface{}) inputs.CellEditor {
	var e inputs.CellEditor
	if k, _ := em["Kind"].(string); k != "" {
		if i := indexOfName(cellEditorKindNames, k); i > 0 {
			e.Kind = inputs.EditKind(i)
		}
	}
	for _, o := range asIfaceSlice(em["Options"]) {
		if s, ok := o.(string); ok {
			e.Options = append(e.Options, s)
		}
	}
	e.Min = editorFloat(em["Min"])
	e.Max = editorFloat(em["Max"])
	e.Step = editorFloat(em["Step"])
	e.HasMin, _ = em["HasMin"].(bool)
	e.HasMax, _ = em["HasMax"].(bool)
	e.Required, _ = em["Required"].(bool)
	e.Message, _ = em["Message"].(string)
	return e
}

func editorFloat(v interface{}) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case int:
		return float64(n)
	case int64:
		return float64(n)
	}
	return 0
}

// emitCellEditorLit renders the props-level Editor map as an
// `inputs.CellEditor{...}` literal: fields in struct order, zero values
// omitted, numbers in the shortest form. ok is false for a map that would be
// read-only (Kind None), so the emitter skips it.
func emitCellEditorLit(em map[string]interface{}) (string, bool) {
	k, _ := em["Kind"].(string)
	i := indexOfName(cellEditorKindNames, k)
	if i <= 0 {
		return "", false
	}
	num := func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
	parts := []string{"Kind: inputs.Edit" + k}
	if opts := stringsFromAny(em["Options"]); len(opts) > 0 {
		parts = append(parts, "Options: "+goStringSliceLit(opts))
	}
	if v := editorFloat(em["Min"]); v != 0 {
		parts = append(parts, "Min: "+num(v))
	}
	if v := editorFloat(em["Max"]); v != 0 {
		parts = append(parts, "Max: "+num(v))
	}
	if b, _ := em["HasMin"].(bool); b {
		parts = append(parts, "HasMin: true")
	}
	if b, _ := em["HasMax"].(bool); b {
		parts = append(parts, "HasMax: true")
	}
	if v := editorFloat(em["Step"]); v != 0 {
		parts = append(parts, "Step: "+num(v))
	}
	if b, _ := em["Required"].(bool); b {
		parts = append(parts, "Required: true")
	}
	if s, _ := em["Message"].(string); s != "" {
		parts = append(parts, "Message: "+strconv.Quote(s))
	}
	return "inputs.CellEditor{" + strings.Join(parts, ", ") + "}", true
}

// decodeCellEditorLit reads `inputs.CellEditor{...}` (or a bare
// `CellEditor{...}`) into the props-level Editor map. Any key or value it does
// not model, a missing or None Kind, fails the literal.
func decodeCellEditorLit(e ast.Expr) (map[string]interface{}, bool) {
	cl, ok := e.(*ast.CompositeLit)
	if !ok {
		return nil, false
	}
	if cl.Type != nil && selName(cl.Type) != "CellEditor" {
		return nil, false
	}
	out := map[string]interface{}{}
	for _, el := range cl.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			return nil, false
		}
		key, ok := kv.Key.(*ast.Ident)
		if !ok {
			return nil, false
		}
		switch key.Name {
		case "Kind":
			v, ok := columnEnumIdent(kv.Value, "Edit", cellEditorKindNames)
			if !ok || v == "None" {
				return nil, false
			}
			out["Kind"] = v
		case "Options":
			sl, ok := kv.Value.(*ast.CompositeLit)
			if !ok {
				return nil, false
			}
			var opts []interface{}
			for _, o := range sl.Elts {
				s, err := stringLit(o)
				if err != nil {
					return nil, false
				}
				opts = append(opts, s)
			}
			if len(opts) == 0 {
				return nil, false
			}
			out["Options"] = opts
		case "Min", "Max", "Step":
			v, err := floatLit(kv.Value)
			if err != nil || v == 0 {
				return nil, false
			}
			out[key.Name] = v
		case "HasMin", "HasMax", "Required":
			v, err := boolLit(kv.Value)
			if err != nil || !v {
				return nil, false
			}
			out[key.Name] = true
		case "Message":
			v, err := stringLit(kv.Value)
			if err != nil || v == "" {
				return nil, false
			}
			out["Message"] = v
		default:
			return nil, false
		}
	}
	if _, ok := out["Kind"]; !ok {
		return nil, false
	}
	return out, true
}

// intFromAny coerces a numeric prop value (int / int64 / float64 — JSON
// round-trips produce floats) to int. Returns ok=false for everything else.
func intFromAny(v interface{}) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case float64:
		return int(n), true
	}
	return 0, false
}

// columnWidthPx resolves a TreeColumn width prop to pixels: an int / int64 /
// float64 is the raw pixel count, and a theme.SpaceValue storage string
// ("space:28", "space:GapUnitTight") resolves against the active theme's
// tokens. ok is false for anything else.
func columnWidthPx(v interface{}) (int, bool) {
	if s, ok := v.(string); ok {
		sv, ok := theme.ParseSpaceValue(s)
		if !ok {
			return 0, false
		}
		return sv.Resolve(theme.Active().Tokens), true
	}
	return intFromAny(v)
}

// applyTreeRows builds the Tree's Root.Children from props["Rows"] (a
// []interface{} of TreeNode maps). The Root itself is a holder: for Tree
// (which shows the root as a row) it's labelled "Items" and expanded;
// Table/List already have a hidden root from their constructor, so we keep
// that and just replace its Children. A Refresh follows so the live widget
// reflects the new rows.
func applyTreeRows(tt *inputs.Tree, props map[string]interface{}) {
	if tt == nil {
		return
	}
	rows := asIfaceSlice(props["Rows"])
	root := tt.Root()
	if root == nil {
		root = &inputs.TreeNode{Label: "Items", Expanded: true}
		tt.SetRoot(root)
	}
	root.Children = treeNodesFromMaps(rows)
	tt.Refresh()
}

// asIfaceSlice normalises a prop value into a []interface{} (handles the
// already-correct case and []map). Local to sourcetrip so it doesn't
// depend on the pages package.
func asIfaceSlice(v interface{}) []interface{} {
	switch s := v.(type) {
	case []interface{}:
		return s
	case []map[string]interface{}:
		out := make([]interface{}, len(s))
		for i := range s {
			out[i] = s[i]
		}
		return out
	}
	return nil
}

// treeNodesFromMaps converts a []interface{} of TreeNode maps (Label /
// Expanded / IsSubheader / Children) into a []*inputs.TreeNode, recursing
// into Children.
func treeNodesFromMaps(rows []interface{}) []*inputs.TreeNode {
	if len(rows) == 0 {
		return nil
	}
	out := make([]*inputs.TreeNode, 0, len(rows))
	for _, r := range rows {
		m, ok := r.(map[string]interface{})
		if !ok {
			continue
		}
		n := &inputs.TreeNode{}
		if s, ok := m["Label"].(string); ok {
			n.Label = s
		}
		if b, ok := m["Expanded"].(bool); ok {
			n.Expanded = b
		}
		if b, ok := m["IsSubheader"].(bool); ok {
			n.IsSubheader = b
		}
		if texts := asIfaceSlice(m["Texts"]); len(texts) > 0 {
			n.Texts = make([]string, len(texts))
			for i, t := range texts {
				s, _ := t.(string)
				n.Texts[i] = s
			}
		}
		n.Children = treeNodesFromMaps(asIfaceSlice(m["Children"]))
		out = append(out, n)
	}
	return out
}

// layoutHost is the minimal surface applyLayoutProps needs: anything that
// can be handed a layout engine and a cross-axis alignment. Satisfied by
// *core.BaseWidget (Container / page-root shells) and by *dialogs.Dialog,
// whose SetLayout/SetLayoutCrossAlign route to its internal body host.
type layoutHost interface {
	SetLayout(core.Layout)
	SetLayoutCrossAlign(core.Align)
}

// applyLayoutProps mirrors the inspector's layout editor; duplicated here
// so this package doesn't depend on pages. Container and bare BaseWidget
// (used as page roots) both carry the synthetic layout/spacing/cols
// props but have no exported layout-kind field — it's SetLayout(…). Dialog
// uses the same props via its layout-host overrides.
func applyLayoutProps(h layoutHost, props map[string]interface{}) {
	spacing := layoutSpacingPx(props)
	lk := stringProp(props, "layout", "None")
	switch lk {
	case "Vertical":
		h.SetLayout(layout.NewVerticalLayout(spacing))
	case "Horizontal":
		h.SetLayout(layout.NewHorizontalLayout(spacing))
	case "Grid":
		if _, ok := props["minCol"]; ok {
			h.SetLayout(layout.NewAutoGridLayout(layoutSpacePx(props, "minCol", 220), spacing, spacing))
		} else {
			h.SetLayout(layout.NewGridLayout(intProp(props, "cols", 2), spacing, spacing))
		}
	case "Wrap":
		h.SetLayout(layout.NewWrapLayout(spacing, spacing))
	case "Stack":
		h.SetLayout(layout.NewStackLayout())
	}
	if lk != "Stack" {
		if ca := alignPropValue(props); ca != core.AlignStretch {
			h.SetLayoutCrossAlign(ca)
		}
	}
}

// layoutSpacingPx resolves the "spacing" prop to a pixel count, accepting either a
// raw integer or a theme.SpaceValue string ("space:<mult>" or a bare "<px>",
// resolved against the active theme). Lets a layout gap bind to the spacing base.
func layoutSpacingPx(props map[string]interface{}) int {
	return layoutSpacePx(props, "spacing", 8)
}

// layoutSpacePx is layoutSpacingPx for any prop key (the gap, the auto-fit
// grid's "minCol"), with def as the value of an absent or unreadable prop.
func layoutSpacePx(props map[string]interface{}, key string, def int) int {
	if s, ok := props[key].(string); ok {
		if v, ok := theme.ParseSpaceValue(s); ok {
			return v.Resolve(theme.Active().Tokens)
		}
	}
	return intProp(props, key, def)
}

// layoutSpacingExpr returns the Go expression for a layout constructor's spacing
// argument: a bare integer for a raw value, or theme.Active().Tokens.Space(<mult>)
// for a base-unit binding — which follows the theme in the built app exactly as it
// does on the live canvas.
func layoutSpacingExpr(props map[string]interface{}) string {
	return layoutSpaceExpr(props, "spacing", 8)
}

// layoutSpaceExpr is layoutSpacingExpr for any prop key.
func layoutSpaceExpr(props map[string]interface{}, key string, def int) string {
	if s, ok := props[key].(string); ok {
		if v, ok := theme.ParseSpaceValue(s); ok {
			if v.Raw {
				// Authored raw pixels — the off-scale escape hatch stays literal.
				return strconv.Itoa(v.Px)
			}
			if v.Name != "" {
				// An authored role re-emits as the same named call, never
				// converged to its bare multiple.
				return "theme.Active().Tokens.Space(theme." + v.Name + ")"
			}
			return spaceCallExpr(v.Units)
		}
	}
	// Legacy numeric prop: converge onto a scale rung when one resolves to
	// the same pixels, so saved files carry the theme-following form instead
	// of a magic literal; genuinely off-scale values stay raw.
	px := layoutSpacePx(props, key, def)
	if v, ok := wholeUnitSpace(px); ok {
		return spaceCallExpr(v.Units)
	}
	return strconv.Itoa(px)
}

// wholeUnitSpace is px as a whole number of base units — 8 at base 4 is
// Space(2), 20 is Space(5). 0 (the no-gap sentinel) and a pixel count that is
// not a multiple of the base stay literal: converging a half or quarter unit
// would rewrite an authored integer into a fraction.
func wholeUnitSpace(px int) (theme.SpaceValue, bool) {
	unit := theme.Active().Tokens.Space(1)
	if px <= 0 || unit <= 0 || px%unit != 0 {
		return theme.SpaceValue{}, false
	}
	return theme.UnitsSpace(float64(px / unit)), true
}

// spaceCallExpr renders the theme-following spacing expression for mult base
// units — the sanctioned emitted form for on-scale spacing (CLAUDE.md §5:
// geometry is a Space multiple, never a bare pixel literal).
func spaceCallExpr(units float64) string {
	return fmt.Sprintf("theme.Active().Tokens.Space(%s)", strconv.FormatFloat(units, 'g', -1, 64))
}

// spaceArgName returns the grid-unit constant name when e is the named
// spacing-authoring form `theme.<Name>` — the argument of a
// `theme.Active().Tokens.Space(theme.GapUnitTight)` call — with Name in
// glimmer's theme.SpaceUnitNames table. ok is false for any other shape,
// including a selector whose name is not in the table. The qualifier is the
// package name garnish files use; like every other theme reference in this
// file (isSelectorType, colorRefCallArg) it is matched literally.
func spaceArgName(e ast.Expr) (string, bool) {
	sel, ok := e.(*ast.SelectorExpr)
	if !ok {
		return "", false
	}
	id, ok := sel.X.(*ast.Ident)
	if !ok || id.Name != "theme" {
		return "", false
	}
	if _, ok := theme.SpaceUnitByName(sel.Sel.Name); !ok {
		return "", false
	}
	return sel.Sel.Name, true
}

// layoutSpacingFromArg reads a layout constructor's spacing argument back to a prop
// value: a theme.Active().Tokens.Space(<mult>) call → a "space:<mult>" string; an
// integer literal → the int (the legacy raw form). ok is false otherwise.
func layoutSpacingFromArg(e ast.Expr) (interface{}, bool) {
	if call, ok := e.(*ast.CallExpr); ok {
		if selName(call.Fun) == "Space" && len(call.Args) == 1 {
			if name, ok := spaceArgName(call.Args[0]); ok {
				// A named role reads back as its persisted form
				// ("space:<Name>"); uniformLayoutSpacing compares the
				// strings and the emitter writes the name back, so a
				// role is never converged to its bare multiple.
				v, _ := theme.NamedSpace(name)
				return v.String(), true
			}
			if lit, ok := call.Args[0].(*ast.BasicLit); ok {
				return "space:" + lit.Value, true
			}
		}
		return nil, false
	}
	if n, err := intLit(e); err == nil {
		// Legacy literal gap: a whole multiple of the base unit converges onto
		// the theme-following Space form, which is what the next save emits, so
		// the fixed point holds; any other integer stays the raw int (the
		// escape hatch) and is emitted as one.
		if v, ok := wholeUnitSpace(n); ok {
			return v.String(), true
		}
		return n, true
	}
	return nil, false
}

// uniformLayoutSpacing reads a two-gap layout's (x, y) arguments as the one
// spacing prop the emitter writes for both. ok is false when either gap does
// not read back or the two differ, since the prop cannot hold them.
func uniformLayoutSpacing(args []ast.Expr) (interface{}, bool) {
	if len(args) != 2 {
		return nil, false
	}
	x, ok := layoutSpacingFromArg(args[0])
	if !ok {
		return nil, false
	}
	y, ok := layoutSpacingFromArg(args[1])
	if !ok || fmt.Sprint(x) != fmt.Sprint(y) {
		return nil, false
	}
	return x, true
}

// alignPropValue reads "cross_align" from props and maps it to core.Align.
// Returns AlignStretch (the default) for any unrecognised or absent value.
func alignPropValue(props map[string]interface{}) core.Align {
	switch stringProp(props, "cross_align", "Stretch") {
	case "Start":
		return core.AlignStart
	case "Center":
		return core.AlignCenter
	case "End":
		return core.AlignEnd
	default:
		return core.AlignStretch
	}
}

// --- Emit ------------------------------------------------------------------

// Emit returns the Go source lines that reconstruct a node bound to a
// variable derived from id: a `id := pkg.NewType(id)` line, then one line
// per non-zero registry field, then the per-widget special-prop lines,
// then style/hints. `needs` reports which extra imports the lines need
// (image/color, the material icon package). varName is the local
// variable name to bind to (callers pick it; usually a sanitised id).
//
// Equivalent to EmitInPackage with no target-package hint; project widgets
// will emit their default qualified form. gowrite uses EmitInPackage so
// self-package constructors emit bare.
func Emit(typeName, varName, id string, props map[string]interface{}) (lines []string, needsColor, needsMaterial bool) {
	return EmitInPackage(typeName, varName, id, "", props)
}

// ProjectWidgetCtorExpr returns the Go expression that constructs the project
// widget named typeName — "pages.NewTicketDetail()" cross-package, or the bare
// "NewTicketDetail()" when targetPkg is the widget's own package (Go forbids
// self-imports). ok is false when typeName isn't a registered project widget.
//
// It reuses the widget's EmitGoCall (the same qualifier logic Emit uses) by
// asking it for an assignment to a sentinel var, then stripping the "<v> := "
// prefix. Used by gowrite to emit an "open dialog" wire body that builds the
// dialog page inline (`<ctor>().OpenIn(root)`).
func ProjectWidgetCtorExpr(typeName, targetPkg string) (string, bool) {
	pw, ok := lookupProjectWidget(typeName)
	if !ok || pw.EmitGoCall == nil {
		return "", false
	}
	const sentinel = "__pwctor__"
	line := pw.EmitGoCall(sentinel, "", targetPkg)
	prefix := sentinel + " := "
	if !strings.HasPrefix(line, prefix) {
		return "", false
	}
	return strings.TrimSpace(line[len(prefix):]), true
}

// EmitInPackage is Emit aware of the file's target package. When a project
// widget's own package equals targetPkg, its EmitGoCall drops the package
// qualifier (Go disallows self-imports). For non-project widgets the
// targetPkg has no effect — those always use their fixed glimmer subpkg.
func EmitInPackage(typeName, varName, id, targetPkg string, props map[string]interface{}) (lines []string, needsColor, needsMaterial bool) {
	// Project widgets: the constructor line, and SetVisible(false) when
	// declared hidden (props["Visible"] is the bool false, from a declared
	// SetVisible(false)). Shown is the default and emits nothing.
	if pw, ok := lookupProjectWidget(typeName); ok && pw.EmitGoCall != nil {
		lines := []string{pw.EmitGoCall(varName, id, targetPkg)}
		if v, ok := props["Visible"].(bool); ok && !v {
			lines = append(lines, fmt.Sprintf("%s.SetVisible(false)", varName))
		}
		for _, axis := range []struct {
			prop, method string
		}{
			{"StackAlignH", "SetStackAlignH"},
			{"StackAlignV", "SetStackAlignV"},
		} {
			if v := stringProp(props, axis.prop, ""); v != "" && v != "Stretch" {
				lines = append(lines, fmt.Sprintf("%s.%s(core.StackAlign%s)", varName, axis.method, v))
			}
		}
		return lines, false, false
	}
	// A document that predates the icon fields still carries the retired
	// "icon" / "iconPos" pair; fold it onto IconName / EndIconName so the
	// emitted source uses the field form and the legacy keys die on save.
	migrateIconProps(typeName, props)
	pkg, ctorName, ctorArgsGo, ctorFields := emitCtor(typeName, id, props)
	if ctorName == "" {
		return nil, false, false
	}
	// A node read from a shape constructor (NewCircularProgress) is written
	// with it again, and the field it sets is not repeated (shape_ctor.go).
	shapeField := ""
	if sc, ok := keptShapeCtor(ctorName, props); ok {
		ctorName, shapeField = sc.Name, sc.Field
	}
	// A glimmer-native glimmer file (one living IN the widget's own package,
	// e.g. inputs/color_picker_dialog.glimmer.go) references its own package's
	// constructors unqualified — Go forbids a self-import. Drop the qualifier
	// when the widget's package is the file's package; consumer files (pages/
	// widgets) never match a glimmer qualifier, so they keep the prefix.
	if pkg == targetPkg {
		lines = append(lines, fmt.Sprintf("%s := %s(%s)", varName, ctorName, ctorArgsGo))
	} else {
		lines = append(lines, fmt.Sprintf("%s := %s.%s(%s)", varName, pkg, ctorName, ctorArgsGo))
	}

	// A selected variant applies through catalog.ApplyVariant so a BUILT app gets
	// the variant's style half AND its field overrides — a bare `w.Variant = …`
	// assignment applies neither. Emitted right after construction so any
	// explicit field edits below still win over the variant's own defaults.
	variantName, _ := props["VariantName"].(string)
	if variantName != "" {
		lines = append(lines, fmt.Sprintf("catalog.ApplyVariant(%s, %s, %s)",
			varName, strconv.Quote(catalogBaseName(typeName)), strconv.Quote(variantName)))
	}

	// Per-widget special props that aren't registry fields.
	sp, spColor, spMaterial := emitSpecialProps(typeName, varName, props)
	lines = append(lines, sp...)
	needsColor = needsColor || spColor
	needsMaterial = needsMaterial || spMaterial

	// Tier 1 BaseWidget bools (Focusable, Resizable) — emit when present.
	// We honor explicit `false` (e.g. FileExplorer.Resizable defaults to
	// true at construction, so dropping the override would change behavior).
	for _, f := range widgetschema.BaseWidgetSchema.ConfigFields {
		if f.GoType != "bool" {
			continue
		}
		raw, present := props[f.Name]
		if !present {
			continue
		}
		b, ok := raw.(bool)
		if !ok {
			continue
		}
		lines = append(lines, fmt.Sprintf("%s.%s = %t", varName, f.Name, b))
	}
	// Method-backed BaseWidget fields (Shape) are written as SetX(lit); a zero
	// value yields no literal and so no line.
	for _, f := range widgetschema.BaseWidgetSchema.ConfigFields {
		if !f.MethodBacked {
			continue
		}
		raw, present := props[f.Name]
		if !present {
			continue
		}
		if lit, _, ok := fieldToGoLit(f, raw); ok && lit != "" && !isZeroEnumLit(f, lit) {
			lines = append(lines, fmt.Sprintf("%s.Set%s(%s)", varName, f.Name, lit))
		}
	}

	// Registry fields. Skip a field whose value rode in on the constructor
	// call — an enum extra arg (Splitter.Orientation, etc.), or a property
	// emitCtor wrote into the call (a Checkbox's Options, a Notice's Body)
	// — so it isn't emitted twice.
	ctorField, _ := ctorEnumArgField(typeName)
	// ctorSupplied is the set of registry fields the constructor call above
	// already carries. It comes from emitCtor, the same code that wrote the
	// call, so the field pass can never disagree with the constructor about
	// which property the call consumed.
	ctorSupplied := map[string]bool{}
	for _, name := range ctorFields {
		ctorSupplied[name] = true
	}
	// defaultWidget is built once on demand to read the defaults an explicit
	// zero value overrides — the constructor's, with the variant applied, since
	// the variant line is emitted first and the field lines after it. A bool
	// whose default is true (Alert.Open), an int whose default is not 0
	// (ButtonGroup.Active), or a string with a non-empty default
	// must emit its explicit zero, which scalarToGoLit otherwise drops. Without
	// this the user's "Open = false" never reaches disk.
	var defaultWidget core.Widget
	defaultBuilt := false
	fieldDefault := func(f widgetschema.Field) (interface{}, bool) {
		if !defaultBuilt {
			defaultWidget = Construct(typeName, id, nil)
			if defaultWidget != nil && variantName != "" {
				_ = glimcat.ApplyVariant(defaultWidget, catalogBaseName(typeName), variantName)
			}
			defaultBuilt = true
		}
		if defaultWidget == nil || f.Get == nil {
			return nil, false
		}
		return f.Get(defaultWidget), true
	}
	// Badge.SetCount also selects the BadgeCount variant, and the reader
	// reads SetCount back as Count plus that variant. Write the variant
	// with the count so a save-read-save cycle is a fixed point.
	if typeName == "*inputs.Badge" {
		if c, has := props["Count"]; has && fmt.Sprint(c) != "0" {
			if _, hasV := props["Variant"]; !hasV {
				np := make(map[string]interface{}, len(props)+1)
				for k, v := range props {
					np[k] = v
				}
				np["Variant"] = "BadgeCount"
				props = np
			}
		}
	}
	if schema, ok := widgetschema.WidgetRegistry[typeName]; ok {
		for _, f := range schema.ConfigFields {
			if f.Name == ctorField || f.Name == shapeField {
				continue
			}
			// LayoutKind is a layout host's engine kind: emitSpecialProps above
			// already emits the coupled SetLayout/spacing/cols/cross-align from the
			// same props. Emitting it generically would duplicate the engine (with
			// the SetLayoutKind default spacing, losing the authored spacing).
			if f.Name == "LayoutKind" {
				continue
			}
			// VariantName is applied via the catalog.ApplyVariant line above, not
			// a bare field assignment; the legacy Variant enum is superseded once
			// a variant name is set (unified selection routes through VariantName).
			if f.Name == "VariantName" {
				continue
			}
			if f.Name == "Variant" && variantName != "" {
				continue
			}
			// A property the constructor call above already carries is written
			// exactly once — as the constructor argument, never again as a
			// field or setter line. The set is driven by the constructor
			// (ctorSupplied, from emitCtor), not by a list of widget names
			// here: it covers a Button's text, an Accordion's Title, a
			// Notice's Body and a Checkbox's Options alike, while a property
			// the constructor does not take (an Avatar's Label, a Menu's
			// Items, a ButtonGroup's members) still emits as a field
			// line exactly as before.
			if ctorSupplied[f.Name] {
				continue
			}
			// A rail's rest state rides the ButtonGroup special case below
			// (SetSwitchOn picks a Switch pair's segment, SetActive a
			// Segmented rail's); don't also emit them as method-backed
			// field lines. A SegmentedMulti rail's checked set is not
			// persisted (no garnish screen needs one).
			if typeName == "*inputs.ButtonGroup" && (f.Name == "SwitchOn" || f.Name == "Active" || f.Name == "CheckedIndices") {
				continue
			}
			raw, present := props[f.Name]
			if !present {
				continue
			}
			// A zero scalar is what fieldToGoLit drops. That's right when the
			// default is also zero, but a field whose default is not (Alert.Open
			// true, a selection index of -1) must round-trip an explicit zero or
			// the reload restores the default.
			if zero, isZero := explicitZeroLit(f, raw); isZero {
				if def, known := fieldDefault(f); known && def != nil && !reflect.ValueOf(def).IsZero() {
					if writesSetter(f) {
						lines = append(lines, fmt.Sprintf("%s.Set%s(%s)", varName, f.Name, zero))
					} else {
						lines = append(lines, fmt.Sprintf("%s.%s = %s", varName, f.Name, zero))
					}
				}
				continue
			}
			lit, ncol, ok := fieldToGoLit(f, raw)
			if !ok || lit == "" {
				// Guarded, not trusted: every save path calls InvalidValues
				// first and refuses a document it reports, so a present value
				// reaching this skip is one InvalidValues failed to report.
				// Add that case to the validator (invalid_values.go), never a
				// second check here. TestReadThenSaveDoesNotDrop and
				// TestValidValuesStillSave (gowrite) pin the pairing.
				continue
			}
			if writesSetter(f) {
				lines = append(lines, fmt.Sprintf("%s.Set%s(%s)", varName, f.Name, lit))
			} else {
				lines = append(lines, fmt.Sprintf("%s.%s = %s", varName, f.Name, lit))
			}
			needsColor = needsColor || ncol
		}
	}

	// Custom text style (Label / Button) — emit before style so the field
	// assignment sits with the widget's other field assignments.
	if line, ok := emitTextAttr(typeName, varName, props); ok {
		lines = append(lines, line)
	}
	// Button per-state style overrides (NormalStyle / HoverStyle / …).
	if sl, ncol := emitButtonStateStyles(typeName, varName, props); len(sl) > 0 {
		lines = append(lines, sl...)
		needsColor = needsColor || ncol
	}
	// Style / hints.
	if sl, ncol := emitStyleProps(varName, props); len(sl) > 0 {
		lines = append(lines, sl...)
		needsColor = needsColor || ncol
	}
	lines = append(lines, emitHintsProps(varName, props)...)
	return lines, needsColor, needsMaterial
}

// emitTextAttr renders props["textAttr"] as a `varName.TextAttr =
// &render.TextAttr{…}` assignment for Label / Button. Returns ("", false)
// when the widget isn't text-bearing or carries no custom text style.
func emitTextAttr(typeName, varName string, props map[string]interface{}) (string, bool) {
	switch typeName {
	case "*inputs.Label", "*inputs.Button", "*inputs.Link":
	default:
		return "", false
	}
	tm, _ := props["textAttr"].(map[string]interface{})
	if len(tm) == 0 {
		return "", false
	}
	var fields []string
	for _, k := range []struct{ key, field string }{
		{"proportional", "Proportional"}, {"bold", "Bold"},
		{"italic", "Italic"}, {"underline", "Underline"},
	} {
		if b, ok := tm[k.key].(bool); ok && b {
			fields = append(fields, k.field+": true")
		}
	}
	if fam, ok := tm["family"].(string); ok && fam != "" {
		fields = append(fields, "Family: render.Family"+fam)
	}
	if n, ok := styleInt(tm, "fontSize"); ok {
		fields = append(fields, "FontSize: "+strconv.Itoa(n))
	}
	if n, ok := styleInt(tm, "weight"); ok {
		fields = append(fields, "Weight: "+strconv.Itoa(n))
	}
	if len(fields) == 0 {
		return "", false
	}
	return fmt.Sprintf("%s.TextAttr = &render.TextAttr{%s}", varName, strings.Join(fields, ", ")), true
}

// emitRecvVar is the receiver variable name of the Build() currently being
// emitted, set by gowrite for the span of one Build emission (see
// SetEmitReceiver). An IDPrefix child id emits as <emitRecvVar>.ID()+"-suffix"
// so a per-use composite's children stay relative to whichever instance is
// being built. Emission is single-threaded per Build, so a package variable
// scoped by the caller is sufficient; it is empty outside a Build emit, in
// which case a prefixed id degrades to a plain literal (never a broken expr).
var emitRecvVar string

// SetEmitReceiver scopes IDPrefix resolution to recvVar for the current Build
// emission; call the returned func to restore the previous receiver.
func SetEmitReceiver(recvVar string) (restore func()) {
	prev := emitRecvVar
	emitRecvVar = recvVar
	return func() { emitRecvVar = prev }
}

// idExpr renders a constructor's id argument: a plain literal, or for an
// IDPrefix id the concatenation <recv>.ID()+"-suffix" (the round-trip inverse
// of idArgAt).
func idExpr(id string) string {
	if strings.HasPrefix(id, IDPrefix) && emitRecvVar != "" {
		return emitRecvVar + ".ID()+" + strconv.Quote(strings.TrimPrefix(id, IDPrefix))
	}
	return strconv.Quote(id)
}

// emitCtor returns the package alias, constructor name, the comma-joined Go
// arg expressions (id literal + defaults for extras) for typeName, and the
// registry field names whose values those extra args carry — a Button's
// Text, an Accordion's Title, a Notice's Body, a Checkbox's Options. The
// field-line pass skips exactly those fields so a constructor-supplied
// property is written once, as the argument. ctorName is "" when the type
// has no registered constructor.
func emitCtor(typeName, id string, props map[string]interface{}) (pkg, ctorName, argsGo string, ctorFields []string) {
	// typeName is "*pkg.Type"; derive pkg and Type, ctor is "New"+Type.
	t := strings.TrimPrefix(typeName, "*")
	dot := strings.IndexByte(t, '.')
	if dot < 0 {
		return "", "", "", nil
	}
	pkg, base := t[:dot], t[dot+1:]
	if _, ok := widgetschema.Constructors[typeName]; !ok {
		// Catalog-only widgets — Editor, GoEditor, and anything else the
		// widgetschema generator excludes (see cmd/genwidgetschema/main.go
		// scanPackages comments) — still need to round-trip. Without this
		// fallback the save path would degrade to "no Go output" and
		// downstream code would silently emit core.NewBaseWidget instead,
		// leaving a blank node in place of the dropped widget.
		if pkg2, ctor2, args2, ok := catalogEmitCtor(typeName, id); ok {
			return pkg2, ctor2, args2, nil
		}
		return "", "", "", nil
	}
	args := []string{idExpr(id)}
	if ctorArgs, ok := props[CtorArgsKey].(string); ok && ctorArgs != "" {
		// A constructor argument no reader case models, kept verbatim (see
		// captureUnmodelledCtorArgs): write it back instead of the default.
		args = append(args, ctorArgs)
	} else {
		switch typeName {
		// Constructors whose extra arg carries a meaningful prop: pass the prop
		// value so a freshly-emitted file already has the right text/options.
		case "*inputs.Button", "*inputs.Label", "*inputs.Link", "*inputs.Chip":
			// Prefer the inspector's CamelCase "Text" value (set, possibly to "",
			// after any edit) over the lowercase "text" key seeded on parse, so a
			// CLEARED text reaches the constructor. The per-field emit drops an
			// empty (zero) string, so without this the stale parsed text would
			// survive the round-trip.
			text := stringProp(props, "text", ctorTextDefault(typeName))
			if v, ok := props["Text"].(string); ok {
				text = v
			}
			args = append(args, strconv.Quote(text))
			ctorFields = []string{"Text"}
		case "*inputs.Accordion":
			args = append(args, strconv.Quote(stringProp(props, "Title", "")))
			ctorFields = []string{"Title"}
		case "*inputs.Notice":
			// NewNotice(id, text): the 2nd arg is the Body; it rides the ctor
			// (the field-line pass skips Body) so the text survives a save.
			args = append(args, strconv.Quote(stringProp(props, "Body", "")))
			ctorFields = []string{"Body"}
		case "*inputs.ComboBox", "*inputs.Checkbox", "*inputs.RadioButton":
			args = append(args, goStringSliceLit(stringsFromAny(props["Options"])))
			ctorFields = []string{"Options"}
		default:
			if fld, ok := ctorEnumArgField(typeName); ok {
				// The extra arg is an enum that's also an exported field
				// (Splitter.Orientation, Editor.Flavor, ButtonGroup.Variant):
				// emit the const name when the prop is set, else 0. The const lives
				// in the ENUM's package, not the widget's — ButtonGroup (inputs)
				// takes a theme.ButtonVariant, so it must emit theme.ButtonTab, not
				// inputs.ButtonTab. Derive the qualifier from the field's GoType.
				if name, _ := props[fld].(string); name != "" {
					args = append(args, enumArgQualifier(typeName, fld, pkg)+"."+name)
				} else {
					args = append(args, "0")
				}
			} else if extra := widgetschema.CtorExtraArgs[typeName]; extra != "" {
				// Generated default (0 for enums, nil for slices, "" for
				// strings) — the registry / special-prop pass sets real values.
				args = append(args, extra)
			}
		}
	}
	return pkg, "New" + base, strings.Join(args, ", "), ctorFields
}

// catalogEmitCtor handles emit for widgets that live only in the glimmer
// catalog (Editor, GoEditor, …) — the widgetschema generator excludes
// them but they still need to round-trip when a user drops one on a
// canvas. Reads Constructor + Qualifier from the catalog entry and
// special-cases the few constructors whose real signature takes more
// than `(id string)` so the emitted call compiles. Returns ok=false
// when typeName isn't in the catalog at all (caller's path emits "").
func catalogEmitCtor(typeName, id string) (pkg, ctorName, argsGo string, ok bool) {
	short := strings.TrimPrefix(typeName, "*")
	if i := strings.LastIndex(short, "."); i >= 0 {
		short = short[i+1:]
	}
	w, found := glimcat.Get(short)
	if !found || w.Constructor == "" || w.Qualifier == "" {
		return "", "", "", false
	}
	args := []string{idExpr(id)}
	// editors.NewEditor(id, flavor) — flavor=nil defaults to PlainText
	// inside the constructor. The catalog's New uses the same default;
	// emit matches it so a freshly-dropped Editor saves and reloads
	// without losing its identity.
	if typeName == "*editors.Editor" {
		args = append(args, "nil")
	}
	return w.Qualifier, w.Constructor, strings.Join(args, ", "), true
}

// ctorEnumArgField returns the registry field name that a widget's single
// extra constructor arg duplicates, when that arg is an enum that's also
// an exported field. For these, the round-trip carries the value through
// the ctor arg (not a separate assignment), so Emit must put it there and
// the registry-field pass must skip it.
func ctorEnumArgField(typeName string) (string, bool) {
	switch typeName {
	case "*inputs.Splitter":
		return "Orientation", true
	case "*inputs.ButtonGroup":
		return "Variant", true
	}
	return "", false
}

// enumArgQualifier returns the package selector for a ctor enum arg — the enum
// type's OWN package, read from the field's GoType (e.g. "theme" for
// theme.ButtonVariant), not the widget's package. Splitter.Orientation happens
// to live in the widget's package so the two coincide; ButtonGroup.Variant does
// not (inputs widget, theme enum), which is why the widget-package form emitted
// the non-compiling inputs.ButtonTab. Falls back to fallbackPkg when the field
// or a package-qualified GoType can't be resolved.
func enumArgQualifier(typeName, field, fallbackPkg string) string {
	schema, ok := widgetschema.WidgetRegistry[typeName]
	if !ok {
		return fallbackPkg
	}
	for _, f := range schema.ConfigFields {
		if f.Name != field {
			continue
		}
		t := strings.TrimPrefix(f.GoType, "*")
		if i := strings.IndexByte(t, '.'); i >= 0 {
			return t[:i]
		}
		return fallbackPkg
	}
	return fallbackPkg
}

func ctorTextPropName(typeName string) string {
	switch typeName {
	case "*inputs.Button", "*inputs.Label", "*inputs.Link":
		return "text" // historic lowercase key for the ctor-text arg
	case "*inputs.Accordion":
		return "Title"
	}
	return "text"
}

func ctorTextDefault(typeName string) string {
	switch typeName {
	case "*inputs.Button":
		return "Button"
	case "*inputs.Label":
		return "Label"
	case "*inputs.Link":
		return "Link"
	case "*inputs.Chip":
		return "Chip"
	}
	return ""
}

// emitSpecialProps emits lines for the no-field properties (layout,
// command, active, root, icon). Mirrors applySpecialProps.
func emitSpecialProps(typeName, varName string, props map[string]interface{}) (lines []string, needsColor, needsMaterial bool) {
	switch typeName {
	case "*inputs.Container", "*core.BaseWidget", "*dialogs.Dialog", "*inputs.Accordion":
		spacing := layoutSpacingExpr(props)
		lkind := stringProp(props, "layout", "None")
		switch lkind {
		case "Vertical":
			lines = append(lines, fmt.Sprintf("%s.SetLayout(layout.NewVerticalLayout(%s))", varName, spacing))
		case "Horizontal":
			lines = append(lines, fmt.Sprintf("%s.SetLayout(layout.NewHorizontalLayout(%s))", varName, spacing))
		case "Grid":
			if _, ok := props["minCol"]; ok {
				lines = append(lines, fmt.Sprintf("%s.SetLayout(layout.NewAutoGridLayout(%s, %s, %s))", varName, layoutSpaceExpr(props, "minCol", 220), spacing, spacing))
			} else {
				lines = append(lines, fmt.Sprintf("%s.SetLayout(layout.NewGridLayout(%d, %s, %s))", varName, intProp(props, "cols", 2), spacing, spacing))
			}
		case "Wrap":
			lines = append(lines, fmt.Sprintf("%s.SetLayout(layout.NewWrapLayout(%s, %s))", varName, spacing, spacing))
		case "Stack":
			lines = append(lines, fmt.Sprintf("%s.SetLayout(layout.NewStackLayout())", varName))
		}
		if (lkind == "Vertical" || lkind == "Horizontal") && stringProp(props, "cross_align", "Stretch") != "Stretch" {
			lines = append(lines, fmt.Sprintf("%s.SetLayoutCrossAlign(core.Align%s)", varName, stringProp(props, "cross_align", "Stretch")))
		}
	case "*inputs.StackedWidget":
		if a := intProp(props, "active", 0); a != 0 {
			lines = append(lines, fmt.Sprintf("%s.Active = %d", varName, a))
		}
	case "*inputs.AppShell":
		// The AppShell chrome is a named variant (Props["VariantName"]), which
		// the variant line above already applied through catalog.ApplyVariant —
		// the schema field behind it (Nav) is skipped by the field pass, so no
		// second chrome line is emitted here.
	case "*inputs.Button":
		for _, name := range clickFuncNames(props) {
			lines = append(lines, fmt.Sprintf("%s.SubscribeClicked(%s)", varName, name))
		}
	case "*inputs.FAB":
		// The extended (pill) label rides the private extended field behind
		// SetLabel — there is no schema field for it — so it emits as an
		// explicit SetLabel call from the synthetic extendedLabel prop (see
		// parseSpecialMethod/applySpecialProps). Omitted when empty so a
		// freshly-dropped FAB stays clean.
		if s := stringProp(props, "extendedLabel", ""); s != "" {
			lines = append(lines, fmt.Sprintf("%s.SetLabel(%s)", varName, strconv.Quote(s)))
		}
	case "*inputs.ButtonGroup":
		// One member per "members" entry, in order. A plain label-only
		// member is a bare `bg.AddButton("id", "Label")` statement; a member
		// with an icon or onClick captures the returned *Button into a local
		// `<bg>_b<i>` and follows with `.SetStartIcon(...)` /
		// `.SubscribeClicked(...)`. The per-member id derives from the group
		// id so goread can re-parse without storing it. goread/sourcetrip
		// fold these calls back into the "members" prop.
		members := buttonGroupMembers(props)
		for i, m := range members {
			childID := ButtonGroupChildID(varName, i)
			add := fmt.Sprintf("%s.AddButton(%s, %s)", varName, strconv.Quote(childID), strconv.Quote(m.Label))
			if m.Icon == "" && m.OnClick == "" {
				lines = append(lines, add)
				continue
			}
			memberVar := fmt.Sprintf("%s_b%d", varName, i)
			lines = append(lines, fmt.Sprintf("%s := %s", memberVar, add))
			if m.Icon != "" {
				lines = append(lines, fmt.Sprintf("%s.SetStartIcon(%s)", memberVar, strconv.Quote(m.Icon)))
			}
			if m.OnClick != "" {
				lines = append(lines, fmt.Sprintf("%s.SubscribeClicked(%s)", memberVar, m.OnClick))
			}
		}
		// Switch rails (see NewSwitchGroup) drive selection imperatively:
		// SetSwitchOn picks a segment rather than stamping members. Emit
		// only when present so ordinary groups stay untouched.
		if on, ok := props["SwitchOn"].(bool); ok {
			lines = append(lines, fmt.Sprintf("%s.SetSwitchOn(%t)", varName, on))
		}
		// A Segmented rail's rest state round-trips as SetActive(n) after
		// the members. A 2-member Switch pair keeps the SetSwitchOn form
		// above and never emits SetActive. A SegmentedMulti rail's initial
		// checked set is not persisted (no garnish screen needs one):
		// CheckedIndices stays a runtime-only prop.
		if vn, _ := props["VariantName"].(string); !(vn == "Switch" && len(members) == 2) {
			if n, ok := intFromAny(props["Active"]); ok && n >= 0 {
				lines = append(lines, fmt.Sprintf("%s.SetActive(%d)", varName, n))
			}
		}
	case "*files.FileExplorer":
		if root := stringProp(props, "root", ""); root != "" {
			lines = append(lines, fmt.Sprintf("%s.SetRoot(%s)", varName, strconv.Quote(root)))
		}
	case "*inputs.Tree", "*inputs.Table", "*inputs.List":
		// Columns: one SetColumns call with a []inputs.TreeColumn composite
		// literal. Omitted when the tree has no column override (default
		// column from the constructor is preserved).
		if cols := asIfaceSlice(props["Columns"]); len(cols) > 0 {
			lines = append(lines, emitSetColumnsLine(varName, cols))
		}
		// Rows: one SetRoot call with a (recursive) &inputs.TreeNode{}
		// composite literal whose Children are the rows. The synthetic root
		// is a holder — labelled "Items" + expanded so a bare Tree shows
		// something sensible; Table/List hide the root anyway. Omitted when
		// there are no rows so a freshly-dropped widget stays clean.
		if rows := asIfaceSlice(props["Rows"]); len(rows) > 0 {
			lines = append(lines, fmt.Sprintf("%s.SetRoot(&inputs.TreeNode{Label: %q, Expanded: true, Children: %s})",
				varName, "Items", emitTreeNodeChildren(rows)))
		}
	case "*inputs.Kanban":
		// Lanes: one SetColumns call with a []inputs.KanbanColumn composite
		// literal. Omitted when the board declares no lanes (a bound board's
		// dataset lanes arrive at bind time instead).
		if lanes := asIfaceSlice(props["Lanes"]); len(lanes) > 0 {
			lines = append(lines, emitKanbanLanesLine(varName, lanes))
		}
	case "*charts.Chart":
		// Static frames: one SetFrames call with data.NewFrame literals.
		// Omitted when the chart carries no literal series (a bound
		// chart's frames arrive at bind time instead).
		if frames := asIfaceSlice(props["Frames"]); len(frames) > 0 {
			if lit, ok := emitChartFramesLit(frames); ok {
				lines = append(lines, fmt.Sprintf("%s.SetFrames(%s)", varName, lit))
			}
		}
	case "*inputs.Label":
		// Read-only text selection. A standalone label defaults selectable —
		// the catalog's DefaultProps seeds Selectable=true on a fresh drop — so
		// emitted apps let the user select/copy label text. There is no
		// inspector control on purpose; opting a label out is this one line in
		// code (SetSelectable(false)), which round-trips. Emit only when the
		// prop is present so labels predating the default stay untouched.
		if sel, ok := props["Selectable"].(bool); ok {
			lines = append(lines, fmt.Sprintf("%s.SetSelectable(%t)", varName, sel))
		}
	case "*inputs.Card":
		// A Card's Selectable makes it an option (click-reporting, hover
		// chrome) — a plain bool field, distinct from a Label's read-only
		// text selection which rides SetSelectable. Emit only the true form;
		// false is the default and stays out of the source.
		if sel, ok := props["Selectable"].(bool); ok && sel {
			lines = append(lines, fmt.Sprintf("%s.Selectable = true", varName))
		}
	case "*editors.Editor", "*golang.GoEditor":
		// Static document content. Source is method-derived (not a
		// generated-schema struct field), so it emits as an explicit load
		// call after construction — and after the catalog.ApplyVariant
		// line above, so the source parses through the selected flavor.
		// Omitted when empty so a freshly-dropped editor stays clean.
		if src := stringProp(props, "Source", ""); src != "" {
			lines = append(lines, fmt.Sprintf("%s.SetSource(%s)", varName, strconv.Quote(src)))
		}
	}
	// Stack alignment is a per-child property for StackLayout containers.
	// "Stretch" (the default) emits nothing; other values emit the
	// SetStackAlignH/V calls, mirroring cross_align/SetVisible handling.
	for _, axis := range []struct {
		prop, method string
	}{
		{"StackAlignH", "SetStackAlignH"},
		{"StackAlignV", "SetStackAlignV"},
	} {
		if v := stringProp(props, axis.prop, ""); v != "" && v != "Stretch" {
			lines = append(lines, fmt.Sprintf("%s.%s(core.StackAlign%s)", varName, axis.method, v))
		}
	}
	// Visible is the common field every widget has (catalog.CommonFields). A
	// hidden instance emits the one line that hides it; shown is the default
	// and emits nothing, so pages that never touch it stay byte-identical.
	// The canvas never applies it — a hidden widget must stay selectable in
	// the designer.
	if v, ok := props["Visible"].(bool); ok && !v {
		lines = append(lines, fmt.Sprintf("%s.SetVisible(false)", varName))
	}
	return lines, needsColor, needsMaterial
}

// --- Parse -----------------------------------------------------------------

// SetterCall is one statement following a constructor call in a Build()
// function: `var.Field = expr` (IsAssign) or `var.Method(args…)`.
type SetterCall struct {
	Name     string
	Args     []ast.Expr
	IsAssign bool
	Pos      token.Position
}

// DropReason names why Parse skipped a Build() statement. Every reason is a
// statement the re-emit will not reproduce — a designer save would delete it.
type DropReason string

const (
	// DropUnknownField: an assignment to a name no schema field, method-backed
	// field, or special assign recognises.
	DropUnknownField DropReason = "unknown-field"
	// DropBadValue: the field is known but the argument literal is unreadable
	// (wrong shape for the field's type).
	DropBadValue DropReason = "unparsable-value"
	// DropUnknownCall: a method call parseSpecialMethod does not handle.
	DropUnknownCall DropReason = "unknown-call"
	// DropUnmodelledWire: a bare-ident Subscribe* call (not Button's
	// SubscribeClicked, which accumulates onClick). closure-form subscribes
	// become wires upstream and never reach Parse; the bare-ident form has no
	// wire model, so it is dropped by design — rewrite it in closure form or
	// wire it on the Connect tab.
	DropUnmodelledWire DropReason = "unmodelled-wire"
	// DropUnmodelledCtorArg: a constructor argument after the id that no reader
	// case models and that differs from the generated default
	// (widgetschema.CtorExtraArgs). The source text is kept under CtorArgsKey
	// so the re-emit writes it back verbatim instead of the zero value.
	DropUnmodelledCtorArg DropReason = "unmodelled-ctor-arg"
	// DropUnresolvedWire: a closure-form Subscribe whose sender or receiver
	// is not a materialised Build() node (built outside Build, or a
	// ButtonGroup member alias). Recorded by goread's wire-resolution pass,
	// not by Parse.
	DropUnresolvedWire DropReason = "unresolved-wire"
	// DropProjectCardSetter: a setter on a project card other than
	// SetVisible(false). A project card is an opaque atom to the file
	// pipeline, so the setter is reported rather than vanishing.
	DropProjectCardSetter DropReason = "a project card is an opaque atom: only SetVisible(false) is kept"
)

// CtorArgsKey is the prop holding constructor argument source text no reader
// case models, kept verbatim (see captureUnmodelledCtorArgs) so emitCtor
// writes it back instead of the generated default. It lives here rather than
// next to TrailingCallsKey in opaque.go so the key stays in this plan's
// surface.
const CtorArgsKey = "ctorArgs"

// Drop is one Build() statement Parse skipped, with its source position so
// --explain can point at it.
type Drop struct {
	Pos    token.Position
	Stmt   string // "Field = …" or "Method(…)" shape, by statement kind
	Reason DropReason
}

// dropStmt renders a setter's statement shape for a Drop.
func dropStmt(s SetterCall) string {
	if s.IsAssign {
		return s.Name + " = …"
	}
	return s.Name + "(…)"
}

// Parse turns a constructor call plus its trailing setter statements into
// (id, props). typeName is the registered pointer-type name. The
// constructor's first arg is the id; remaining args and the setters map
// back to props via the registry (and the per-widget special hooks).
// Unrecognised setters are silently dropped — .glimmer.go files are
// regeneratable, so a best-effort parse is acceptable here. Callers that
// need to know what was skipped use ParseWithDrops.
func Parse(typeName string, call *ast.CallExpr, setters []SetterCall) (id string, props map[string]interface{}, err error) {
	id, props, _, err = ParseWithDrops(typeName, call, setters)
	return id, props, err
}

// shellEdgeSetters names the synthetic assigns goread injects on a child of an
// AppShell (see parseSpecialAssign): where it sits and what its destination
// shows.
var shellEdgeSetters = map[string]bool{"shellArea": true, "pageTitle": true, "pageIcon": true, "pageBadge": true}

// ParseWithDrops is Parse plus the statements it skipped, in source order.
// A non-empty drops list with a nil error is the precise "compiles, renders,
// vanishes on save" case --explain exists to surface.
func ParseWithDrops(typeName string, call *ast.CallExpr, setters []SetterCall) (id string, props map[string]interface{}, drops []Drop, err error) {
	props = map[string]interface{}{}
	// Project widgets: New<Name>() takes no args; the id is whatever the
	// constructor seeds (e.g. NewWorkflow() seeds "workflow"). Build the
	// widget once to read its ID rather than synthesising one — that keeps
	// the parsed document's ID stable across round-trips with the live
	// widget tree. A project card is an opaque atom to the file pipeline:
	// only SetVisible(false) is kept (props["Visible"] = false, so the
	// re-emit writes the line back); SetVisible(true) is recognised and
	// records nothing. Every other setter is reported as a drop instead of
	// vanishing.
	if pw, ok := lookupProjectWidget(typeName); ok {
		var id string
		// A project widget whose constructor takes an explicit id —
		// New<Name>("id"), e.g. garnish's ColorPair — carries its id as the
		// first string arg, just like a glimmer widget. Read it directly so
		// distinct instances stay distinct across a round-trip.
		if s, e := idArgAt(call, 0); e == nil && s != "" {
			id = s
		} else if pw.Build != nil {
			// Otherwise the no-arg New<Name>() seeds its own id
			// (NewWorkflow() → "workflow"); build once to read it rather
			// than synthesising one.
			if w := pw.Build(""); w != nil {
				id = w.ID()
			} else {
				id = "project_" + typeName
			}
		} else {
			id = "project_" + typeName
		}
		for _, s := range setters {
			// The AppShell edge facts goread injects (the area a child sits
			// in, its page title, icon and badge) belong to the edge, not to
			// the card, so a card keeps them.
			if shellEdgeSetters[s.Name] && parseSpecialAssign(typeName, s, props) {
				continue
			}
			if s.Name == "SetVisible" && len(s.Args) == 1 {
				if b, e := boolLit(s.Args[0]); e == nil {
					if !b {
						props["Visible"] = false
					}
					continue
				}
			}
			if (s.Name == "SetStackAlignH" || s.Name == "SetStackAlignV") && len(s.Args) == 1 {
				prop := "StackAlignH"
				if s.Name == "SetStackAlignV" {
					prop = "StackAlignV"
				}
				raw := selName(s.Args[0])
				if strings.HasPrefix(raw, "StackAlign") {
					val := strings.TrimPrefix(raw, "StackAlign")
					if val == "Stretch" {
						delete(props, prop)
					} else {
						props[prop] = val
					}
					continue
				}
			}
			drops = append(drops, Drop{Pos: s.Pos, Stmt: dropStmt(s), Reason: DropProjectCardSetter})
		}
		return id, props, drops, nil
	}
	id, err = idArgAt(call, 0)
	if err != nil {
		return "", nil, nil, err
	}
	// Extra ctor args.
	switch typeName {
	case "*inputs.Button", "*inputs.Label", "*inputs.Link", "*inputs.Chip":
		// NewChip(id, label) carries its text like Button/Label — the 2nd arg
		// is the chip label. Captured here (under the historic "text" key) so a
		// round-trip re-emits it into the constructor instead of dropping it to
		// the CtorExtraArgs "" default, which blanked the chip on save.
		if s, e := stringArgAt(call, 1); e == nil {
			props[ctorTextPropName(typeName)] = s
		}
	case "*inputs.Accordion":
		if s, e := stringArgAt(call, 1); e == nil {
			props["Title"] = s
		}
	case "*inputs.Notice":
		// NewNotice(id, text): the 2nd arg is the Body.
		if s, e := stringArgAt(call, 1); e == nil {
			props["Body"] = s
		}
	case "*inputs.ComboBox", "*inputs.Checkbox", "*inputs.RadioButton", "*inputs.SelectableList":
		if len(call.Args) > 1 {
			if lit, ok := call.Args[1].(*ast.CompositeLit); ok {
				// An empty literal is no options at all: leaving the key out
				// keeps `NewComboBox(id, nil)` and `NewComboBox(id, []string{})`
				// one document.
				if opts := parseStringSliceLit(lit); len(opts) > 0 {
					props["Options"] = opts
				}
			}
		}
	case "*inputs.Avatar":
		// NewAvatar(id, label): the 2nd arg is the initials/label text. It
		// maps to the registry-backed "Label" field, so the writer emits it
		// back as a `av.Label = …` assignment — round-tripping the value the
		// generated CtorExtraArgs default ("") would otherwise discard.
		if s, e := stringArgAt(call, 1); e == nil {
			props["Label"] = s
		}
	case "*inputs.Pagination":
		// NewPagination(id, count): the 2nd arg is the page Count, a
		// registry-backed field. Captured here so it isn't dropped to the
		// CtorExtraArgs default (0); the writer re-emits it as pg.Count = …
		if len(call.Args) > 1 {
			if n, e := intLit(call.Args[1]); e == nil {
				props["Count"] = n
			}
		}
	case "*inputs.FAB":
		// NewFAB(id, icon): the 2nd arg is the glyph name, a registry-backed
		// field (Button.Label.IconName). Captured here so the generic field
		// pass emits it back as fab.IconName = "…" the way Avatar's Label
		// does, instead of dropping it to the CtorExtraArgs "" default.
		if s, e := stringArgAt(call, 1); e == nil {
			props["IconName"] = s
		}
	case "*inputs.ToolTip":
		// NewToolTip(id, text): the 2nd arg is the tip text, a schema field,
		// so the generic field pass emits it back as tip.Text = "…".
		if s, e := stringArgAt(call, 1); e == nil {
			props["Text"] = s
		}
	case "*uml.EditableLabel":
		// NewEditableLabel(id, text): the 2nd arg is the label text (a
		// method-backed schema field), emitted back as el.SetText("…").
		if s, e := stringArgAt(call, 1); e == nil {
			props["Text"] = s
		}
	case "*inputs.Menu":
		// NewMenu(id, items): the 2nd arg is the Items slice. When it parses
		// as a modellable slice literal the generic field pass emits it back
		// as menu.Items = […]; anything else (a func-valued OnClick, a shared
		// var) is left unset so the generic unmodelled-ctor-arg rule below
		// keeps the source text verbatim instead of replacing it with nil.
		if len(call.Args) > 1 {
			if lit, ok := call.Args[1].(*ast.CompositeLit); ok {
				if schema, ok := widgetschema.WidgetRegistry[typeName]; ok {
					for _, f := range schema.ConfigFields {
						if f.Name == "Items" {
							if items, ok := parseTreeSliceLit(f, lit); ok {
								props["Items"] = items
							}
							break
						}
					}
				}
			}
		}
	case "*inputs.Alert":
		// Pre-removal NewAlert(id, severity, body) carried the tone
		// positionally. A 3-arg call is the old form: fold the middle arg
		// into props["Severity"] (a selector const name or a raw iota
		// ordinal) so the tone migration below preserves it instead of
		// dropping it. A 2-arg call is the new form — the 2nd arg is the
		// body string, carried by the generic pass.
		if len(call.Args) > 2 {
			if name := selName(call.Args[1]); name != "" {
				props["Severity"] = name
			} else if n, e := intLit(call.Args[1]); e == nil {
				if sev, ok := alertToneForOrdinal(n); ok {
					props["Severity"] = sev
				}
			}
		}
	default:
		if fld, ok := ctorEnumArgField(typeName); ok && len(call.Args) > 1 {
			if name := selName(call.Args[1]); name != "" {
				props[fld] = name // enum const name, e.g. "SplitterVertical"
			}
		}
	}
	// Constructor arguments the reader does not model are kept verbatim
	// instead of being replaced by the zero value on save.
	captureUnmodelledCtorArgs(typeName, call, props, &drops)

	schema := widgetschema.WidgetRegistry[typeName]
	fieldByName := map[string]widgetschema.Field{}
	for _, f := range schema.ConfigFields {
		fieldByName[f.Name] = f
	}
	// Tier 1 BaseWidget bool fields (Focusable, Resizable) — assignable on
	// any widget via the promoted field.
	baseBoolFields := map[string]bool{}
	for _, f := range widgetschema.BaseWidgetSchema.ConfigFields {
		if f.GoType == "bool" {
			baseBoolFields[f.Name] = true
		}
	}
	baseMethodFields := map[string]widgetschema.Field{}
	for _, f := range widgetschema.BaseWidgetSchema.ConfigFields {
		if f.MethodBacked {
			baseMethodFields["Set"+f.Name] = f
		}
	}
	// Field renames (consumer-local fieldRenames): an old .glimmer.go may
	// assign a field by its former name (Label.Variant → Typography,
	// Button.StartIcon → IconName, Button.EndIcon → EndIconName). Remap the
	// source name to the current one before the schema lookup, so the value
	// lands under the live key instead of being dropped as unknown.
	var renames map[string]string
	renames = fieldRenames[catalogBaseName(typeName)]
	renamed := func(name string) string {
		if nn, ok := renames[name]; ok {
			return nn
		}
		return name
	}

	for _, s := range setters {
		drop := func(reason DropReason) {
			drops = append(drops, Drop{Pos: s.Pos, Stmt: dropStmt(s), Reason: reason})
		}
		if s.IsAssign {
			if parseSpecialAssign(typeName, s, props) {
				continue
			}
			if baseBoolFields[s.Name] && len(s.Args) == 1 {
				if b, e := boolLit(s.Args[0]); e == nil {
					props[s.Name] = b
				} else {
					drop(DropBadValue)
				}
				continue
			}
			name := renamed(s.Name)
			f, ok := fieldByName[name]
			if !ok || len(s.Args) != 1 {
				// Pre-removal Alert sources assign Severity, which is no longer
				// a schema field: capture the const for the tone migration below
				// instead of dropping it, so the tone survives the load.
				if !ok && catalogBaseName(typeName) == "Alert" && s.Name == "Severity" && len(s.Args) == 1 {
					if sev := selName(s.Args[0]); sev != "" {
						props["Severity"] = sev
					}
					continue
				}
				drop(DropUnknownField)
				continue
			}
			if v, ok := goExprToPropValue(f, s.Args[0]); ok {
				props[name] = v
			} else {
				drop(DropBadValue)
			}
			continue
		}
		// Method call. A field is written as its setter when it has no
		// public form or its type has a qualifying Set<Name> (writesSetter),
		// and both spellings read into the same prop. SetX(v) calls that map
		// to a known method-backed config field are treated like an X = v assignment so widgets
		// whose fields are method-backed round-trip without dropping
		// their props. A legacy method form renamed onto a real field
		// (Button.SetStartIcon → IconName, Button.SetEndIcon → EndIconName)
		// stores the same way even when
		// the field itself is not method-backed: the field round-trips
		// on its own, so dropping the call would delete user data on
		// save. When the value won't parse, the special-method
		// hooks still get their chance (SetColumns' literal shape is an
		// example: the generic value parser can't read it, the Tree
		// hook can); only when both miss is the statement a drop.
		handled := false
		if strings.HasPrefix(s.Name, "Set") && len(s.Args) == 1 {
			trimmed := strings.TrimPrefix(s.Name, "Set")
			field := renamed(trimmed)
			if f, ok := fieldByName[field]; ok && (f.MethodBacked || field != trimmed) {
				if v, ok := goExprToPropValue(f, s.Args[0]); ok {
					props[field] = v
					handled = true
				} else if parseSpecialMethod(typeName, s, props) {
					handled = true
				} else {
					drop(DropBadValue)
					handled = true
				}
			} else if ok && f.CallSetter != nil {
				// A field with a public form and a setter: the writer
				// writes the setter (writesSetter), so read it as the
				// field; the widget hook keeps priority.
				if parseSpecialMethod(typeName, s, props) {
					handled = true
				} else if v, ok := goExprToPropValue(f, s.Args[0]); ok {
					props[field] = v
					handled = true
				} else {
					drop(DropBadValue)
					handled = true
				}
			}
		}
		if !handled {
			if f, ok := baseMethodFields[s.Name]; ok && len(s.Args) == 1 {
				if v, ok := goExprToPropValue(f, s.Args[0]); ok {
					props[f.Name] = v
				} else {
					drop(DropBadValue)
				}
				continue
			}
			if parseSpecialMethod(typeName, s, props) {
				continue
			}
			// A bare-ident Subscribe* that reaches here has no wire model
			// (closure-form subscribes become wires upstream; Button's
			// SubscribeClicked accumulates onClick above). Report it apart
			// from plain unknown calls — the fix is a rewrite, not a
			// spelling check.
			if strings.HasPrefix(s.Name, "Subscribe") {
				drop(DropUnmodelledWire)
				continue
			}
			drop(DropUnknownCall)
		}
	}

	// Alert tone migration: sources saved before the Severity removal carry
	// props["Severity"] and/or a legacy surface selector. Fold both into the
	// unified tone variant name before the generic Variant convergence below,
	// which no longer resolves the retired surface names.
	migrateAlertToneVariant(typeName, props)

	dropZeroDefaults(typeName, id, props)

	// Legacy convergence: an old .glimmer.go set `w.Variant = theme.ButtonOutlined`
	// (parsed above into props["Variant"] as the enum const name). Map it to the
	// unified VariantName so the node routes through catalog.ApplyVariant on the
	// next emit and shows up in the merged inspector picker. Badge keeps its
	// widget-local Variant enum as a field (SetCount writes BadgeCount and the
	// designer draws the number from the two field lines), so it never
	// converges to the "Count" catalog variant.
	if _, hasName := props["VariantName"]; !hasName && catalogBaseName(typeName) != "Badge" {
		if enumConst, ok := props["Variant"].(string); ok {
			if name, ok := variantNameForEnumConst(typeName, enumConst); ok {
				props["VariantName"] = name
				delete(props, "Variant")
			}
		}
	}
	return id, props, drops, nil
}

// ctorArgsModelled reports whether this widget's extra constructor arguments
// were already captured by ParseWithDrops' constructor-argument switch (or
// the enum-arg path), so the generic unmodelled-ctor-arg rule leaves them
// alone. Menu is conditional: its reader case only models a parseable slice
// literal — anything else falls through to the generic verbatim rule.
func ctorArgsModelled(typeName string, props map[string]interface{}) bool {
	switch typeName {
	case "*inputs.Button", "*inputs.Label", "*inputs.Link", "*inputs.Chip",
		"*inputs.Accordion", "*inputs.Notice",
		"*inputs.ComboBox", "*inputs.Checkbox", "*inputs.RadioButton",
		"*inputs.SelectableList",
		"*inputs.Avatar", "*inputs.Pagination", "*inputs.Alert",
		"*inputs.FAB", "*inputs.ToolTip", "*uml.EditableLabel":
		return true
	case "*inputs.Menu":
		_, ok := props["Items"]
		return ok
	}
	if _, ok := ctorEnumArgField(typeName); ok {
		return true
	}
	switch typeName {
	case "*editors.Editor", "*golang.GoEditor":
		// The flavor arg is the sanctioned nil: catalogEmitCtor writes it and
		// the constructor defaults it to PlainText, so modelling it would
		// newly report every Editor file.
		return true
	case "*inputs.ButtonGroup":
		// The extra arg is either the Variant enum (read by the enum-arg
		// path) or the NewSwitchGroup preset labels, which goread consumes
		// into synthetic addButton setters (goread.go's NewSwitchGroup block)
		// before Parse ever sees them.
		return true
	}
	return false
}

// captureUnmodelledCtorArgs keeps constructor arguments the reader does not
// model instead of replacing them with the zero value on save: when the
// printed source of the arguments after the id differs from the generated
// default (widgetschema.CtorExtraArgs), the text is stored under CtorArgsKey
// for emitCtor to write back, and reported as an unmodelled-ctor-arg drop so
// --explain and the staged-page gate name it. A default argument stores and
// reports nothing. goread's carry pass matches drops back to setter
// statements by position (findDropped matches setters only), so a
// constructor-argument drop is never carried a second time.
func captureUnmodelledCtorArgs(typeName string, call *ast.CallExpr, props map[string]interface{}, drops *[]Drop) {
	if len(call.Args) <= 1 {
		return
	}
	if ctorArgsModelled(typeName, props) {
		return
	}
	printed := printCtorArgs(call.Args[1:])
	if printed == "" {
		return
	}
	if printed == widgetschema.CtorExtraArgs[typeName] {
		return
	}
	props[CtorArgsKey] = printed
	*drops = append(*drops, Drop{Stmt: ctorDropStmt(call, typeName), Reason: DropUnmodelledCtorArg})
}

// printCtorArgs renders constructor argument expressions as their Go source
// form, joined as an argument list — the text emitCtor writes back. "" when
// an argument cannot be rendered.
func printCtorArgs(args []ast.Expr) string {
	fset := token.NewFileSet()
	parts := make([]string, 0, len(args))
	for _, a := range args {
		var buf bytes.Buffer
		if err := printer.Fprint(&buf, fset, a); err != nil {
			return ""
		}
		parts = append(parts, strings.TrimSpace(buf.String()))
	}
	return strings.Join(parts, ", ")
}

// ctorDropStmt names a dropped constructor-argument statement for --explain:
// `NewMenu(…) argument`, after the source's own constructor spelling.
func ctorDropStmt(call *ast.CallExpr, typeName string) string {
	name := selName(call.Fun)
	if name == "" {
		t := strings.TrimPrefix(typeName, "*")
		if i := strings.LastIndex(t, "."); i >= 0 {
			t = t[i+1:]
		}
		name = "New" + t
	}
	return name + "(…) argument"
}

// variantNameForEnumConst maps a typed Variant enum const name ("ButtonOutlined")
// to its unified variant name ("Outlined") for typeName's base widget, so a
// legacy `w.SetVariant(enum)` converges onto props["VariantName"]. ok=false when
// typeName has no matching registered variant.
//
// Two matchers, tried in order:
//   - fast path: the const is <BaseName><VariantName> (ChipFilled, TreeList) —
//     strip the base name.
//   - general path: the widget reuses another type's enum, so the const prefix
//     isn't the base name (RadioRing on RadioButton, ButtonFilled on ButtonGroup,
//     TabVariantStandard on TabView). The variant name is registered as the
//     const's CamelCase suffix, so match the longest registered variant name that
//     is a suffix of the const at a word boundary (the preceding char is not
//     upper-case, so "Filled" matches "ButtonFilled" but never mid-word).
func variantNameForEnumConst(typeName, enumConst string) (string, bool) {
	base := catalogBaseName(typeName)
	variants := glimcat.Variants(base)

	if name := strings.TrimPrefix(enumConst, base); name != enumConst && name != "" {
		for _, v := range variants {
			if v == name {
				return name, true
			}
		}
	}

	best := ""
	for _, v := range variants {
		if len(v) >= len(enumConst) || !strings.HasSuffix(enumConst, v) {
			continue
		}
		if b := enumConst[len(enumConst)-len(v)-1]; b >= 'A' && b <= 'Z' {
			continue // suffix starts mid-word, not a CamelCase boundary
		}
		if len(v) > len(best) {
			best = v
		}
	}
	if best != "" {
		return best, true
	}
	return "", false
}

// alertLegacyVariantNames are the retired Alert surface names a saved design
// may carry as props["VariantName"] — the pre-removal built-ins.
var alertLegacyVariantNames = map[string]bool{"Standard": true, "Outlined": true, "Filled": true}

// migrateAlertToneVariant folds the pre-removal Alert authoring form into the
// unified tone variant name ("Warning", "Error Filled", …):
//   - props["Severity"] ("AlertWarning", captured from a `Severity = …`
//     assignment or a 3-arg NewAlert ctor) selects the tone;
//   - a legacy surface selector — props["Variant"] ("AlertFilled") or a
//     retired props["VariantName"] ("Standard"/"Outlined"/"Filled") —
//     selects the surface.
//
// A props["VariantName"] already on the unified form (or a custom variant)
// wins outright: legacy keys are stale and only deleted. A legacy "Variant"
// surface folds into a VariantName only when no custom Accent is pinned —
// otherwise the Accent already carries the tone and the enum still means
// "surface", so it is left for the normal field pass. Idempotent: props
// without a legacy key pass through untouched, so live rebuilds are safe.
func migrateAlertToneVariant(typeName string, props map[string]interface{}) {
	if props == nil || catalogBaseName(typeName) != "Alert" {
		return
	}
	if vn, ok := props["VariantName"].(string); ok && !alertLegacyVariantNames[vn] {
		delete(props, "Severity")
		delete(props, "Variant")
		return
	}
	sev, hasSev := props["Severity"].(string)
	surface := ""
	if vn, ok := props["VariantName"].(string); ok {
		surface = alertLegacySurface(vn)
	}
	if surface == "" {
		if v, ok := props["Variant"].(string); ok {
			surface = alertLegacySurface(v)
		}
	}
	if !hasSev && surface == "" {
		return
	}
	tone := "Info"
	if hasSev {
		if t, ok := alertToneForSeverityConst(sev); ok {
			tone = t
		}
	}
	// A pinned Accent already carries the tone (a post-removal composition of
	// a custom Accent with the surface enum): folding a bare legacy surface
	// around it would clobber the tone with the default, so the enum stays
	// for the normal field pass and only the stale Severity key goes.
	if !hasSev {
		if _, pinned := props["Accent"]; pinned {
			return
		}
	}
	props["VariantName"] = tone + surface
	delete(props, "Severity")
	delete(props, "Variant")
}

// alertLegacySurface maps a retired Alert surface selector to the tone-variant
// name suffix: "Outlined"/"AlertOutlined" → " Outlined",
// "Filled"/"AlertFilled" → " Filled", "Standard"/"AlertStandard"/anything
// else → "" (Standard is the bare tone name).
func alertLegacySurface(v string) string {
	switch strings.TrimPrefix(v, "Alert") {
	case "Outlined":
		return " Outlined"
	case "Filled":
		return " Filled"
	default:
		return ""
	}
}

// alertToneForSeverityConst maps a pre-removal Severity const name
// ("AlertWarning", tolerating the bare "Warning") to the tone variant name.
func alertToneForSeverityConst(sev string) (string, bool) {
	switch strings.TrimPrefix(sev, "Alert") {
	case "Success":
		return "Success", true
	case "Info":
		return "Info", true
	case "Warning":
		return "Warning", true
	case "Error":
		return "Error", true
	}
	return "", false
}

// alertToneForOrdinal maps a pre-removal AlertSeverity iota ordinal
// (Success=0, Info=1, Warning=2, Error=3) to its const name, for old
// NewAlert(id, 0, "") positional calls.
func alertToneForOrdinal(n int) (string, bool) {
	switch n {
	case 0:
		return "AlertSuccess", true
	case 1:
		return "AlertInfo", true
	case 2:
		return "AlertWarning", true
	case 3:
		return "AlertError", true
	}
	return "", false
}

// constructLegacyNotice builds the NotificationList — plus, for a lone
// Alert or Snackbar, one authored Notice — that a retired
// Alert/AlertGroup/Snackbar node migrates to. Returns nil for any other
// typeName so Construct falls through to its normal construction passes.
//
// AlertGroup's migrated NotificationList carries no children: Construct
// only ever sees one node's flat props map, never its NodeJSON.Children.
// A grouped Alert's own node has, by the time anything reaches Construct,
// already been retyped to a plain Notice by goread (see
// app/models/goread/notice_legacy.go) for any document that passed
// through a .glimmer.go source; a raw stored AlertGroup+Alert-children
// document that never did loses its members here, since there is no
// tree-level reshaping pass to run inside a single-node Construct call.
func constructLegacyNotice(typeName, id string, props map[string]interface{}) core.Widget {
	switch typeName {
	case "*inputs.Alert":
		nl := inputs.NewNotificationList(id)
		nl.SetLayout(inputs.NotificationListLayoutStack)
		// migrateAlertToneVariant (run by Construct just before this call)
		// already folded Severity/Variant into the combined VariantName
		// ("Warning", "Error Filled", …); split it back into Notice's
		// separate Severity and the list's separate Surface.
		tone, surface := "Info", "Standard"
		if vn, _ := props["VariantName"].(string); vn != "" {
			parts := strings.SplitN(vn, " ", 2)
			tone = parts[0]
			if len(parts) == 2 {
				surface = parts[1]
			}
		}
		if surface != "Standard" {
			nl.Surface = legacyNoticeSurfaceConst(surface)
		}
		if open, ok := props["Open"].(bool); ok {
			nl.Open = open
		}
		notice := inputs.NewNotice(id+"_notice", "")
		if s, ok := props["Title"].(string); ok {
			notice.Title = s
		}
		if s, ok := props["Body"].(string); ok {
			notice.Body = s
		}
		if s, ok := props["Icon"].(string); ok {
			notice.Icon = s
		}
		if s, ok := props["ActionLabel"].(string); ok {
			notice.ActionLabel = s
		}
		if v, ok := props["ShowCloseButton"].(bool); ok {
			notice.Dismissible = v
		}
		notice.Severity = legacyNoticeSeverityConst(tone)
		nl.AddNotice(notice)
		return nl
	case "*inputs.AlertGroup":
		nl := inputs.NewNotificationList(id)
		nl.SetLayout(inputs.NotificationListLayoutStack)
		if v, ok := props["MaxVisible"].(int); ok {
			nl.MaxVisible = v
		}
		if v, ok := props["Expanded"].(bool); ok {
			nl.Expanded = v
		}
		if v, ok := props["GapMult"].(int); ok {
			nl.GapMult = v
		}
		return nl
	case "*inputs.Snackbar":
		nl := inputs.NewNotificationList(id)
		nl.SetLayout(inputs.NotificationListLayoutToasts)
		// SnackbarStandard (the dark inverse bar, the zero value) maps to
		// NoticeInverse; SnackbarLight maps to NoticeStandard — mirroring
		// the Toasts / Toasts Light built-in variants exactly.
		nl.Surface = inputs.NoticeInverse
		if v, ok := props["Variant"].(string); ok && strings.TrimPrefix(v, "Snackbar") == "Light" {
			nl.Surface = inputs.NoticeStandard
		}
		if v, ok := props["Anchor"].(string); ok {
			if a, ok := legacySnackbarAnchorConst(v); ok {
				nl.Anchor = a
			}
		}
		if v, ok := props["AutoHideDuration"].(int); ok {
			nl.AutoHideDuration = v
		}
		if open, ok := props["Open"].(bool); ok {
			nl.Open = open
		}
		notice := inputs.NewNotice(id+"_notice", "")
		if s, ok := props["Message"].(string); ok {
			notice.Body = s
		}
		if s, ok := props["Body"].(string); ok {
			notice.Body = s
		}
		if s, ok := props["ActionLabel"].(string); ok {
			notice.ActionLabel = s
		}
		nl.AddNotice(notice)
		return nl
	}
	return nil
}

// legacyNoticeSeverityConst maps a split-out tone name ("Warning") to the
// matching NoticeSeverity const.
func legacyNoticeSeverityConst(tone string) inputs.NoticeSeverity {
	switch tone {
	case "Success":
		return inputs.NoticeSuccess
	case "Warning":
		return inputs.NoticeWarning
	case "Error":
		return inputs.NoticeError
	}
	return inputs.NoticeInfo
}

// legacyNoticeSurfaceConst maps a split-out surface name ("Filled") to the
// matching NoticeSurface const.
func legacyNoticeSurfaceConst(surface string) inputs.NoticeSurface {
	switch surface {
	case "Filled":
		return inputs.NoticeFilled
	case "Outlined":
		return inputs.NoticeOutlined
	}
	return inputs.NoticeStandard
}

// legacySnackbarAnchorConst maps a retired SnackbarAnchor const name
// ("SnackbarBottomLeft") to the matching NoticeAnchor const — the two
// enums name the same six positions.
func legacySnackbarAnchorConst(name string) (inputs.NoticeAnchor, bool) {
	switch strings.TrimPrefix(name, "Snackbar") {
	case "BottomCenter":
		return inputs.NoticeAnchorBottomCenter, true
	case "BottomLeft":
		return inputs.NoticeAnchorBottomLeft, true
	case "BottomRight":
		return inputs.NoticeAnchorBottomRight, true
	case "TopCenter":
		return inputs.NoticeAnchorTopCenter, true
	case "TopLeft":
		return inputs.NoticeAnchorTopLeft, true
	case "TopRight":
		return inputs.NoticeAnchorTopRight, true
	}
	return 0, false
}

// parseSpecialAssign handles assignments that map to a no-field prop
// (StackedWidget.Active → "active", Label.IconTint is ignored, etc.).
// Returns true if it consumed the assignment.
func parseSpecialAssign(typeName string, s SetterCall, props map[string]interface{}) bool {
	// shellArea is a synthetic assign goread injects on a child of an
	// AppShell's Brand/Header/Actions area, naming which area it lives in.
	if s.Name == "shellArea" && len(s.Args) == 1 {
		if v, e := stringLit(s.Args[0]); e == nil {
			props["shellArea"] = v
		}
		return true
	}
	// pageTitle / pageIcon are synthetic assigns goread injects on a child
	// of an AppShell added via AddPage.
	if s.Name == "pageTitle" && len(s.Args) == 1 {
		if v, e := stringLit(s.Args[0]); e == nil {
			props["pageTitle"] = v
		}
		return true
	}
	if s.Name == "pageIcon" && len(s.Args) == 1 {
		if v, e := stringLit(s.Args[0]); e == nil {
			props["pageIcon"] = v
		}
		return true
	}
	// pageBadge is a synthetic assign goread injects on an AppShell page for
	// shell.SetPageBadgeCount(i, n). A cleared (zero) badge leaves no prop.
	if s.Name == "pageBadge" && len(s.Args) == 1 {
		if n, e := intLit(s.Args[0]); e == nil && n > 0 {
			props["pageBadge"] = n
		} else {
			delete(props, "pageBadge")
		}
		return true
	}
	// menuBarTitle is a synthetic assign goread injects on a MenuBar child
	// for `mb.Add("File", child)`; it applies regardless of the child type.
	if s.Name == "menuBarTitle" && len(s.Args) == 1 {
		if v, e := stringLit(s.Args[0]); e == nil {
			props["menuBarTitle"] = v
		}
		return true
	}
	// stepLabel is the Stepper analog: goread injects it on a Stepper child for
	// `s.AddStep("Label", child)`, so the label round-trips with the child.
	if s.Name == "stepLabel" && len(s.Args) == 1 {
		if v, e := stringLit(s.Args[0]); e == nil {
			props["stepLabel"] = v
		}
		return true
	}
	// stepKey is the workflow-bound Stepper analog: goread injects it on the
	// idx-th child for `s.SetStepKey(i, "state-id")`, so the rail's key pins
	// round-trip with the child.
	if s.Name == "stepKey" && len(s.Args) == 1 {
		if v, e := stringLit(s.Args[0]); e == nil {
			props["stepKey"] = v
		}
		return true
	}
	// stepCompleted is the completion-state analog: goread injects it on
	// the idx-th child for `s.SetStepCompleted(i, done)`, so a completed
	// rail round-trips with the child. Only `true` is kept — false is the
	// default, and keeping it would re-emit a line the first write never
	// had, breaking write→read→write stability.
	if s.Name == "stepCompleted" && len(s.Args) == 1 {
		if b, e := boolLit(s.Args[0]); e == nil && b {
			props["stepCompleted"] = true
		}
		return true
	}
	// cardIndex is the RadioButton-Card analog: goread injects it on a card's
	// content child for `radio.AddCardChild(i, child)`, so the target option
	// index round-trips with the child (an int, unlike Stepper's string label).
	if s.Name == "cardIndex" && len(s.Args) == 1 {
		if n, e := intLit(s.Args[0]); e == nil {
			props["cardIndex"] = n
		}
		return true
	}
	// sectionPriority is the Toolbar analog: goread injects it on a bar
	// section child for `tb.SetSectionPriority(child, n)`, so the fold
	// priority round-trips with the child (negative pins the fixed head).
	if s.Name == "sectionPriority" && len(s.Args) == 1 {
		if n, e := intLit(s.Args[0]); e == nil {
			props["toolbarPriority"] = n
		}
		return true
	}
	// sectionCollapse is the fold-mode analog: goread injects it on a bar
	// section child for `tb.SetSectionCollapse(child, mode)`, so "spill"
	// vs "compact" round-trips with the child.
	if s.Name == "sectionCollapse" && len(s.Args) == 1 {
		if v, e := stringLit(s.Args[0]); e == nil && (v == "spill" || v == "compact") {
			props["toolbarCollapse"] = v
		}
		return true
	}
	// VariantName is the unified variant selector goread injects for a
	// catalog.ApplyVariant(w, base, name) call. Keep it for EVERY widget — not
	// only the few with a VariantName struct field (Button / Chip / Container /
	// FAB / RecordButton). A widget whose variant is a typed enum registered via
	// RegisterEnumVariants (RadioButton, Tree, ComboBox, ButtonGroup,
	// TabView) has no such field, so the generic schema-field
	// path below would drop this assign and strip the variant on save. applyVariant
	// applies it at runtime through catalog.ApplyVariant, and ApplyProps skips the
	// bare-field write, so a field-less widget round-trips its variant correctly.
	if s.Name == "VariantName" && len(s.Args) == 1 {
		if v, e := stringLit(s.Args[0]); e == nil {
			props["VariantName"] = v
		}
		return true
	}
	switch typeName {
	case "*inputs.Card":
		// A Card's Selectable makes the card an option (click-reporting,
		// hover chrome): a plain bool field, unlike a Label's read-only text
		// selection which rides SetSelectable. Emit only the true form —
		// false is the default.
		if s.Name == "Selectable" && len(s.Args) == 1 {
			if b, e := boolLit(s.Args[0]); e == nil {
				props["Selectable"] = b
			} else {
				return false
			}
			return true
		}
	case "*inputs.StackedWidget":
		if s.Name == "Active" && len(s.Args) == 1 {
			if n, e := intLit(s.Args[0]); e == nil {
				props["active"] = n
			}
			return true
		}
	case "*inputs.Label", "*inputs.Button", "*inputs.Link":
		if (s.Name == "Icon" || s.Name == "EndIcon") && len(s.Args) == 1 {
			// `material.Get("name", 24)` installs a resolved IMAGE in the slot;
			// the same glyph named on the sibling IconName / EndIconName field
			// resolves through the theme at draw time and is what the inspector
			// edits, so parse converges the two forms onto the name field.
			if name, ok := materialGetName(s.Args[0]); ok {
				props[s.Name+"Name"] = name
			}
			return true
		}
		if s.Name == "TextAttr" && len(s.Args) == 1 {
			if ta, ok := decodeTextAttrLit(s.Args[0]); ok {
				props["textAttr"] = ta
			}
			return true
		}
	case "*inputs.AppShell":
		// The chrome the source names as a variant (catalog.ApplyVariant
		// "AppShell" "Rail") is the node's VariantName, read by the generic
		// field path. A bare `shell.Nav = inputs.ShellRail` is the same fact
		// spelled as the enum field: it converges onto the variant name so a
		// hand-written or older shell file reads the same as an authored one.
		if s.Name == "Nav" && s.IsAssign && len(s.Args) == 1 {
			if name, ok := appShellVariantForNav(selName(s.Args[0])); ok {
				props["VariantName"] = name
				return true
			}
		}
		// SetNav(v) is the repainting setter of the same field: an unknown
		// const stays a reported drop rather than silently rewriting the chrome.
		if s.Name == "SetNav" && len(s.Args) == 1 {
			if _, ok := appShellVariantForNav(selName(s.Args[0])); ok {
				return true
			}
		}
	}
	return false
}

// appShellVariantForNav maps an inputs.ShellNav const name ("ShellRail",
// "ShellSearchHeader", …) onto the AppShell chrome variant it selects — the
// named variant glimmer registers for the same enum value ("Rail",
// "Search Header"). ok is false for anything else, so an unknown const is
// reported rather than silently rewriting the chrome.
func appShellVariantForNav(constName string) (string, bool) {
	if constName == "" {
		return "", false
	}
	for _, v := range glimcat.VariantsInfo("AppShell") {
		if v.Name == appShellNavVariantName(constName) {
			return v.Name, true
		}
	}
	return "", false
}

// appShellNavVariantName spells a ShellNav const name as its variant name:
// the leading "Shell" prefix off, the rest split on its capitals.
func appShellNavVariantName(constName string) string {
	body := strings.TrimPrefix(constName, "Shell")
	var b strings.Builder
	for i, r := range body {
		if r >= 'A' && r <= 'Z' {
			if i > 0 {
				b.WriteByte(' ')
			}
			b.WriteRune(r + 'a' - 'A')
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// decodeTextAttrLit decodes a `&render.TextAttr{Proportional: true, Family:
// render.FamilySans, FontSize: 17, Weight: 700}` literal into the textAttr
// sub-map (proportional/family/fontSize/weight/bold/italic/underline). Family
// is stored as the enum suffix ("Sans"/"Mono"/"Serif"). Returns (nil, false)
// when the expression isn't the expected &render.TextAttr{} literal.
func decodeTextAttrLit(e ast.Expr) (map[string]interface{}, bool) {
	un, ok := e.(*ast.UnaryExpr)
	if !ok || un.Op != token.AND {
		return nil, false
	}
	cl, ok := un.X.(*ast.CompositeLit)
	if !ok {
		return nil, false
	}
	if !isQualifiedType(cl.Type, "render", "TextAttr") &&
		!isQualifiedType(cl.Type, "glimmer", "TextAttr") {
		return nil, false
	}
	out := map[string]interface{}{}
	for _, el := range cl.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		key, ok := kv.Key.(*ast.Ident)
		if !ok {
			continue
		}
		switch key.Name {
		case "Proportional", "Bold", "Italic", "Underline":
			if b, e := boolLit(kv.Value); e == nil {
				out[lowerFirstS(key.Name)] = b
			}
		case "FontSize", "Weight":
			if n, e := intLit(kv.Value); e == nil {
				out[lowerFirstS(key.Name)] = n
			}
		case "Family":
			// render.FamilySans -> "Sans"
			out["family"] = strings.TrimPrefix(selName(kv.Value), "Family")
		}
	}
	if len(out) == 0 {
		return nil, false
	}
	return out, true
}

// lowerFirstS returns s with its first rune lower-cased (FontSize -> fontSize).
func lowerFirstS(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}

// isQualifiedType reports whether t is the type expression `pkg.Name`.
func isQualifiedType(t ast.Expr, pkg, name string) bool {
	sel, ok := t.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	return ok && id.Name == pkg && sel.Sel.Name == name
}

// appendTabSparseSlot pushes a single rail entry onto the tab-host sparse
// slices (tabKinds / tabLabels / tabIcons / tabBadges / tabActions), backfilling
// tabKinds with "tab" entries for any preceding labels that didn't yet
// carry a kind. Used by parseSpecialMethod when it sees addTabSpacer /
// addTabAction, so a sparse rail round-trips through goread → doc →
// gowrite without losing slot positions.
func appendTabSparseSlot(props map[string]interface{}, kind, label, action string) {
	labels, _ := props["tabLabels"].([]interface{})
	icons, _ := props["tabIcons"].([]interface{})
	kinds, _ := props["tabKinds"].([]interface{})
	actions, _ := props["tabActions"].([]interface{})
	// Backfill kinds to match the current label count with "tab" entries
	// — every label seen so far was emitted by addTabLabel and is by
	// definition a destination.
	for len(kinds) < len(labels) {
		kinds = append(kinds, "tab")
	}
	kinds = append(kinds, kind)
	labels = append(labels, label)
	// Keep tabIcons aligned with the rail so an icon set on a higher
	// rail index doesn't get attached to the wrong slot on save.
	for len(icons) < len(labels)-1 {
		icons = append(icons, "")
	}
	icons = append(icons, "")
	for len(actions) < len(labels)-1 {
		actions = append(actions, "")
	}
	actions = append(actions, action)
	props["tabLabels"] = labels
	props["tabKinds"] = kinds
	props["tabIcons"] = icons
	if badges, has := props["tabBadges"].([]interface{}); has {
		for len(badges) < len(labels)-1 {
			badges = append(badges, 0)
		}
		badges = append(badges, 0)
		props["tabBadges"] = badges
	}
	if action != "" {
		props["tabActions"] = actions
	} else if _, has := props["tabActions"]; has {
		// Once tabActions exists we keep it parallel so indices stay
		// aligned, even when the new slot itself has no handler.
		props["tabActions"] = actions
	}
}

// stringifyExpr renders an AST expression as its Go source form — used by
// the tab-action handler arg, which can be a bare identifier
// (`openSettings`), a method value (`p.openSettings`), or the literal
// `nil`. Returns "" when the expression can't be safely rendered.
func stringifyExpr(e ast.Expr) string {
	switch v := e.(type) {
	case *ast.Ident:
		return v.Name
	case *ast.SelectorExpr:
		if id, ok := v.X.(*ast.Ident); ok {
			return id.Name + "." + v.Sel.Name
		}
	}
	return ""
}

// parseSpecialMethod handles method calls that map to a no-field prop
// (Container.SetLayout → layout/spacing/cols, FileExplorer.SetRoot → root).
// Best-effort; reports whether the call is a recognised shape, so the caller
// can point at unrecognised calls instead of dropping them silently. Values
// inside a recognised shape stay best-effort (an unreadable literal records
// nothing but is still recognised).
func parseSpecialMethod(typeName string, s SetterCall, props map[string]interface{}) bool {
	// SetSelectable(bool) round-trips the read-only-text-selection default (and
	// any in-code opt-out) for a Label without surfacing an inspector control.
	// emitSpecialProps re-emits it from this prop. Selectable is deliberately
	// not a schema field, so this is the only place the call is recognised.
	if s.Name == "SetVisible" && len(s.Args) == 1 {
		if b, e := boolLit(s.Args[0]); e == nil {
			if !b {
				props["Visible"] = false
			}
			return true
		}
		return false
	}
	if (s.Name == "SetStackAlignH" || s.Name == "SetStackAlignV") && len(s.Args) == 1 {
		prop := "StackAlignH"
		if s.Name == "SetStackAlignV" {
			prop = "StackAlignV"
		}
		raw := selName(s.Args[0])
		if strings.HasPrefix(raw, "StackAlign") {
			val := strings.TrimPrefix(raw, "StackAlign")
			if val == "Stretch" {
				delete(props, prop)
			} else {
				props[prop] = val
			}
			return true
		}
		return false
	}
	if s.Name == "SetSelectable" && len(s.Args) == 1 {
		if b, e := boolLit(s.Args[0]); e == nil {
			props["Selectable"] = b
			return true
		}
		return false
	}
	// SetVariant(pkg.Const) is the method form of the Variant enum field
	// (e.g. b.SetVariant(theme.ButtonText)). goread's generic field path only
	// captures the assignment form (b.Variant = theme.ButtonText), so a
	// hand-authored setter call would otherwise be dropped on the next emit —
	// the "designer save strips button variants" bug. Record it as the enum
	// const name so the legacy convergence below routes it through VariantName →
	// catalog.ApplyVariant and it survives the round-trip.
	if s.Name == "SetVariant" && len(s.Args) == 1 {
		if sel, ok := s.Args[0].(*ast.SelectorExpr); ok {
			props["Variant"] = sel.Sel.Name
			return true
		}
		return false
	}
	// SetSwitchOn(bool) drives a switch-group rail (see NewSwitchGroup):
	// record it as the SwitchOn prop so the rail's rest state round-trips.
	// Scoped to ButtonGroup so an unrelated SetSwitchOn elsewhere still gaps.
	if typeName == "*inputs.ButtonGroup" && s.Name == "SetSwitchOn" && len(s.Args) == 1 {
		if b, e := boolLit(s.Args[0]); e == nil {
			props["SwitchOn"] = b
			return true
		}
		return false
	}
	// SetActive(int) drives a Segmented rail's rest state (see the emit
	// side): record it as the Active prop. Scoped to ButtonGroup so an
	// unrelated SetActive elsewhere still gaps. The generic method-backed
	// path usually records it first; this keeps the scoping explicit
	// beside SetSwitchOn.
	if typeName == "*inputs.ButtonGroup" && s.Name == "SetActive" && len(s.Args) == 1 {
		if n, e := intLit(s.Args[0]); e == nil {
			props["Active"] = n
			return true
		}
		return false
	}
	// addTabLabel is a synthetic method goread injects on a TabView /
	// SidebarTabs for each `AddTab("Label", child)`, in declaration order.
	// Spacer / action rail entries (goread's "addTabSpacer" / "addTabAction")
	// keep the slices aligned via the same append-by-one pattern; kinds is
	// only materialised once a non-tab entry shows up so a pure-tabs file
	// doesn't grow a redundant prop.
	if s.Name == "addTabLabel" && len(s.Args) == 1 {
		if v, e := stringLit(s.Args[0]); e == nil {
			labels, _ := props["tabLabels"].([]interface{})
			props["tabLabels"] = append(labels, v)
			if _, hasKinds := props["tabKinds"]; hasKinds {
				kinds, _ := props["tabKinds"].([]interface{})
				props["tabKinds"] = append(kinds, "tab")
			}
			return true
		}
		return false
	}
	if s.Name == "addTabSpacer" {
		appendTabSparseSlot(props, "spacer", "", "")
		return true
	}
	if s.Name == "addTabAction" && len(s.Args) == 2 {
		label, _ := stringLit(s.Args[0])
		handler := stringifyExpr(s.Args[1])
		if handler == "nil" {
			handler = ""
		}
		appendTabSparseSlot(props, "action", label, handler)
		return true
	}
	if s.Name == "addTabMenuAction" && len(s.Args) == 2 {
		// goread's synthetic setter for an AddMenuAction call. The items
		// are handled separately (goread synthesises a Container child
		// node for them); here we only record kind="action" + the label
		// at the rail level. tabActions stays empty for this slot — the
		// runtime handler is auto-built from the menu Container by
		// AddMenuAction.
		label, _ := stringLit(s.Args[0])
		appendTabSparseSlot(props, "action", label, "")
		return true
	}
	// ButtonGroup member accumulation. goread normalises both forms —
	//   bg.AddButton("id", "Label")
	//   b := bg.AddButton("id", "Label"); b.SetStartIcon("x"); b.SubscribeClicked(fn)
	// — into setters on the group: "addButton"(id, label) appends a member,
	// and "member:<Method>"(idx, args…) sets a field on member idx. The id
	// arg is discarded; it's re-derived from the group id on emit.
	if s.Name == "addButton" && len(s.Args) == 2 {
		if v, e := stringLit(s.Args[1]); e == nil {
			members := asIfaceSlice(props["members"])
			props["members"] = append(members, map[string]interface{}{"Label": v})
			return true
		}
		return false
	}
	if strings.HasPrefix(s.Name, "member:") {
		if len(s.Args) < 1 {
			return false
		}
		idx, e := intLit(s.Args[0])
		if e != nil {
			return false
		}
		members := asIfaceSlice(props["members"])
		if idx < 0 || idx >= len(members) {
			return false
		}
		m, _ := members[idx].(map[string]interface{})
		if m == nil {
			return false
		}
		switch strings.TrimPrefix(s.Name, "member:") {
		case "SetStartIcon":
			if len(s.Args) == 2 {
				if name, e := stringLit(s.Args[1]); e == nil {
					m["Icon"] = name
				}
			}
		case "SubscribeClicked":
			if len(s.Args) == 2 {
				if id, ok := s.Args[1].(*ast.Ident); ok && id.Name != "" {
					m["OnClick"] = id.Name
				}
			}
		}
		props["members"] = members
		return true
	}
	// SubscribeClicked(funcName) on a Button — accumulate the bare
	// identifier into onClick in declaration order. (We only round-trip
	// same-package func() targets, so the arg is a plain Ident.)
	if typeName == "*inputs.Button" && s.Name == "SubscribeClicked" && len(s.Args) == 1 {
		if id, ok := s.Args[0].(*ast.Ident); ok && id.Name != "" {
			fns, _ := props["onClick"].([]interface{})
			props["onClick"] = append(fns, id.Name)
			return true
		}
		return false
	}
	// SetTabBadgeCount(i, n) on a TabView / SidebarTabs — record the count
	// at slot i of the parallel tabBadges slice (sized to fit; trailing
	// zeros trimmed and the prop dropped when every count is 0, so a
	// cleared badge round-trips to no prop). gowrite emits one of these
	// after each AddTab line whose count is positive.
	if typeName == "*inputs.TabView" &&
		s.Name == "SetTabBadgeCount" && len(s.Args) == 2 {
		i, e1 := intLit(s.Args[0])
		n, e2 := intLit(s.Args[1])
		if e1 == nil && e2 == nil && i >= 0 {
			badges, _ := props["tabBadges"].([]interface{})
			for len(badges) <= i {
				badges = append(badges, 0)
			}
			badges[i] = n
			for len(badges) > 0 {
				if v, ok := badges[len(badges)-1].(int); !ok || v != 0 {
					break
				}
				badges = badges[:len(badges)-1]
			}
			if len(badges) == 0 {
				delete(props, "tabBadges")
			} else {
				props["tabBadges"] = badges
			}
			return true
		}
		return false
	}
	// SetTabIconByName(i, "name") on a TabView / SidebarTabs — record the
	// icon name at slot i of the parallel tabIcons slice (sized to fit, so
	// gaps stay as empty strings). gowrite emits one of these after each
	// AddTab line that has an icon.
	if typeName == "*inputs.TabView" &&
		s.Name == "SetTabIconByName" && len(s.Args) == 2 {
		i, e1 := intLit(s.Args[0])
		name, e2 := stringLit(s.Args[1])
		if e1 == nil && e2 == nil && i >= 0 {
			icons, _ := props["tabIcons"].([]interface{})
			for len(icons) <= i {
				icons = append(icons, "")
			}
			icons[i] = name
			props["tabIcons"] = icons
			return true
		}
		return false
	}
	// core.BaseWidget hint setters — apply to any widget. The sizing model is
	// SetFixedSize(w, h) (fixed dimension; 0 = auto on that axis) plus
	// SetStretch(h, v) (fill weight). When skipZero is set, a zero argument is
	// treated as "unset" so a fixed-on-one-axis call doesn't store a 0 override.
	hintSetter := func(keyA, keyB string, skipZero bool) {
		hm, _ := props[HintsKey].(map[string]interface{})
		if hm == nil {
			hm = map[string]interface{}{}
		}
		if len(s.Args) >= 1 {
			if n, e := intLit(s.Args[0]); e == nil && !(skipZero && n == 0) {
				hm[keyA] = n
			}
		}
		if keyB != "" && len(s.Args) >= 2 {
			if n, e := intLit(s.Args[1]); e == nil && !(skipZero && n == 0) {
				hm[keyB] = n
			}
		}
		if len(hm) > 0 {
			props[HintsKey] = hm
		}
	}
	switch s.Name {
	case "SetGridSpan":
		if len(s.Args) != 1 {
			return false
		}
		n := 0
		if selName(s.Args[0]) == "SpanFull" {
			n = -1
		} else if v, e := intLit(s.Args[0]); e == nil && v > 0 {
			n = v
		} else {
			return false
		}
		hm, _ := props[HintsKey].(map[string]interface{})
		if hm == nil {
			hm = map[string]interface{}{}
		}
		hm["span"] = n
		props[HintsKey] = hm
		return true
	case "SetStretch":
		// 0 weight means "no stretch" — identical to absent, and the inspector
		// drops 0 keys, so skip them here too for a stable round-trip.
		hintSetter("stretchH", "stretchV", true)
		return true
	case "SetFixedSize":
		hintSetter("fixedW", "fixedH", true)
		return true
	}
	switch typeName {
	case "*inputs.Container", "*core.BaseWidget", "*dialogs.Dialog", "*inputs.Accordion":
		if s.Name == "SetLayoutCrossAlign" && len(s.Args) == 1 {
			// core.AlignCenter → selName → "AlignCenter" → strip prefix → "Center"
			raw := selName(s.Args[0])
			if strings.HasPrefix(raw, "Align") {
				props["cross_align"] = strings.TrimPrefix(raw, "Align")
				return true
			}
			return false
		}
		if s.Name != "SetLayout" || len(s.Args) != 1 {
			return false
		}
		inner, ok := s.Args[0].(*ast.CallExpr)
		if !ok {
			return false
		}
		name := selName(inner.Fun)
		// The layout is modelled only when every argument reads back: a gap the
		// props cannot hold (`spacing()`, a local) or a grid whose two gaps
		// differ would otherwise be replaced by the default on the next save.
		// Unmodelled, the call is a drop that goread carries verbatim.
		switch name {
		case "NewVerticalLayout", "NewHorizontalLayout":
			if len(inner.Args) != 1 {
				return false
			}
			v, ok := layoutSpacingFromArg(inner.Args[0])
			if !ok {
				return false
			}
			props["spacing"] = v
			if name == "NewVerticalLayout" {
				props["layout"] = "Vertical"
			} else {
				props["layout"] = "Horizontal"
			}
			return true
		case "NewGridLayout":
			if len(inner.Args) != 3 {
				return false
			}
			n, e := intLit(inner.Args[0])
			v, ok := uniformLayoutSpacing(inner.Args[1:])
			if e != nil || !ok {
				return false
			}
			props["cols"] = n
			props["spacing"] = v
			props["layout"] = "Grid"
			return true
		case "NewAutoGridLayout":
			if len(inner.Args) != 3 {
				return false
			}
			m, ok := layoutSpacingFromArg(inner.Args[0])
			if !ok {
				return false
			}
			v, ok := uniformLayoutSpacing(inner.Args[1:])
			if !ok {
				return false
			}
			if _, isInt := m.(int); isInt {
				m = fmt.Sprint(m) // raw px, the SpaceValue "<px>" form
			}
			props["minCol"] = m
			delete(props, "cols")
			props["spacing"] = v
			props["layout"] = "Grid"
			return true
		case "NewWrapLayout":
			v, ok := uniformLayoutSpacing(inner.Args)
			if !ok {
				return false
			}
			props["spacing"] = v
			props["layout"] = "Wrap"
			return true
		case "NewStackLayout":
			if len(inner.Args) != 0 {
				return false
			}
			props["layout"] = "Stack"
			return true
		}
		return false
	case "*files.FileExplorer":
		if s.Name == "SetRoot" && len(s.Args) == 1 {
			if v, e := stringLit(s.Args[0]); e == nil {
				props["root"] = v
				return true
			}
			return false
		}
		return false
	case "*editors.Editor", "*golang.GoEditor":
		// Static document content (see emitSpecialProps): a SetSource
		// string literal folds back into the Source prop so the next
		// Construct loads it through the selected flavor.
		if s.Name == "SetSource" && len(s.Args) == 1 {
			if v, e := stringLit(s.Args[0]); e == nil {
				props["Source"] = v
				return true
			}
			return false
		}
		return false
	case "*inputs.Tree", "*inputs.Table", "*inputs.List":
		if s.Name == "SetRoot" && len(s.Args) == 1 {
			if rows, ok := decodeTreeRootLit(s.Args[0]); ok {
				props["Rows"] = rows
				return true
			}
			return false
		}
		if s.Name == "SetColumns" && len(s.Args) == 1 {
			if cols, ok := decodeTreeColumnsLit(s.Args[0]); ok {
				props["Columns"] = cols
				return true
			}
			return false
		}
		return false
	case "*inputs.Kanban":
		if s.Name == "SetColumns" && len(s.Args) == 1 {
			if lanes, ok := decodeKanbanLanesLit(s.Args[0]); ok {
				props["Lanes"] = lanes
				return true
			}
			return false
		}
		return false
	case "*charts.Chart":
		if s.Name == "SetFrames" && len(s.Args) > 0 {
			if frames, ok := decodeChartFramesCall(s.Args); ok {
				props["Frames"] = frames
				return true
			}
			return false
		}
		return false
	case "*inputs.ProgressBar":
		// SetValue(f) is the Value field's write form. Read only a literal
		// argument — anything else stays an unknown call, carried.
		if s.Name == "SetValue" && len(s.Args) == 1 {
			if f, e := floatLit(s.Args[0]); e == nil {
				props["Value"] = f
				return true
			}
			return false
		}
		return false
	case "*inputs.Badge":
		// SetCount(n) writes Count and selects the BadgeCount variant (the
		// method sets both, so a lone Count field would leave the badge a
		// dot). Read only a literal argument.
		if s.Name == "SetCount" && len(s.Args) == 1 {
			if n, e := intLit(s.Args[0]); e == nil {
				props["Count"] = n
				props["Variant"] = "BadgeCount"
				return true
			}
			return false
		}
		return false
	case "*inputs.FAB":
		// The extended (pill) label rides the private extended field behind
		// SetLabel/ExtendedLabel, which the schema generator cannot pair with
		// a field — so it is kept as the synthetic extendedLabel prop (see
		// applySpecialProps/emitSpecialProps). Read only a literal argument.
		if s.Name == "SetLabel" && len(s.Args) == 1 {
			if text, e := stringLit(s.Args[0]); e == nil {
				props["extendedLabel"] = text
				return true
			}
			return false
		}
		return false
	}
	return false
}

// --- value <-> Go literal --------------------------------------------------

// fieldToGoLit renders a registry field's prop value as a Go source
// literal for the right-hand side of `var.Field = …`. ok is false when
// the value should be skipped (zero/absent/unrenderable). ncol reports a
// reference to image/color.
func fieldToGoLit(f widgetschema.Field, raw interface{}) (lit string, ncol bool, ok bool) {
	switch {
	case f.Element != nil:
		return treeSliceToGoLit(f, raw)
	case f.GoType == "[]string":
		ss := stringsFromAny(raw)
		if len(ss) == 0 {
			return "", false, false
		}
		return goStringSliceLit(ss), false, true
	case f.GoType == "map[int]bool":
		// Selection state (Checkbox, SelectableList):
		// a sorted index list in, a map literal out. Empty selects
		// nothing, which is the zero value — omit it.
		idx := selectedIntsFromAny(raw)
		if len(idx) == 0 {
			return "", false, false
		}
		var b strings.Builder
		b.WriteString("map[int]bool{")
		for i, n := range idx {
			if i > 0 {
				b.WriteString(", ")
			}
			fmt.Fprintf(&b, "%d: true", n)
		}
		b.WriteString("}")
		return b.String(), false, true
	case len(f.EnumOptions) > 0:
		name := enumNameFromAny(f, raw)
		if name == "" {
			return "", false, false
		}
		// EnumOptions names are package-level consts; the field's GoType
		// is "pkg.Type", so the const is "pkg.<Name>".
		if i := strings.IndexByte(f.GoType, '.'); i >= 0 {
			return f.GoType[:i] + "." + name, false, true
		}
		return name, false, true
	default:
		return scalarToGoLit(raw, f.GoType)
	}
}

// selectedIntsFromAny normalizes the shapes a "selected" hint takes
// ([]int from Go-authored specs, []any of ints/floats from JSON) into a
// sorted, de-duplicated index list. Mirrors pagegen's selectedIndices so
// both sides of the round-trip agree on the canonical form.
func selectedIntsFromAny(raw interface{}) []int {
	var out []int
	switch t := raw.(type) {
	case []int:
		out = append([]int{}, t...)
	case []float64:
		for _, f := range t {
			out = append(out, int(f))
		}
	case []interface{}:
		for _, e := range t {
			switch n := e.(type) {
			case int:
				out = append(out, n)
			case int64:
				out = append(out, int(n))
			case float64:
				out = append(out, int(n))
			default:
				return nil
			}
		}
	default:
		return nil
	}
	seen := map[int]bool{}
	uniq := out[:0]
	for _, n := range out {
		if n < 0 || seen[n] {
			continue
		}
		seen[n] = true
		uniq = append(uniq, n)
	}
	sort.Ints(uniq)
	return uniq
}

func scalarToGoLit(raw interface{}, goType string) (string, bool, bool) {
	switch goType {
	case "string":
		s, _ := raw.(string)
		if s == "" {
			return "", false, false
		}
		return strconv.Quote(s), false, true
	case "bool":
		b, _ := raw.(bool)
		if !b {
			return "", false, false
		}
		return "true", false, true
	case "int", "int8", "int16", "int32", "int64":
		n := coerceInt(raw)
		if n == 0 {
			return "", false, false
		}
		return strconv.Itoa(n), false, true
	case "float64", "float32":
		fv := coerceFloat(raw)
		if fv == 0 {
			return "", false, false
		}
		return strconv.FormatFloat(fv, 'g', -1, 64), false, true
	case "*color.RGBA":
		s, _ := raw.(string)
		if theme.IsColorRef(s) {
			// Build-time binding: resolve theme.ColorRefPtr(ref) at Build() and
			// re-resolve on a live theme swap (the helper returns a fresh ptr).
			return fmt.Sprintf("theme.ColorRefPtr(%q)", s), false, true
		}
		c, ok := parseHexColor(s)
		if !ok {
			return "", false, false
		}
		return fmt.Sprintf("&color.RGBA{R: 0x%02x, G: 0x%02x, B: 0x%02x, A: 0x%02x}", c.R, c.G, c.B, c.A), true, true
	case "color.RGBA":
		s, _ := raw.(string)
		if theme.IsColorRef(s) {
			return fmt.Sprintf("theme.ColorRef(%q)", s), false, true
		}
		c, ok := parseHexColor(s)
		if !ok {
			return "", false, false
		}
		return fmt.Sprintf("color.RGBA{R: 0x%02x, G: 0x%02x, B: 0x%02x, A: 0x%02x}", c.R, c.G, c.B, c.A), true, true
	case "theme.ColorValue":
		// A widget style slot, stored as its canonical ColorValue string. Emit the
		// authored value: a token binding keeps following the theme, a literal pins
		// the colour. goread.decodeColorValueLit is the inverse.
		s, _ := raw.(string)
		cv, ok := theme.ParseColorValue(s)
		if !ok {
			return "", false, false
		}
		if cv.Token != "" {
			return fmt.Sprintf("theme.ColorValue{Token: %q}", cv.Token), false, true
		}
		c := cv.Literal
		return fmt.Sprintf("theme.ColorValue{Literal: color.RGBA{R: 0x%02x, G: 0x%02x, B: 0x%02x, A: 0x%02x}}", c.R, c.G, c.B, c.A), true, true
	case "theme.GradientValue":
		// A widget gradient fill slot, stored as its canonical GradientValue
		// string (theme.GradientValue.String). Emit the authored value: a
		// token-bound stop keeps following the theme, a literal pins the
		// colour. The empty string (the zero value) emits nothing;
		// gradientValueExprToString is the inverse.
		s, _ := raw.(string)
		if s == "" {
			return "", false, false
		}
		gv, ok := theme.ParseGradientValue(s)
		if !ok {
			return "", false, false
		}
		var stops strings.Builder
		ncol := false
		for i, st := range gv.Stops {
			if i > 0 {
				stops.WriteString(", ")
			}
			clit, ccol, ok := scalarToGoLit(st.Color.String(), "theme.ColorValue")
			if !ok {
				return "", false, false
			}
			ncol = ncol || ccol
			stops.WriteString("theme.GradientStopValue{Offset: ")
			stops.WriteString(strconv.FormatFloat(st.Offset, 'g', -1, 64))
			stops.WriteString(", Color: ")
			stops.WriteString(clit)
			if st.Opacity != 0 {
				stops.WriteString(", Opacity: ")
				stops.WriteString(strconv.FormatFloat(st.Opacity, 'g', -1, 64))
			}
			stops.WriteString("}")
		}
		return fmt.Sprintf("theme.GradientValue{Angle: %s, Stops: []theme.GradientStopValue{%s}}",
			strconv.FormatFloat(gv.Angle, 'g', -1, 64), stops.String()), ncol, true
	case "theme.DimValue":
		// A style dimension slot, stored as a literal int. A present prop is an
		// explicit override (including 0), so emit unconditionally.
		return fmt.Sprintf("theme.DimValue{Literal: %d}", coerceInt(raw)), false, true
	case "theme.SpaceValue":
		// A style space slot, stored as the canonical SpaceValue string
		// ("space:<mult>" or a raw pixel count). A present prop is an explicit
		// override, so emit unconditionally.
		s, _ := raw.(string)
		sv, _ := theme.ParseSpaceValue(s)
		if sv.Raw {
			return fmt.Sprintf("theme.SpaceValue{Px: %d, Raw: true}", sv.Px), false, true
		}
		return fmt.Sprintf("theme.SpaceValue{Units: %s}", strconv.FormatFloat(sv.Units, 'g', -1, 64)), false, true
	}
	return "", false, false
}

// treeSliceToGoLit renders a tree-shape field value ([]map) as a
// `[]pkg.ElemType{ {Field: lit, …}, … }` literal. Element type comes from
// the field's GoType ("[]pkg.Type"). Best-effort: nested struct slices
// inside elements aren't emitted (rare; the .glimmer.go can be regenerated).
func treeSliceToGoLit(f widgetschema.Field, raw interface{}) (string, bool, bool) {
	items, _ := raw.([]interface{})
	if len(items) == 0 {
		return "", false, false
	}
	elemGo := strings.TrimPrefix(f.GoType, "[]")
	var b strings.Builder
	fmt.Fprintf(&b, "[]%s{", elemGo)
	for i, it := range items {
		if i > 0 {
			b.WriteString(", ")
		}
		m, _ := it.(map[string]interface{})
		b.WriteByte('{')
		first := true
		for _, ef := range f.Element {
			v, ok := m[ef.Name]
			if !ok {
				continue
			}
			// A "command" element field (an OnClick func() in the element
			// struct) serializes its action id as command.Cmd("id"); empty
			// id means no action, so it's omitted. gowrite derives the imports
			// from the emitted text and pulls in the glimmer/command import.
			if ef.GoType == "command" {
				name, _ := v.(string)
				if name == "" {
					continue
				}
				if !first {
					b.WriteString(", ")
				}
				fmt.Fprintf(&b, "%s: command.Cmd(%s)", ef.Name, strconv.Quote(name))
				first = false
				continue
			}
			// Nested string slices (a filter's Patterns) render like
			// top-level []string fields; empty omits like a nil Patterns.
			if ef.GoType == "[]string" {
				if ss := stringsFromAny(v); len(ss) > 0 {
					if !first {
						b.WriteString(", ")
					}
					fmt.Fprintf(&b, "%s: %s", ef.Name, goStringSliceLit(ss))
					first = false
				}
				continue
			}
			lit, _, ok := scalarToGoLit(v, ef.GoType)
			if !ok && ef.GoType != "bool" { // bool false is skipped by scalarToGoLit but valid to omit
				continue
			}
			if lit == "" {
				continue
			}
			if !first {
				b.WriteString(", ")
			}
			fmt.Fprintf(&b, "%s: %s", ef.Name, lit)
			first = false
		}
		b.WriteByte('}')
	}
	b.WriteByte('}')
	return b.String(), false, true
}

// goExprToPropValue converts the RHS of `var.Field = expr` into a prop
// value matching the field's shape. ok is false when the expr isn't
// something we can represent (caller drops the assignment).
func goExprToPropValue(f widgetschema.Field, e ast.Expr) (interface{}, bool) {
	switch {
	case f.Element != nil:
		lit, ok := e.(*ast.CompositeLit)
		if !ok {
			return nil, false
		}
		v, ok := parseTreeSliceLit(f, lit)
		if !ok {
			return nil, false
		}
		return v, true
	case f.GoType == "[]string":
		lit, ok := e.(*ast.CompositeLit)
		if !ok {
			return nil, false
		}
		return parseStringSliceLit(lit), true
	case f.GoType == "map[int]bool":
		lit, ok := e.(*ast.CompositeLit)
		if !ok {
			return nil, false
		}
		return parseSelectedMapLit(lit), true
	case len(f.EnumOptions) > 0:
		name := selName(e)
		if name == "" {
			return nil, false
		}
		// Store the catalog's option, not the spelling: inputs.SelectionMulti
		// and selection.Multi name one value and must read to one document.
		if opt, ok := matchEnumOption(f, name); ok {
			return opt.Name, true
		}
		return currentEnumConst(name), true // not an option: kept as spelled
	default:
		return parseScalarExpr(e, f.GoType)
	}
}

// parseSelectedMapLit reads a `map[int]bool{k: true, …}` literal back
// into the sorted index list fieldToGoLit emits — the canonical
// "selected" form, so the value re-emits byte-identically.
func parseSelectedMapLit(lit *ast.CompositeLit) []int {
	var out []int
	for _, elt := range lit.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		key, ok := kv.Key.(*ast.BasicLit)
		if !ok || key.Kind != token.INT {
			continue
		}
		val, ok := kv.Value.(*ast.Ident)
		if !ok || val.Name != "true" {
			continue
		}
		var n int
		if _, err := fmt.Sscanf(key.Value, "%d", &n); err != nil {
			continue
		}
		out = append(out, n)
	}
	sort.Ints(out)
	return out
}

func parseScalarExpr(e ast.Expr, goType string) (interface{}, bool) {
	switch goType {
	case "string":
		if s, err := stringLit(e); err == nil {
			return s, true
		}
		// A theme icon constant (theme.IconClose) reads as its icon name:
		// the writer's own spelling of the same string. Any other selector
		// is unchanged (still not read).
		if sel, ok := e.(*ast.SelectorExpr); ok {
			if id, ok := sel.X.(*ast.Ident); ok && id.Name == "theme" {
				if name, known := widgetschema.ThemeIconNames[sel.Sel.Name]; known {
					return name, true
				}
			}
		}
	case "bool":
		if b, err := boolLit(e); err == nil {
			return b, true
		}
	case "int", "int8", "int16", "int32", "int64":
		if n, err := intLit(e); err == nil {
			return n, true
		}
	case "float64", "float32":
		if fv, err := floatLit(e); err == nil {
			return fv, true
		}
	case "*color.RGBA":
		if ref, ok := colorRefCallArg(e); ok {
			return ref, true
		}
		if hex, ok := colorPtrExprToHex(e); ok {
			return hex, true
		}
	case "color.RGBA":
		if ref, ok := colorRefCallArg(e); ok {
			return ref, true
		}
		if cl, ok := e.(*ast.CompositeLit); ok {
			if hex, ok := colorCompositeToHex(cl); ok {
				return hex, true
			}
		}
	case "theme.ColorValue":
		if s, ok := colorValueExprToString(e); ok {
			return s, true
		}
	case "theme.GradientValue":
		if s, ok := gradientValueExprToString(e); ok {
			return s, true
		}
	case "theme.DimValue":
		if n, ok := dimValueExprToInt(e); ok {
			return n, true
		}
	case "theme.SpaceValue":
		if s, ok := spaceValueExprToString(e); ok {
			return s, true
		}
	}
	return nil, false
}

// isSelectorType reports whether t is the composite type `pkg.Name`.
func isSelectorType(t ast.Expr, pkg, name string) bool {
	sel, ok := t.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	return ok && id.Name == pkg && sel.Sel.Name == name
}

// MigrateLegacyColorName rewrites a retired colour-token name to the token that
// replaced it, in either stored form: a bare token name ("Token:" of a
// theme.ColorValue) or a Theme-palette reference ("token:Theme/<name>"). Any
// other value, including an unknown name, is returned unchanged, so the
// invalid-values validator still refuses it.
//
// **invariant:** it is for readers of persisted designed files only; the
// rewrite happens on read and the next save writes the new name.
func MigrateLegacyColorName(s string) string {
	if pal, name, ok := theme.ParseColorRef(s); ok {
		if tok, legacy := theme.LegacyColorToken(name); legacy && pal == theme.ThemePaletteName {
			return theme.RefForToken(tok)
		}
		return s
	}
	if tok, legacy := theme.LegacyColorToken(s); legacy {
		return string(tok)
	}
	return s
}

// isKnownColorToken reports whether t is one of theme.AllColorTokens — the
// set a token colour may name.
func isKnownColorToken(t theme.ColorToken) bool {
	for _, known := range theme.AllColorTokens() {
		if known == t {
			return true
		}
	}
	return false
}

// colorValueExprToString decodes a `theme.ColorValue{Token: "X"}` or
// `theme.ColorValue{Literal: color.RGBA{…}}` composite into the canonical
// ColorValue string stored in props (a token ref or "#RRGGBBAA") — the inverse
// of scalarToGoLit's theme.ColorValue emission.
func colorValueExprToString(e ast.Expr) (string, bool) {
	// A token colour written by name — theme.TokenColor(theme.Color<Name>) —
	// reads as the canonical token ref, the writer's own spelling of the
	// same value. A name that isn't one of theme.AllColorTokens stays a
	// drop (the invalid-values validator still refuses it).
	if call, ok := e.(*ast.CallExpr); ok && len(call.Args) == 1 {
		if fun, ok := call.Fun.(*ast.SelectorExpr); ok {
			if id, ok := fun.X.(*ast.Ident); ok && id.Name == "theme" && fun.Sel.Name == "TokenColor" {
				if arg, ok := call.Args[0].(*ast.SelectorExpr); ok {
					if aid, ok := arg.X.(*ast.Ident); ok && aid.Name == "theme" && strings.HasPrefix(arg.Sel.Name, "Color") {
						t := theme.ColorToken(strings.TrimPrefix(arg.Sel.Name, "Color"))
						if isKnownColorToken(t) {
							return theme.TokenColor(t).String(), true
						}
					}
				}
			}
		}
	}
	// A retired token name (theme.LegacyColorToken) is rewritten to its
	// replacement here, so the next save writes the new name.
	cl, ok := e.(*ast.CompositeLit)
	if !ok || !isSelectorType(cl.Type, "theme", "ColorValue") {
		return "", false
	}
	for _, el := range cl.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		key, _ := kv.Key.(*ast.Ident)
		if key == nil {
			continue
		}
		switch key.Name {
		case "Token":
			if s, err := stringLit(kv.Value); err == nil && s != "" {
				return theme.TokenColor(theme.ColorToken(MigrateLegacyColorName(s))).String(), true
			}
		case "Literal":
			if lit, ok := kv.Value.(*ast.CompositeLit); ok {
				if hex, ok := colorCompositeToHex(lit); ok {
					return hex, true
				}
			}
		}
	}
	return "", false
}

// gradientValueExprToString decodes a `theme.GradientValue{Angle: N, Stops:
// []theme.GradientStopValue{…}}` composite into the canonical GradientValue
// string stored in props (theme.GradientValue.String) — the inverse of
// scalarToGoLit's theme.GradientValue emission. An empty composite is a zero
// value. Each stop's colour goes through colorValueExprToString, so a token
// binding keeps following the theme.
func gradientValueExprToString(e ast.Expr) (string, bool) {
	cl, ok := e.(*ast.CompositeLit)
	if !ok || !isSelectorType(cl.Type, "theme", "GradientValue") {
		return "", false
	}
	gv := theme.GradientValue{}
	for _, el := range cl.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		key, _ := kv.Key.(*ast.Ident)
		if key == nil {
			continue
		}
		switch key.Name {
		case "Angle":
			a, err := floatLit(kv.Value)
			if err != nil {
				return "", false
			}
			gv.Angle = a
		case "Stops":
			lit, ok := kv.Value.(*ast.CompositeLit)
			if !ok {
				return "", false
			}
			for _, sel := range lit.Elts {
				st, ok := gradientStopExprToValue(sel)
				if !ok {
					return "", false
				}
				gv.Stops = append(gv.Stops, st)
			}
		}
	}
	return gv.String(), true
}

// gradientStopExprToValue decodes one `theme.GradientStopValue{…}` composite
// into the stop it stores: Offset and Opacity are float literals, Color is a
// theme.ColorValue composite read by colorValueExprToString.
func gradientStopExprToValue(e ast.Expr) (theme.GradientStopValue, bool) {
	cl, ok := e.(*ast.CompositeLit)
	if !ok || !isSelectorType(cl.Type, "theme", "GradientStopValue") {
		return theme.GradientStopValue{}, false
	}
	st := theme.GradientStopValue{}
	for _, el := range cl.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		key, _ := kv.Key.(*ast.Ident)
		if key == nil {
			continue
		}
		switch key.Name {
		case "Offset":
			f, err := floatLit(kv.Value)
			if err != nil {
				return theme.GradientStopValue{}, false
			}
			st.Offset = f
		case "Color":
			s, ok := colorValueExprToString(kv.Value)
			if !ok {
				return theme.GradientStopValue{}, false
			}
			cv, ok := theme.ParseColorValue(s)
			if !ok {
				return theme.GradientStopValue{}, false
			}
			st.Color = cv
		case "Opacity":
			f, err := floatLit(kv.Value)
			if err != nil {
				return theme.GradientStopValue{}, false
			}
			st.Opacity = f
		}
	}
	return st, true
}

// dimValueExprToInt decodes a `theme.DimValue{Literal: N}` composite into the
// int stored in props (an empty composite is an explicit zero).
func dimValueExprToInt(e ast.Expr) (int, bool) {
	cl, ok := e.(*ast.CompositeLit)
	if !ok || !isSelectorType(cl.Type, "theme", "DimValue") {
		return 0, false
	}
	for _, el := range cl.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		if key, _ := kv.Key.(*ast.Ident); key != nil && key.Name == "Literal" {
			if n, err := intLit(kv.Value); err == nil {
				return n, true
			}
		}
	}
	return 0, true
}

// spaceValueExprToString decodes a `theme.SpaceValue{Units: N}` or
// `theme.SpaceValue{Px: N, Raw: true}` composite into the canonical SpaceValue
// string stored in props ("space:<mult>" or a bare pixel count) — the inverse of
// scalarToGoLit's theme.SpaceValue emission. An empty composite is a zero value.
func spaceValueExprToString(e ast.Expr) (string, bool) {
	cl, ok := e.(*ast.CompositeLit)
	if !ok || !isSelectorType(cl.Type, "theme", "SpaceValue") {
		return "", false
	}
	var sv theme.SpaceValue
	for _, el := range cl.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		key, _ := kv.Key.(*ast.Ident)
		if key == nil {
			continue
		}
		switch key.Name {
		case "Units":
			if bl, ok := kv.Value.(*ast.BasicLit); ok {
				if f, err := strconv.ParseFloat(bl.Value, 64); err == nil {
					sv.Units = f
				}
			}
		case "Px":
			if n, err := intLit(kv.Value); err == nil {
				sv.Px = n
			}
		case "Raw":
			if id, ok := kv.Value.(*ast.Ident); ok && id.Name == "true" {
				sv.Raw = true
			}
		}
	}
	return sv.String(), true
}

// colorRefCallArg recognises a build-time token binding emitted by
// scalarToGoLit — theme.ColorRef("token:…") or theme.ColorRefPtr("token:…") —
// and returns the ref string. ok is false for any other expression.
func colorRefCallArg(e ast.Expr) (string, bool) {
	call, ok := e.(*ast.CallExpr)
	if !ok || len(call.Args) != 1 {
		return "", false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return "", false
	}
	pkg, ok := sel.X.(*ast.Ident)
	if !ok || pkg.Name != "theme" {
		return "", false
	}
	if sel.Sel.Name != "ColorRef" && sel.Sel.Name != "ColorRefPtr" {
		return "", false
	}
	s, err := stringLit(call.Args[0])
	if err != nil || !theme.IsColorRef(s) {
		return "", false
	}
	return s, true
}

// colorCompositeToHex reads a value-form `color.RGBA{R: 0x.., …}` composite
// (no leading &) into the canonical hex form, mirroring colorPtrExprToHex for
// value-typed color fields (e.g. method-backed Color setters). An explicit A is
// preserved; an A-less literal is read as opaque (see decodeColorComposite).
func colorCompositeToHex(lit *ast.CompositeLit) (string, bool) {
	var r, g, b uint8
	a := uint8(0xff)
	for _, el := range lit.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		n, err := intLit(kv.Value)
		if err != nil {
			continue
		}
		switch selName(kv.Key) {
		case "R":
			r = uint8(n)
		case "G":
			g = uint8(n)
		case "B":
			b = uint8(n)
		case "A":
			a = uint8(n)
		}
	}
	return theme.FormatHexColor(color.RGBA{R: r, G: g, B: b, A: a}), true
}

// parseTreeSliceLit reads a slice-of-struct literal (a Button's Menu, any
// []Element field) back into the props-level []interface{} of maps. An
// element the reader cannot model fails the whole literal — a non-composite
// element, a non-KeyValue entry, an unknown or non-identifier key, or a
// value that does not parse to the field's GoType (including a command
// field whose value is not a command.Cmd call, a []string value that is not
// a literal, and a func literal such as OnClick: func() {}) — so the caller
// carries the statement verbatim (DropBadValue) instead of rebuilding a
// narrower literal that deletes what it did not understand. An empty element
// ({}, a menu separator) stays valid.
func parseTreeSliceLit(f widgetschema.Field, lit *ast.CompositeLit) ([]interface{}, bool) {
	var out []interface{}
	for _, el := range lit.Elts {
		ec, ok := el.(*ast.CompositeLit)
		if !ok {
			return nil, false
		}
		m := map[string]interface{}{}
		for _, kv := range ec.Elts {
			pair, ok := kv.(*ast.KeyValueExpr)
			if !ok {
				return nil, false
			}
			key, ok := pair.Key.(*ast.Ident)
			if !ok {
				return nil, false
			}
			// find the element field's GoType
			var gt string
			found := false
			for _, ef := range f.Element {
				if ef.Name == key.Name {
					gt = ef.GoType
					found = true
					break
				}
			}
			if !found {
				return nil, false
			}
			if gt == "command" {
				// `OnClick: command.Cmd("id")` → store the id string.
				if id, ok := commandCmdArg(pair.Value); ok {
					m[key.Name] = id
					continue
				}
				return nil, false
			}
			// Nested string slices (a filter's Patterns) decode like
			// top-level []string fields.
			if gt == "[]string" {
				if cl, ok := pair.Value.(*ast.CompositeLit); ok {
					m[key.Name] = parseStringSliceLit(cl)
					continue
				}
				return nil, false
			}
			if v, ok := parseScalarExpr(pair.Value, gt); ok {
				m[key.Name] = v
				continue
			}
			return nil, false
		}
		out = append(out, m)
	}
	return out, true
}

func parseStringSliceLit(lit *ast.CompositeLit) []interface{} {
	var out []interface{}
	for _, el := range lit.Elts {
		if s, err := stringLit(el); err == nil {
			out = append(out, s)
		}
	}
	return out
}

// --- style / hints (props sub-maps) ----------------------------------------

func applyStyleProps(w core.Widget, props map[string]interface{}) {
	sm, _ := props[StyleKey].(map[string]interface{})
	if len(sm) == 0 {
		return
	}
	w.SetStyle(buildStyle(sm))
	// An image background can't live in the Style literal (it's a resolved
	// *ebiten.Image), so it rides a project-relative path + fit in the sub-map
	// and is resolved onto the widget through the display image loader after the
	// base color/gradient style is set. SetStyle above already cleared any prior
	// image, so we only (re)apply when a path is present.
	if path, _ := sm["bgImage"].(string); path != "" {
		fitName, _ := sm["bgFit"].(string)
		inputs.SetWidgetBackgroundImage(w, path, BgFitFromName(fitName))
	}
}

// BgFitFromName maps a stored background-image fit name to its render enum
// (default Cover). BgFitName is the inverse, used when persisting the chosen
// fit into the style sub-map; both are shared with the inspector.
func BgFitFromName(name string) render.BackgroundFit {
	switch name {
	case "Contain":
		return render.BackgroundContain
	case "Stretch":
		return render.BackgroundStretch
	case "Tile":
		return render.BackgroundTile
	default:
		return render.BackgroundCover
	}
}

// BgFitName returns the persisted name for a render background fit.
func BgFitName(f render.BackgroundFit) string {
	switch f {
	case render.BackgroundContain:
		return "Contain"
	case render.BackgroundStretch:
		return "Stretch"
	case render.BackgroundTile:
		return "Tile"
	default:
		return "Cover"
	}
}

// bgFitConstExpr returns the render package constant expression for a fit name,
// used when emitting Go source.
func bgFitConstExpr(name string) string {
	return "render.Background" + BgFitName(BgFitFromName(name))
}

// buildStyle reconstructs a *render.Style from a style sub-map (the same key
// vocabulary decodeStyleArg emits). Shared by applyStyleProps (a widget's main
// SetStyle) and Button's per-state styles.
func buildStyle(sm map[string]interface{}) *render.Style {
	st := &render.Style{}
	// A color slot may hold a literal "#RRGGBB" or a theme.ColorRef
	// ("token:…"); a ref goes into the matching *Token field so SetStyle
	// resolves and live-binds it (see core.BaseWidget.SetStyle).
	applyStyleColorField(sm, "background", func(c *color.RGBA) { st.BackgroundColor = c }, func(t string) { st.BackgroundColorToken = t })
	applyStyleColorField(sm, "textColor", func(c *color.RGBA) { st.TextColor = c }, func(t string) { st.TextColorToken = t })
	applyStyleColorField(sm, "borderColor", func(c *color.RGBA) { st.BorderColor = c }, func(t string) { st.BorderColorToken = t })
	if n, ok := styleInt(sm, "borderWidth"); ok {
		st.BorderWidth = n
	}
	if n, ok := styleInt(sm, "borderRadius"); ok {
		st.BorderRadius = n
	}
	if n, ok := styleInt(sm, "borderRadiusTL"); ok {
		st.BorderRadiusTL = n
	}
	if n, ok := styleInt(sm, "borderRadiusTR"); ok {
		st.BorderRadiusTR = n
	}
	if n, ok := styleInt(sm, "borderRadiusBL"); ok {
		st.BorderRadiusBL = n
	}
	if n, ok := styleInt(sm, "borderRadiusBR"); ok {
		st.BorderRadiusBR = n
	}
	if n, ok := styleInt(sm, "elevation"); ok {
		st.Elevation = n
	}
	if g, ok := styleGradient(sm); ok {
		st.BackgroundGradient = g
	}
	st.Padding = styleBox(sm, "pad")
	st.Margin = styleBox(sm, "mar")
	return st
}

// styleGradient reconstructs a *render.Gradient from the style sub-map's
// gradStart/gradEnd/gradDir keys. Returns (nil, false) when no gradient
// start color is present.
func styleGradient(sm map[string]interface{}) (*render.Gradient, bool) {
	start, ok := styleColor(sm, "gradStart")
	if !ok {
		return nil, false
	}
	g := &render.Gradient{Start: *start, Direction: "vertical"}
	if end, ok := styleColor(sm, "gradEnd"); ok {
		g.End = *end
	}
	if d, _ := sm["gradDir"].(string); d != "" {
		g.Direction = d
	}
	return g, true
}

// ApplyHints copies the node's "hints" sub-map onto w's SizeHints in
// place (present keys override, absent keys untouched). Exported because
// the canvas mirrors a node's hints onto its CanvasNode wrapper widget
// separately from the wrapped widget.
func ApplyHints(w core.Widget, props map[string]interface{}) {
	if w == nil || props == nil {
		return
	}
	applyHintsProps(w, props)
}

func applyHintsProps(w core.Widget, props map[string]interface{}) {
	hm, _ := props[HintsKey].(map[string]interface{})
	if len(hm) == 0 {
		return
	}
	b := w.Base()
	if b == nil {
		return
	}
	set := func(key string, dst *int) {
		if n, ok := styleInt(hm, key); ok {
			*dst = n
		}
	}
	// Fixed size pins both min and max on an axis (see BaseWidget.SetFixedSize).
	// A widget knows its own intrinsic min; the designer only overrides via a
	// fixed size or a stretch weight.
	if n, ok := styleInt(hm, "fixedW"); ok && n > 0 {
		b.Hints.Min.W, b.Hints.Max.W = n, n
	}
	if n, ok := styleInt(hm, "fixedH"); ok && n > 0 {
		b.Hints.Min.H, b.Hints.Max.H = n, n
	}
	set("stretchH", &b.Hints.StretchH)
	set("stretchV", &b.Hints.StretchV)
	set("span", &b.Hints.Span)
}

func emitStyleProps(varName string, props map[string]interface{}) (lines []string, ncol bool) {
	sm, _ := props[StyleKey].(map[string]interface{})
	if lit, n, ok := styleLit(sm); ok {
		lines = append(lines, fmt.Sprintf("%s.SetStyle(%s)", varName, lit))
		ncol = n
	}
	// Image background: emit a loader call after SetStyle so the resolved image
	// overlays the color/gradient backdrop. The decoded image isn't a literal,
	// so the path + fit drive a runtime load (inputs.SetWidgetBackgroundImage).
	if path, _ := sm["bgImage"].(string); path != "" {
		fitName, _ := sm["bgFit"].(string)
		lines = append(lines, fmt.Sprintf("inputs.SetWidgetBackgroundImage(%s, %q, %s)",
			varName, path, bgFitConstExpr(fitName)))
	}
	return lines, ncol
}

// styleLit renders a style sub-map as a `&render.Style{…}` literal. Returns
// ("", false, false) when the sub-map is empty. Shared by emitStyleProps (the
// main SetStyle call) and Button's per-state style assignments.
func styleLit(sm map[string]interface{}) (lit string, ncol, ok bool) {
	if len(sm) == 0 {
		return "", false, false
	}
	var fields []string
	colorField := func(key, field, tokenField string) {
		// A style slot emits ONLY its *Token string field; SetStyle resolves it
		// at Build time and re-resolves it live.
		//
		// There is deliberately no literal branch. It used to emit a
		// &color.RGBA{…} into the page, which is how pages/wiki.glimmer.go got a
		// hardcoded white and why raw-color had a live violation to point at.
		// Per-instance colour now persists as a theme.ColorValue on the widget's
		// own style field, which every widget has since the style-field
		// migration; a fixed colour rides in that field's Literal, where it is
		// still editable, instead of being frozen into a render.Style.
		if s, _ := sm[key].(string); theme.IsColorRef(s) {
			fields = append(fields, fmt.Sprintf("%s: %q", tokenField, s))
		}
	}
	colorField("background", "BackgroundColor", "BackgroundColorToken")
	colorField("textColor", "TextColor", "TextColorToken")
	colorField("borderColor", "BorderColor", "BorderColorToken")
	if n, ok := styleInt(sm, "borderWidth"); ok {
		fields = append(fields, "BorderWidth: "+strconv.Itoa(n))
	}
	if n, ok := styleInt(sm, "borderRadius"); ok {
		fields = append(fields, "BorderRadius: "+strconv.Itoa(n))
	}
	for _, corner := range []string{"TL", "TR", "BL", "BR"} {
		if n, ok := styleInt(sm, "borderRadius"+corner); ok {
			fields = append(fields, "BorderRadius"+corner+": "+strconv.Itoa(n))
		}
	}
	if n, ok := styleInt(sm, "elevation"); ok {
		fields = append(fields, "Elevation: "+strconv.Itoa(n))
	}
	if grad, ok := emitGradientLit(sm); ok {
		fields = append(fields, "BackgroundGradient: "+grad)
		ncol = true
	}
	if box, ok := emitBoxLit(sm, "pad"); ok {
		fields = append(fields, "Padding: "+box)
	}
	if box, ok := emitBoxLit(sm, "mar"); ok {
		fields = append(fields, "Margin: "+box)
	}
	if len(fields) == 0 {
		return "", false, false
	}
	return "&render.Style{" + strings.Join(fields, ", ") + "}", ncol, true
}

// emitButtonStateStyles renders Button's per-state *render.Style fields as
// `varName.NormalStyle = &render.Style{…}` assignments from their style
// sub-maps. Returns nil when the widget isn't a Button or carries none.
func emitButtonStateStyles(typeName, varName string, props map[string]interface{}) (lines []string, ncol bool) {
	if typeName != "*inputs.Button" {
		return nil, false
	}
	for _, sp := range buttonStateStyleProps {
		sm, _ := props[sp.key].(map[string]interface{})
		lit, nc, ok := styleLit(sm)
		if !ok {
			continue
		}
		lines = append(lines, fmt.Sprintf("%s.%s = %s", varName, sp.field, lit))
		ncol = ncol || nc
	}
	return lines, ncol
}

// emitGradientLit renders the style sub-map's gradStart/gradEnd/gradDir keys
// as a `&render.Gradient{Start: color.RGBA{…}, End: color.RGBA{…}, Direction:
// "…"}` literal. Returns ("", false) when no gradient start color is present.
func emitGradientLit(sm map[string]interface{}) (string, bool) {
	start, ok := styleColor(sm, "gradStart")
	if !ok {
		return "", false
	}
	rgba := func(c *color.RGBA) string {
		return fmt.Sprintf("color.RGBA{R: 0x%02x, G: 0x%02x, B: 0x%02x, A: 0x%02x}", c.R, c.G, c.B, c.A)
	}
	var fields []string
	fields = append(fields, "Start: "+rgba(start))
	if end, ok := styleColor(sm, "gradEnd"); ok {
		fields = append(fields, "End: "+rgba(end))
	}
	dir, _ := sm["gradDir"].(string)
	if dir == "" {
		dir = "vertical"
	}
	fields = append(fields, fmt.Sprintf("Direction: %q", dir))
	return "&render.Gradient{" + strings.Join(fields, ", ") + "}", true
}

func emitHintsProps(varName string, props map[string]interface{}) []string {
	hm, _ := props[HintsKey].(map[string]interface{})
	if len(hm) == 0 {
		return nil
	}
	var lines []string
	// Fixed size → SetFixedSize(w, h) (0 = auto on that axis).
	fw, hasFW := styleInt(hm, "fixedW")
	fh, hasFH := styleInt(hm, "fixedH")
	if hasFW || hasFH {
		lines = append(lines, fmt.Sprintf("%s.SetFixedSize(%d, %d)", varName, fw, fh))
	}
	// Stretch weights → SetStretch(h, v).
	sh, hasSH := styleInt(hm, "stretchH")
	sv, hasSV := styleInt(hm, "stretchV")
	if hasSH || hasSV {
		lines = append(lines, fmt.Sprintf("%s.SetStretch(%d, %d)", varName, sh, sv))
	}
	// Grid span → SetGridSpan(n) (-1 is core.SpanFull).
	if n, ok := styleInt(hm, "span"); ok && n != 0 {
		if n < 0 {
			lines = append(lines, fmt.Sprintf("%s.SetGridSpan(core.SpanFull)", varName))
		} else {
			lines = append(lines, fmt.Sprintf("%s.SetGridSpan(%d)", varName, n))
		}
	}
	return lines
}

func emitBoxLit(sm map[string]interface{}, prefix string) (string, bool) {
	var fields []string
	any := false
	for _, s := range []struct{ key, field string }{
		{prefix + "Left", "Left"}, {prefix + "Top", "Top"},
		{prefix + "Right", "Right"}, {prefix + "Bottom", "Bottom"},
	} {
		// A named side re-emits as the same named call, never converged to
		// its bare multiple; every other side emits exactly as before.
		if str, ok := sm[s.key].(string); ok {
			if v, ok := theme.ParseSpaceValue(str); ok && !v.Raw && v.Name != "" {
				any = true
				fields = append(fields, s.field+": theme.Active().Tokens.Space(theme."+v.Name+")")
				continue
			}
		}
		if n, ok := styleInt(sm, s.key); ok {
			any = true
			expr := strconv.Itoa(n)
			// Converge on-scale padding onto the theme-following form; 0 (the
			// no-padding sentinel) and off-scale values stay literal.
			if n != 0 {
				if v := theme.SpaceValueForPx(n, theme.Active().Tokens); !v.Raw {
					expr = spaceCallExpr(v.Units)
				} else if w, ok := wholeUnitSpace(n); ok {
					expr = spaceCallExpr(w.Units)
				}
			}
			fields = append(fields, s.field+": "+expr)
		}
	}
	if !any {
		return "", false
	}
	return "render.Box{" + strings.Join(fields, ", ") + "}", true
}

func styleColor(sm map[string]interface{}, key string) (*color.RGBA, bool) {
	s, _ := sm[key].(string)
	if s == "" {
		return nil, false
	}
	c, ok := parseHexColor(s)
	if !ok {
		return nil, false
	}
	return &c, true
}

// applyStyleColorField routes a style color slot to either a literal setter or a
// token setter: a theme.ColorRef ("token:…") binds to a theme token, anything
// else is parsed as a "#RRGGBB" literal. Absent/empty leaves both untouched.
func applyStyleColorField(sm map[string]interface{}, key string, setLit func(*color.RGBA), setTok func(string)) {
	s, _ := sm[key].(string)
	if s == "" {
		return
	}
	if theme.IsColorRef(s) {
		setTok(s)
		return
	}
	if c, ok := parseHexColor(s); ok {
		setLit(&c)
	}
}

func styleInt(sm map[string]interface{}, key string) (int, bool) {
	switch v := sm[key].(type) {
	case int:
		return v, true
	case float64:
		return int(v), true
	case string:
		// A spacing string ("space:<Name>" or "space:<mult>") on a pad/margin
		// side resolves against the active theme so the canvas follows the
		// spacing base. No other style key stores strings, so nothing else
		// changes.
		if sv, ok := theme.ParseSpaceValue(v); ok {
			return sv.Resolve(theme.Active().Tokens), true
		}
	}
	return 0, false
}

func styleBox(sm map[string]interface{}, prefix string) render.Box {
	var b render.Box
	if n, ok := styleInt(sm, prefix+"Left"); ok {
		b.Left = n
	}
	if n, ok := styleInt(sm, prefix+"Top"); ok {
		b.Top = n
	}
	if n, ok := styleInt(sm, prefix+"Right"); ok {
		b.Right = n
	}
	if n, ok := styleInt(sm, prefix+"Bottom"); ok {
		b.Bottom = n
	}
	return b
}

// --- reflection-based prop → field value (shared with the inspector) -------

func mapsToTypedSlice(current any, raw any) (any, bool) {
	ct := reflect.TypeOf(current)
	if ct == nil || ct.Kind() != reflect.Slice {
		return nil, false
	}
	items, ok := raw.([]interface{})
	if !ok {
		return nil, false
	}
	out := reflect.MakeSlice(ct, 0, len(items))
	for _, it := range items {
		m, ok := it.(map[string]interface{})
		if !ok {
			continue
		}
		out = reflect.Append(out, mapToStructValue(ct.Elem(), m))
	}
	return out.Interface(), true
}

func mapToStructValue(t reflect.Type, m map[string]interface{}) reflect.Value {
	isPtr := t.Kind() == reflect.Pointer
	st := t
	if isPtr {
		st = t.Elem()
	}
	v := reflect.New(st).Elem()
	if st.Kind() == reflect.Struct {
		for i := 0; i < st.NumField(); i++ {
			sf := st.Field(i)
			if !sf.IsExported() {
				continue
			}
			if raw, ok := m[sf.Name]; ok {
				assignReflect(v.Field(i), raw)
			}
		}
	}
	if isPtr {
		p := reflect.New(st)
		p.Elem().Set(v)
		return p
	}
	return v
}

func assignReflect(dst reflect.Value, raw any) {
	if !dst.CanSet() {
		return
	}
	switch dst.Kind() {
	case reflect.String:
		if s, ok := raw.(string); ok {
			dst.SetString(s)
		}
	case reflect.Bool:
		if b, ok := raw.(bool); ok {
			dst.SetBool(b)
		}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		dst.SetInt(int64(coerceInt(raw)))
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		if n := coerceInt(raw); n >= 0 {
			dst.SetUint(uint64(n))
		}
	case reflect.Float32, reflect.Float64:
		dst.SetFloat(coerceFloat(raw))
	case reflect.Slice:
		if v, ok := mapsToTypedSlice(reflect.MakeSlice(dst.Type(), 0, 0).Interface(), raw); ok {
			dst.Set(reflect.ValueOf(v))
		}
	case reflect.Func:
		// A "command" element field arrives as the action-id string; bind it
		// to the live func() via command.Cmd so clicking the item in the
		// canvas preview dispatches the command. Only the niladic func()
		// shape (MenuItem.OnClick) is bound.
		if name, ok := raw.(string); ok && name != "" && dst.Type() == reflect.TypeOf((func())(nil)) {
			dst.Set(reflect.ValueOf(command.Cmd(name)))
		}
	default:
		rv := reflect.ValueOf(raw)
		if rv.IsValid() && rv.Type().AssignableTo(dst.Type()) {
			dst.Set(rv)
		}
	}
}

func stringsFromAny(raw any) []string {
	switch s := raw.(type) {
	case []string:
		return s
	case []interface{}:
		out := make([]string, 0, len(s))
		for _, v := range s {
			if str, ok := v.(string); ok {
				out = append(out, str)
			}
		}
		return out
	}
	return []string{}
}

// renamedEnumConsts maps enum const names glimmer has since prefixed with
// their type to the current names, so a .glimmer.go saved before the rename
// (or props carrying the old spelling) converges onto the same value and
// re-emits under the new name. "IndicatorButtonFill" is kept as a string
// here so pre-rename saves still converge: the ButtonFill indicator value
// itself is retired (a segmented strip is a ButtonGroup), and whole-widget
// saves migrate via catalog.MigrateLegacySegmentedProps.
// The short names below predate the prefix rename; the values are the
// current spellings a legacy reader needs to map an old file.
var renamedEnumConsts = map[string]string{
	"OverflowNever":         "ActionsOverflowNever",
	"OverflowNarrow":        "ActionsOverflowNarrow",
	"OverflowAlways":        "ActionsOverflowAlways",
	"EdgeTop":               "GridEdgeTop",
	"EdgeBottom":            "GridEdgeBottom",
	"EdgeLeft":              "GridEdgeLeft",
	"EdgeRight":             "GridEdgeRight",
	"CollapseSpill":         "ToolbarCollapseSpill",
	"CollapseCompact":       "ToolbarCollapseCompact",
	"NoticeList":            "NotificationListLayoutList",
	"NoticeStack":           "NotificationListLayoutStack",
	"NoticeToasts":          "NotificationListLayoutToasts",
	"OrientationVertical":   "SelectableOrientationVertical",
	"OrientationHorizontal": "SelectableOrientationHorizontal",
	"IndicatorBox":          "SelectableIndicatorBox",
	"IndicatorRing":         "SelectableIndicatorRing",
	"IndicatorButtonFill":   "SelectableIndicatorButtonFill",
	"IndicatorCard":         "SelectableIndicatorCard",
	// UITextStyleDisplay is a deprecated alias of UITextStyleDisplaySmall
	// (renamed 2026-12-17): the schema names value 9 by the Small spelling,
	// so an older file or saved props spelling Display converges on it.
	"UITextStyleDisplay": "UITextStyleDisplaySmall",
}

// currentEnumConst returns name's current spelling (see renamedEnumConsts).
func currentEnumConst(name string) string {
	if cur, ok := renamedEnumConsts[name]; ok {
		return cur
	}
	return name
}

func enumValueFromAny(f widgetschema.Field, raw any, w core.Widget) (any, bool) {
	cur := f.Get(w)
	t := reflect.TypeOf(cur)
	if t == nil || t.Kind() < reflect.Int || t.Kind() > reflect.Int64 {
		return nil, false
	}
	var val int64
	switch r := raw.(type) {
	case string:
		opt, found := matchEnumOption(f, r)
		if !found {
			return nil, false
		}
		val = opt.Value
	default:
		val = int64(coerceInt(raw))
	}
	rv := reflect.New(t).Elem()
	rv.SetInt(val)
	return rv.Interface(), true
}

// matchEnumOption resolves a constant name as spelled in source (or stored by
// an older save) to the field's catalog option. An exact name wins; otherwise
// the longest option name that ends the spelling at a CamelCase word boundary
// is taken, which is how a package alias resolves: inputs.SelectionMulti is
// selection.Multi, whose option is "Multi". The options come from the
// catalog, so a new enum value needs no entry here.
func matchEnumOption(f widgetschema.Field, name string) (widgetschema.EnumOption, bool) {
	name = currentEnumConst(name)
	for _, opt := range f.EnumOptions {
		if opt.Name == name {
			return opt, true
		}
	}
	var best widgetschema.EnumOption
	found := false
	for _, opt := range f.EnumOptions {
		n := len(name) - len(opt.Name)
		if n <= 0 || !strings.HasSuffix(name, opt.Name) {
			continue
		}
		if b := name[n-1]; b >= 'A' && b <= 'Z' {
			continue // the suffix starts mid-word, not at a boundary
		}
		if !found || len(opt.Name) > len(best.Name) {
			best, found = opt, true
		}
	}
	return best, found
}

func enumNameFromAny(f widgetschema.Field, raw any) string {
	if s, ok := raw.(string); ok {
		if opt, ok := matchEnumOption(f, s); ok {
			return opt.Name
		}
		return ""
	}
	v := int64(coerceInt(raw))
	for _, opt := range f.EnumOptions {
		if opt.Value == v {
			return opt.Name
		}
	}
	return ""
}

func coerceScalar(raw any, goType string) (any, bool) {
	switch goType {
	case "string":
		if s, ok := raw.(string); ok {
			return s, true
		}
	case "bool":
		if b, ok := raw.(bool); ok {
			return b, true
		}
	case "int":
		return coerceInt(raw), true
	case "int8", "int16", "int32", "int64":
		// Registry Set closures take the exact int width; reflect-set.
		return raw, false // fall through: handled by reflect path? keep simple — skip
	case "float64":
		return coerceFloat(raw), true
	case "*color.RGBA":
		if s, ok := raw.(string); ok {
			if c, ok := resolveColorString(s); ok {
				cc := c
				return &cc, true
			}
		}
	case "color.RGBA":
		if s, ok := raw.(string); ok {
			if c, ok := resolveColorString(s); ok {
				return c, true
			}
		}
	case "theme.ColorValue":
		// A widget style slot stored as its canonical ColorValue string (a token
		// ref or "#RRGGBBAA"). Parse back to the authored value so a token binding
		// keeps following the theme.
		if s, ok := raw.(string); ok {
			if cv, ok := theme.ParseColorValue(s); ok {
				return cv, true
			}
		}
	case "theme.GradientValue":
		// A widget gradient fill slot stored as its canonical GradientValue
		// string. Parse back to the authored value so a token-bound stop keeps
		// following the theme.
		if s, ok := raw.(string); ok {
			if gv, ok := theme.ParseGradientValue(s); ok {
				return gv, true
			}
		}
	case "theme.DimValue":
		// Stored as a plain int (a literal dimension); a dimension token isn't
		// authored through the inspector yet.
		return theme.DimValue{Literal: coerceInt(raw)}, true
	case "theme.SpaceValue":
		// Stored as the canonical SpaceValue string ("space:<mult>" or a raw px
		// count). Parse back to the authored value so a unit value keeps following
		// the theme's SpacingBase.
		if s, ok := raw.(string); ok {
			if sv, ok := theme.ParseSpaceValue(s); ok {
				return sv, true
			}
		}
		return theme.SpaceValue{}, true
	}
	return nil, false
}

// resolveColorString turns a stored color value — a theme.ColorRef ("token:…")
// or a "#RRGGBB" literal — into a concrete color.RGBA for applying to a widget
// field. A ref is resolved against the active theme (build-time binding); an
// unresolvable ref reports false so the field keeps its default.
func resolveColorString(s string) (color.RGBA, bool) {
	if theme.IsColorRef(s) {
		return theme.ResolveColorRef(s)
	}
	return parseHexColor(s)
}

// --- small AST / literal helpers -------------------------------------------

// IDPrefix is the in-Document placeholder for "this widget's own id". A
// per-use composite (NewColorPair(id, …), instantiated many times with a
// caller-chosen id) can't give its children literal ids, so its .glimmer.go
// declares them as <recv>.ID()+"-suffix"; goread stores that as "{ID}-suffix"
// and gowrite re-emits the concatenation. Every layer in between treats the id
// as an opaque string, so FindByID(w, w.ID()+"-suffix") in the sibling .go
// resolves it exactly as it always did.
const IDPrefix = "{ID}"

// idArgAt reads a constructor's id argument: a string literal, or the
// id-prefix concatenation form  <ident>.ID()+"-suffix"  /  <ident>+"-suffix"
// (an id parameter or the receiver's ID()) — the shape a per-use composite's
// children have. Anything else (an index-driven `+strconv.Itoa(i)`, a call) is
// a computed id and stays unsupported.
func idArgAt(call *ast.CallExpr, i int) (string, error) {
	if call == nil || i >= len(call.Args) {
		return "", fmt.Errorf("missing arg %d", i)
	}
	if s, err := stringLit(call.Args[i]); err == nil {
		return s, nil
	}
	if suffix, ok := idPrefixSuffix(call.Args[i]); ok {
		return IDPrefix + suffix, nil
	}
	return stringLit(call.Args[i]) // returns the descriptive "not a string literal" error
}

// idPrefixSuffix matches  X + "lit"  where X is an identifier (an id param) or
// a call  <ident>.ID()  and returns the literal suffix.
func idPrefixSuffix(e ast.Expr) (string, bool) {
	be, ok := e.(*ast.BinaryExpr)
	if !ok || be.Op != token.ADD {
		return "", false
	}
	suffix, err := stringLit(be.Y)
	if err != nil {
		return "", false
	}
	switch x := be.X.(type) {
	case *ast.Ident:
		return suffix, true // id + "-suffix"
	case *ast.CallExpr:
		if sel, ok := x.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "ID" && len(x.Args) == 0 {
			if _, ok := sel.X.(*ast.Ident); ok {
				return suffix, true // recv.ID() + "-suffix"
			}
		}
	}
	return "", false
}

func stringArgAt(call *ast.CallExpr, i int) (string, error) {
	if call == nil || i >= len(call.Args) {
		return "", fmt.Errorf("missing arg %d", i)
	}
	return stringLit(call.Args[i])
}

func stringLit(e ast.Expr) (string, error) {
	bl, ok := e.(*ast.BasicLit)
	if !ok || bl.Kind != token.STRING {
		return "", fmt.Errorf("not a string literal: %T", e)
	}
	return strconv.Unquote(bl.Value)
}

func intLit(e ast.Expr) (int, error) {
	// Allow unary minus.
	if u, ok := e.(*ast.UnaryExpr); ok && u.Op == token.SUB {
		n, err := intLit(u.X)
		return -n, err
	}
	bl, ok := e.(*ast.BasicLit)
	if !ok || bl.Kind != token.INT {
		return 0, fmt.Errorf("not an int literal: %T", e)
	}
	// base 0 auto-detects the literal's prefix (0x/0o/0b/decimal) so hex
	// channels like `R: 0xab` parse — Atoi only handled base 10, which silently
	// failed for the &color.RGBA{R: 0x..} literals scalarToGoLit emits.
	n, err := strconv.ParseInt(bl.Value, 0, 64)
	return int(n), err
}

func floatLit(e ast.Expr) (float64, error) {
	if u, ok := e.(*ast.UnaryExpr); ok && u.Op == token.SUB {
		f, err := floatLit(u.X)
		return -f, err
	}
	bl, ok := e.(*ast.BasicLit)
	if !ok || (bl.Kind != token.FLOAT && bl.Kind != token.INT) {
		return 0, fmt.Errorf("not a float literal: %T", e)
	}
	return strconv.ParseFloat(bl.Value, 64)
}

func boolLit(e ast.Expr) (bool, error) {
	id, ok := e.(*ast.Ident)
	if !ok || (id.Name != "true" && id.Name != "false") {
		return false, fmt.Errorf("not a bool literal: %T", e)
	}
	return id.Name == "true", nil
}

// selName returns the trailing identifier of a selector expression
// (`pkg.Name` → "Name") or a bare ident's name. "" otherwise.
func selName(e ast.Expr) string {
	switch x := e.(type) {
	case *ast.SelectorExpr:
		return x.Sel.Name
	case *ast.Ident:
		return x.Name
	}
	return ""
}

// materialGetName extracts "name" from `material.Get("name", 24)`.
func materialGetName(e ast.Expr) (string, bool) {
	call, ok := e.(*ast.CallExpr)
	if !ok || selName(call.Fun) != "Get" || len(call.Args) < 1 {
		return "", false
	}
	s, err := stringLit(call.Args[0])
	return s, err == nil
}

// commandCmdArg extracts "id" from `command.Cmd("id")` — the serialized form
// of a menu/action item's OnClick (a "command" element field).
func commandCmdArg(e ast.Expr) (string, bool) {
	call, ok := e.(*ast.CallExpr)
	if !ok || selName(call.Fun) != "Cmd" || len(call.Args) != 1 {
		return "", false
	}
	s, err := stringLit(call.Args[0])
	return s, err == nil
}

// colorPtrExprToHex turns `&color.RGBA{R: 0x.., G:.., B:..}` into "#RRGGBB".
func colorPtrExprToHex(e ast.Expr) (string, bool) {
	u, ok := e.(*ast.UnaryExpr)
	if !ok || u.Op != token.AND {
		return "", false
	}
	lit, ok := u.X.(*ast.CompositeLit)
	if !ok {
		return "", false
	}
	var r, g, b uint8
	a := uint8(0xff) // A-less literal reads as opaque; an explicit A is preserved
	for _, el := range lit.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		key := selName(kv.Key)
		n, err := intLit(kv.Value)
		if err != nil {
			continue
		}
		switch key {
		case "R":
			r = uint8(n)
		case "G":
			g = uint8(n)
		case "B":
			b = uint8(n)
		case "A":
			a = uint8(n)
		}
	}
	return theme.FormatHexColor(color.RGBA{R: r, G: g, B: b, A: a}), true
}

func goStringSliceLit(ss []string) string {
	parts := make([]string, len(ss))
	for i, s := range ss {
		parts[i] = strconv.Quote(s)
	}
	return "[]string{" + strings.Join(parts, ", ") + "}"
}

// parseHexColor delegates to the canonical codec in theme. It used to require
// exactly "#RRGGBB", which meant an alpha-carrying value written by a picker
// failed to parse on the way back in; theme.ParseHexColor accepts both widths.
func parseHexColor(s string) (color.RGBA, bool) { return theme.ParseHexColor(s) }

func coerceInt(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case int8:
		return int(n)
	case int16:
		return int(n)
	case int32:
		return int(n)
	case int64:
		return int(n)
	case uint:
		return int(n)
	case uint8:
		return int(n)
	case uint16:
		return int(n)
	case uint32:
		return int(n)
	case uint64:
		return int(n)
	case float32:
		return int(n)
	case float64:
		return int(n)
	}
	return 0
}

func coerceFloat(v any) float64 {
	switch n := v.(type) {
	case float32:
		return float64(n)
	case float64:
		return n
	case int:
		return float64(n)
	case int64:
		return float64(n)
	}
	return 0
}

func intProp(props map[string]interface{}, key string, def int) int {
	if v, ok := props[key]; ok {
		return coerceInt(v)
	}
	return def
}

func stringProp(props map[string]interface{}, key, def string) string {
	if v, ok := props[key].(string); ok {
		return v
	}
	return def
}

// MemberSpec is one ButtonGroup member's editable shape: a Button's label,
// optional leading-icon name, and optional onClick func() name. Stored in
// props under "members" as a []interface{} of map[string]interface{} keyed
// by these field names — the same JSON-ish form the inspector's tree-shape
// editor produces and reads.
type MemberSpec struct {
	Label   string
	Icon    string
	OnClick string
}

// buttonGroupMembers returns the ButtonGroup's per-member specs from the
// "members" prop (a []interface{} of maps). For backward compatibility it
// also accepts the legacy "buttonLabels" []string form, turning each label
// into a label-only member. Empty when neither is present.
func buttonGroupMembers(props map[string]interface{}) []MemberSpec {
	if raw, ok := props["members"]; ok {
		items := asIfaceSlice(raw)
		out := make([]MemberSpec, 0, len(items))
		for _, it := range items {
			m, _ := it.(map[string]interface{})
			out = append(out, MemberSpec{
				Label:   stringFromMap(m, "Label"),
				Icon:    stringFromMap(m, "Icon"),
				OnClick: stringFromMap(m, "OnClick"),
			})
		}
		return out
	}
	// Legacy: buttonLabels []string (or []interface{} after a goread round-trip).
	switch v := props["buttonLabels"].(type) {
	case []string:
		out := make([]MemberSpec, len(v))
		for i, s := range v {
			out[i] = MemberSpec{Label: s}
		}
		return out
	case []interface{}:
		out := make([]MemberSpec, 0, len(v))
		for _, x := range v {
			if s, ok := x.(string); ok {
				out = append(out, MemberSpec{Label: s})
			}
		}
		return out
	}
	return nil
}

func stringFromMap(m map[string]interface{}, key string) string {
	if m == nil {
		return ""
	}
	s, _ := m[key].(string)
	return s
}

// ButtonGroupChildID derives a stable per-member button id from the group's
// variable/widget id and the member index, so the emitted AddButton calls
// round-trip without storing the ids in props. The connector's wire identity
// for rail members and the canvas live buttons follow the same scheme.
func ButtonGroupChildID(groupID string, i int) string {
	return groupID + "_btn_" + strconv.Itoa(i)
}

// --- Kanban lanes: SetColumns literal <-> []map ----------------------------

// emitKanbanLanesLine renders props["Lanes"] as a
// `varName.SetColumns([]inputs.KanbanColumn{...})` Go statement.
func emitKanbanLanesLine(varName string, lanes []interface{}) string {
	var b strings.Builder
	b.WriteString(varName)
	b.WriteString(".SetColumns([]inputs.KanbanColumn{")
	for i, raw := range lanes {
		if i > 0 {
			b.WriteString(", ")
		}
		m, _ := raw.(map[string]interface{})
		key, _ := m["Key"].(string)
		title, _ := m["Title"].(string)
		part := fmt.Sprintf("{Key: %s, Title: %s", strconv.Quote(key), strconv.Quote(title))
		if v, ok := intFromAny(m["WipLimit"]); ok && v != 0 {
			part += fmt.Sprintf(", WipLimit: %d", v)
		}
		b.WriteString(part + "}")
	}
	b.WriteString("})")
	return b.String()
}

// decodeKanbanLanesLit parses a []inputs.KanbanColumn composite literal
// into a []interface{} of maps suitable for props["Lanes"].
func decodeKanbanLanesLit(e ast.Expr) ([]interface{}, bool) {
	lit, ok := e.(*ast.CompositeLit)
	if !ok {
		return nil, false
	}
	var lanes []interface{}
	for _, elt := range lit.Elts {
		cl, ok := elt.(*ast.CompositeLit)
		if !ok {
			continue
		}
		m := map[string]interface{}{}
		for _, kv := range cl.Elts {
			kvExpr, ok := kv.(*ast.KeyValueExpr)
			if !ok {
				continue
			}
			key, ok := kvExpr.Key.(*ast.Ident)
			if !ok {
				continue
			}
			switch key.Name {
			case "Key", "Title":
				if v, e := stringLit(kvExpr.Value); e == nil {
					m[key.Name] = v
				}
			case "WipLimit":
				if v, e := intLit(kvExpr.Value); e == nil {
					m[key.Name] = v
				}
			}
		}
		if k, _ := m["Key"].(string); k == "" {
			continue
		}
		lanes = append(lanes, m)
	}
	return lanes, true
}

// --- Tree columns: SetColumns literal <-> []map ----------------------------

// columnWidthExpr renders a TreeColumn width prop as a Go expression: an int
// (or int64 / float64) → its decimal literal, a "space:<n>" string →
// theme.Active().Tokens.Space(<n>), a "space:<Name>" string →
// theme.Active().Tokens.Space(theme.<Name>). ok is false for a zero number,
// a raw or zero-unit SpaceValue, or anything unparsable, so the field is
// omitted as before.
func columnWidthExpr(v interface{}) (string, bool) {
	if s, ok := v.(string); ok {
		sv, ok := theme.ParseSpaceValue(s)
		if !ok || sv.Raw || sv.Units == 0 {
			return "", false
		}
		if sv.Name != "" {
			return "theme.Active().Tokens.Space(theme." + sv.Name + ")", true
		}
		return spaceCallExpr(sv.Units), true
	}
	n, ok := intFromAny(v)
	if !ok || n == 0 {
		return "", false
	}
	return strconv.Itoa(n), true
}

// emitSetColumnsLine renders props["Columns"] as a
// `varName.SetColumns([]inputs.TreeColumn{...})` Go statement.
func emitSetColumnsLine(varName string, cols []interface{}) string {
	var b strings.Builder
	b.WriteString(varName)
	b.WriteString(".SetColumns([]inputs.TreeColumn{")
	for i, raw := range cols {
		if i > 0 {
			b.WriteString(", ")
		}
		m, _ := raw.(map[string]interface{})
		var fields []string
		if s, ok := m["Title"].(string); ok && s != "" {
			fields = append(fields, fmt.Sprintf("Title: %s", strconv.Quote(s)))
		}
		// ColumnAuto is the zero value, so it stays implicit in the emitted
		// literal the way every other default does.
		if s, ok := m["Sizing"].(string); ok && s != "" && s != columnSizingNames[0] {
			fields = append(fields, "Sizing: inputs.Column"+s)
		}
		if x, ok := columnWidthExpr(m["Width"]); ok {
			fields = append(fields, "Width: "+x)
		}
		if v, ok := intFromAny(m["Flex"]); ok && v != 0 {
			fields = append(fields, fmt.Sprintf("Flex: %d", v))
		}
		if x, ok := columnWidthExpr(m["MinWidth"]); ok {
			fields = append(fields, "MinWidth: "+x)
		}
		if x, ok := columnWidthExpr(m["MaxWidth"]); ok {
			fields = append(fields, "MaxWidth: "+x)
		}
		if v, ok := m["Resizable"].(bool); ok && v {
			fields = append(fields, "Resizable: true")
		}
		if v, ok := m["HideTitle"].(bool); ok && v {
			fields = append(fields, "HideTitle: true")
		}
		if v, ok := m["RowIcon"].(bool); ok && v {
			fields = append(fields, "RowIcon: true")
		}
		if v, ok := m["Sortable"].(bool); ok && v {
			fields = append(fields, "Sortable: true")
		}
		if s, ok := m["CellType"].(string); ok && s != "" {
			fields = append(fields, fmt.Sprintf("CellType: %s", strconv.Quote(s)))
		}
		if s, ok := m["Field"].(string); ok && s != "" {
			fields = append(fields, fmt.Sprintf("Field: %s", strconv.Quote(s)))
		}
		if s, ok := m["ValueKind"].(string); ok && s != "" {
			fields = append(fields, fmt.Sprintf("ValueKind: %s", strconv.Quote(s)))
		}
		if s, ok := m["FilterKind"].(string); ok && s != "" && s != columnFilterKindNames[0] {
			fields = append(fields, "FilterKind: inputs.FilterKind"+s)
		}
		if v, ok := m["NoFilter"].(bool); ok && v {
			fields = append(fields, "NoFilter: true")
		}
		if s, ok := m["Align"].(string); ok && s != "" && s != columnAlignNames[0] {
			fields = append(fields, "Align: inputs.ColumnAlign"+s)
		}
		// ValueStyleIcon is the zero value, so it stays implicit in the emitted
		// literal the way every other default does.
		if s, ok := m["ValueStyle"].(string); ok && s != "" && s != columnValueStyleNames[0] {
			fields = append(fields, "ValueStyle: inputs.ValueStyle"+s)
		}
		if icons := asIfaceSlice(m["ValueIcons"]); len(icons) > 0 {
			var parts []string
			for _, raw := range icons {
				em, _ := raw.(map[string]interface{})
				if em == nil {
					continue
				}
				val, _ := em["Value"].(string)
				ico, _ := em["Icon"].(string)
				elem := fmt.Sprintf("Value: %s, Icon: %s", strconv.Quote(val), strconv.Quote(ico))
				if lbl, _ := em["Label"].(string); lbl != "" {
					elem += ", Label: " + strconv.Quote(lbl)
				}
				// A neutral tone is the zero value and emits nothing.
				if tn := toneWordToName(func() string { w, _ := em["Tone"].(string); return w }()); tn != "" {
					elem += ", Tone: inputs.Tone" + tn
				}
				if cs, _ := em["Color"].(string); cs != "" {
					if lit, _, ok := scalarToGoLit(cs, "theme.ColorValue"); ok {
						elem += ", Color: " + lit
					}
				}
				parts = append(parts, "inputs.ValueIcon{"+elem+"}")
			}
			if len(parts) > 0 {
				fields = append(fields, "ValueIcons: []inputs.ValueIcon{"+strings.Join(parts, ", ")+"}")
			}
		}
		if parts := asIfaceSlice(m["TextParts"]); len(parts) > 0 {
			var elems []string
			for _, raw := range parts {
				em, _ := raw.(map[string]interface{})
				if em == nil {
					continue
				}
				field, _ := em["Field"].(string)
				elem := "Field: " + strconv.Quote(field)
				if name, _ := em["Style"].(string); name != "" && name != textPartStyleNames[0] && indexOfName(textPartStyleNames, name) >= 0 {
					elem += ", Style: inputs.TextPart" + name
				}
				if sep, _ := em["Separator"].(string); sep != "" {
					elem += ", Separator: " + strconv.Quote(sep)
				}
				elems = append(elems, "{"+elem+"}")
			}
			if len(elems) > 0 {
				fields = append(fields, "TextParts: []inputs.TextPart{"+strings.Join(elems, ", ")+"}")
			}
		}
		if s, ok := m["Aggregate"].(string); ok && s != "" && s != columnAggregateNames[0] && indexOfName(columnAggregateNames, s) >= 0 {
			fields = append(fields, "Aggregate: inputs.Aggregate"+s)
		}
		if tm, ok := m["CellTemplate"].(map[string]interface{}); ok {
			if lit, ok := emitCellTemplateProp(tm); ok {
				fields = append(fields, "CellTemplate: "+lit)
			}
		}
		if em, ok := m["Editor"].(map[string]interface{}); ok {
			if lit, ok := emitCellEditorLit(em); ok {
				fields = append(fields, "Editor: "+lit)
			}
		}
		b.WriteString("inputs.TreeColumn{")
		b.WriteString(strings.Join(fields, ", "))
		b.WriteString("}")
	}
	b.WriteString("})")
	return b.String()
}

// emitCellTemplateProp renders the props-level CellTemplate map
// ({"Widget": string, "Variant": string, "Set": map[string]interface{},
// "Props": map[string]interface{}}) as the
// `&inputs.CellTemplate{Widget: "…", Variant: "…", Set: map[string]string{…},
// Props: map[string]string{…}}` literal decodeCellTemplateProp reads back —
// the same spelling as datasetio.emitCellTemplate (kept as a copy: sourcetrip
// must not import datasetio). An empty Variant, or an absent or empty Set or
// Props, is omitted; Set and Props keys are sorted so re-saving without an
// edit is byte-stable. ok is false when the map carries no Widget or a
// Set/Props value is not a string, so the emitter skips it instead of writing
// an invalid literal.
func emitCellTemplateProp(tm map[string]interface{}) (string, bool) {
	w, _ := tm["Widget"].(string)
	if w == "" {
		return "", false
	}
	parts := []string{"Widget: " + strconv.Quote(w)}
	if v, ok := tm["Variant"].(string); ok && v != "" {
		parts = append(parts, "Variant: "+strconv.Quote(v))
	}
	if sm, ok := tm["Set"].(map[string]interface{}); ok && len(sm) > 0 {
		keys := make([]string, 0, len(sm))
		vals := make(map[string]string, len(sm))
		for k, v := range sm {
			s, ok := v.(string)
			if !ok {
				return "", false
			}
			keys = append(keys, k)
			vals[k] = s
		}
		sort.Strings(keys)
		pairs := make([]string, len(keys))
		for i, k := range keys {
			pairs[i] = fmt.Sprintf("%s: %s", strconv.Quote(k), strconv.Quote(vals[k]))
		}
		parts = append(parts, "Set: map[string]string{"+strings.Join(pairs, ", ")+"}")
	}
	if pm, ok := tm["Props"].(map[string]interface{}); ok && len(pm) > 0 {
		keys := make([]string, 0, len(pm))
		vals := make(map[string]string, len(pm))
		for k, v := range pm {
			s, ok := v.(string)
			if !ok {
				return "", false
			}
			keys = append(keys, k)
			vals[k] = s
		}
		sort.Strings(keys)
		pairs := make([]string, len(keys))
		for i, k := range keys {
			pairs[i] = fmt.Sprintf("%s: %s", strconv.Quote(k), strconv.Quote(vals[k]))
		}
		parts = append(parts, "Props: map[string]string{"+strings.Join(pairs, ", ")+"}")
	}
	return "&inputs.CellTemplate{" + strings.Join(parts, ", ") + "}", true
}

// --- Chart frames: SetFrames literal <-> []map ------------------------------
// emitChartFramesLit renders props["Frames"] (canonical [{Name, Columns:
// [{Name, Kind, Values}]}]) as a `c.SetFrames(data.NewFrame(...), ...)`
// argument list. Columns arrive pre-validated from the composite; anything
// unrenderable is skipped, and no frames at all reports false so the call
// itself is omitted.
func emitChartFramesLit(frames []interface{}) (string, bool) {
	var parts []string
	for _, f := range frames {
		m, ok := f.(map[string]interface{})
		if !ok {
			continue
		}
		name, _ := m["Name"].(string)
		var cols []string
		for _, c := range asIfaceSlice(m["Columns"]) {
			cm, ok := c.(map[string]interface{})
			if !ok {
				continue
			}
			cname, _ := cm["Name"].(string)
			kind, _ := cm["Kind"].(string)
			if cname == "" {
				continue
			}
			switch kind {
			case "string":
				ss := stringsFromAny(cm["Values"])
				if len(ss) == 0 {
					continue
				}
				cols = append(cols, fmt.Sprintf("data.StringField(%s, %s)",
					strconv.Quote(cname), goStringSliceLit(ss)))
			case "number":
				ff := floatsFromAny(cm["Values"])
				if len(ff) == 0 {
					continue
				}
				var nums []string
				for _, f := range ff {
					nums = append(nums, strconv.FormatFloat(f, 'g', -1, 64))
				}
				cols = append(cols, fmt.Sprintf("data.NumberField(%s, []float64{%s})",
					strconv.Quote(cname), strings.Join(nums, ", ")))
			default:
				continue
			}
		}
		if len(cols) == 0 {
			continue
		}
		parts = append(parts, fmt.Sprintf("data.NewFrame(%s, %s)",
			strconv.Quote(name), strings.Join(cols, ", ")))
	}
	if len(parts) == 0 {
		return "", false
	}
	return strings.Join(parts, ", "), true
}

// floatsFromAny normalizes numeric values (ints, int64s and floats —
// JSON only has the one number) into []float64, dropping the rest.
func floatsFromAny(raw interface{}) []float64 {
	var out []float64
	for _, e := range asIfaceSlice(raw) {
		switch n := e.(type) {
		case int:
			out = append(out, float64(n))
		case int64:
			out = append(out, float64(n))
		case float64:
			out = append(out, n)
		}
	}
	return out
}

// decodeChartFramesCall parses a `c.SetFrames(data.NewFrame(...), ...)`
// argument list back into the canonical Frames shape emitChartFramesLit
// writes: [{Name, Columns: [{Name, Kind, Values}]}]. Values come back as
// []any of strings (string columns) or float64s (number columns) — the
// same normalized form the composite produces, so the value re-emits
// byte-identically.
func decodeChartFramesCall(args []ast.Expr) ([]interface{}, bool) {
	var out []interface{}
	for _, a := range args {
		call, ok := a.(*ast.CallExpr)
		if !ok || selName(call.Fun) != "NewFrame" {
			return nil, false
		}
		if len(call.Args) < 1 {
			return nil, false
		}
		name, err := stringLit(call.Args[0])
		if err != nil {
			return nil, false
		}
		var cols []interface{}
		for _, fa := range call.Args[1:] {
			fc, ok := fa.(*ast.CallExpr)
			if !ok {
				return nil, false
			}
			var kind string
			switch selName(fc.Fun) {
			case "StringField":
				kind = "string"
			case "NumberField":
				kind = "number"
			default:
				return nil, false
			}
			if len(fc.Args) != 2 {
				return nil, false
			}
			cname, err := stringLit(fc.Args[0])
			if err != nil {
				return nil, false
			}
			lit, ok := fc.Args[1].(*ast.CompositeLit)
			if !ok {
				return nil, false
			}
			var vals []interface{}
			if kind == "string" {
				for _, s := range parseStringSliceLit(lit) {
					vals = append(vals, s)
				}
			} else {
				for _, el := range lit.Elts {
					f, err := floatLit(el)
					if err != nil {
						return nil, false
					}
					vals = append(vals, f)
				}
			}
			cols = append(cols, map[string]interface{}{"Name": cname, "Kind": kind, "Values": vals})
		}
		out = append(out, map[string]interface{}{"Name": name, "Columns": cols})
	}
	return out, true
}

// columnWidthFromExpr reads a TreeColumn Width / MinWidth / MaxWidth value:
// an integer literal → int (the raw pixel form, unchanged), a
// `theme.Active().Tokens.Space(<n>)` call → the theme.SpaceValue storage
// string ("space:<n>"), a `theme.Active().Tokens.Space(theme.<Name>)` call
// → "space:<Name>". ok is false for any other shape.
func columnWidthFromExpr(e ast.Expr) (interface{}, bool) {
	if n, err := intLit(e); err == nil {
		return n, true
	}
	call, ok := e.(*ast.CallExpr)
	if !ok || selName(call.Fun) != "Space" || len(call.Args) != 1 {
		return nil, false
	}
	if name, ok := spaceArgName(call.Args[0]); ok {
		v, _ := theme.NamedSpace(name)
		return v.String(), true
	}
	lit, ok := call.Args[0].(*ast.BasicLit)
	if !ok || (lit.Kind != token.INT && lit.Kind != token.FLOAT) {
		return nil, false
	}
	f, err := strconv.ParseFloat(lit.Value, 64)
	if err != nil {
		return nil, false
	}
	return theme.UnitsSpace(f).String(), true
}

// decodeTreeColumnsLit parses a `[]inputs.TreeColumn{{Title: "…", …}, …}`
// composite literal into a []interface{} of maps suitable for props["Columns"].
func decodeTreeColumnsLit(e ast.Expr) ([]interface{}, bool) {
	lit, ok := e.(*ast.CompositeLit)
	if !ok {
		return nil, false
	}
	// Any element or key this reader does not model fails the whole literal,
	// so goread carries the SetColumns call verbatim instead of rebuilding a
	// narrower column list and deleting what it did not understand.
	var cols []interface{}
	for _, elt := range lit.Elts {
		cl, ok := elt.(*ast.CompositeLit)
		if !ok {
			return nil, false
		}
		m := map[string]interface{}{}
		for _, kv := range cl.Elts {
			kvExpr, ok := kv.(*ast.KeyValueExpr)
			if !ok {
				return nil, false
			}
			key, ok := kvExpr.Key.(*ast.Ident)
			if !ok {
				return nil, false
			}
			switch key.Name {
			case "Title", "CellType", "Field", "ValueKind":
				v, e := stringLit(kvExpr.Value)
				if e != nil {
					return nil, false
				}
				m[key.Name] = v
			case "Sizing":
				// `inputs.ColumnFixed` (or a bare `ColumnFixed` in-package) —
				// store the mode name, matching what the emitter writes back.
				v, ok := columnSizingIdent(kvExpr.Value)
				if !ok {
					return nil, false
				}
				m["Sizing"] = v
			case "Flex":
				v, e := intLit(kvExpr.Value)
				if e != nil {
					return nil, false
				}
				m[key.Name] = v
			case "Width", "MinWidth", "MaxWidth":
				v, ok := columnWidthFromExpr(kvExpr.Value)
				if !ok {
					return nil, false
				}
				m[key.Name] = v
			case "Resizable", "Sortable", "NoFilter", "HideTitle", "RowIcon":
				v, e := boolLit(kvExpr.Value)
				if e != nil {
					return nil, false
				}
				m[key.Name] = v
			case "FilterKind":
				v, ok := columnEnumIdent(kvExpr.Value, "FilterKind", columnFilterKindNames)
				if !ok {
					return nil, false
				}
				m["FilterKind"] = v
			case "Align":
				v, ok := columnEnumIdent(kvExpr.Value, "ColumnAlign", columnAlignNames)
				if !ok {
					return nil, false
				}
				m["Align"] = v
			case "ValueIcons":
				v, ok := decodeValueIconsLit(kvExpr.Value)
				if !ok {
					return nil, false
				}
				m["ValueIcons"] = v
			case "TextParts":
				v, ok := decodeTextPartsLit(kvExpr.Value)
				if !ok {
					return nil, false
				}
				m["TextParts"] = v
			case "Aggregate":
				v, ok := columnEnumIdent(kvExpr.Value, "Aggregate", columnAggregateNames)
				if !ok {
					return nil, false
				}
				m["Aggregate"] = v
			case "ValueStyle":
				v, ok := columnEnumIdent(kvExpr.Value, "ValueStyle", columnValueStyleNames)
				if !ok {
					return nil, false
				}
				m["ValueStyle"] = v
			case "CellTemplate":
				v, ok := decodeCellTemplateProp(kvExpr.Value)
				if !ok {
					return nil, false
				}
				m["CellTemplate"] = v
			case "Editor":
				v, ok := decodeCellEditorLit(kvExpr.Value)
				if !ok {
					return nil, false
				}
				m["Editor"] = v
			default:
				return nil, false
			}
		}
		cols = append(cols, m)
	}
	return cols, len(cols) > 0
}

// decodeCellTemplateProp reads `&inputs.CellTemplate{Widget: "<name>",
// Variant: "<look>", Set: map[string]string{"<k>": "<v>", ...}, Props:
// map[string]string{"<k>": "<v>", ...}}` (the leading & optional) into the
// props-level map form {"Widget": string, "Variant": string, "Set":
// map[string]interface{}, "Props": map[string]interface{}}. Variant, Set and
// Props may be absent; an empty Set or Props is not stored. Any other shape —
// a non-string key or value, an unknown key such as Extra:, an empty Widget,
// nil — fails, as an unknown column key does.
func decodeCellTemplateProp(e ast.Expr) (map[string]interface{}, bool) {
	if u, ok := e.(*ast.UnaryExpr); ok && u.Op == token.AND {
		e = u.X
	}
	cl, ok := e.(*ast.CompositeLit)
	if !ok {
		return nil, false
	}
	out := map[string]interface{}{}
	for _, el := range cl.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			return nil, false
		}
		key, ok := kv.Key.(*ast.Ident)
		if !ok {
			return nil, false
		}
		switch key.Name {
		case "Widget":
			s, err := stringLit(kv.Value)
			if err != nil || s == "" {
				return nil, false
			}
			out["Widget"] = s
		case "Variant":
			s, err := stringLit(kv.Value)
			if err != nil {
				return nil, false
			}
			out["Variant"] = s
		case "Set":
			m, ok := kv.Value.(*ast.CompositeLit)
			if !ok {
				return nil, false
			}
			set := map[string]interface{}{}
			for _, p := range m.Elts {
				pkv, ok := p.(*ast.KeyValueExpr)
				if !ok {
					return nil, false
				}
				k, err := stringLit(pkv.Key)
				if err != nil {
					return nil, false
				}
				v, err := stringLit(pkv.Value)
				if err != nil {
					return nil, false
				}
				set[k] = v
			}
			if len(set) > 0 {
				out["Set"] = set
			}
		case "Props":
			m, ok := kv.Value.(*ast.CompositeLit)
			if !ok {
				return nil, false
			}
			props := map[string]interface{}{}
			for _, p := range m.Elts {
				pkv, ok := p.(*ast.KeyValueExpr)
				if !ok {
					return nil, false
				}
				k, err := stringLit(pkv.Key)
				if err != nil {
					return nil, false
				}
				v, err := stringLit(pkv.Value)
				if err != nil {
					return nil, false
				}
				props[k] = v
			}
			if len(props) > 0 {
				out["Props"] = props
			}
		default:
			return nil, false
		}
	}
	if _, ok := out["Widget"].(string); !ok {
		return nil, false
	}
	return out, true
}

// decodeValueIconsLit parses a `[]inputs.ValueIcon{...}` composite literal
// into a []interface{} of {"Value", "Icon", optional "Color"} maps. Each element accepts the
// repeated type name (`inputs.ValueIcon{...}`, `ValueIcon{...}`) or the bare
// elided form (`{...}`). Any other key or non-string value fails the whole
// literal, as an unknown column key does.
func decodeValueIconsLit(e ast.Expr) ([]interface{}, bool) {
	lit, ok := e.(*ast.CompositeLit)
	if !ok {
		return nil, false
	}
	var out []interface{}
	for _, elt := range lit.Elts {
		cl, ok := elt.(*ast.CompositeLit)
		if !ok {
			return nil, false
		}
		if cl.Type != nil {
			switch t := cl.Type.(type) {
			case *ast.Ident:
				if t.Name != "ValueIcon" {
					return nil, false
				}
			case *ast.SelectorExpr:
				if t.Sel.Name != "ValueIcon" {
					return nil, false
				}
			default:
				return nil, false
			}
		}
		m := map[string]interface{}{}
		for _, kv := range cl.Elts {
			kvExpr, ok := kv.(*ast.KeyValueExpr)
			if !ok {
				return nil, false
			}
			key, ok := kvExpr.Key.(*ast.Ident)
			if !ok {
				return nil, false
			}
			switch key.Name {
			case "Value", "Icon", "Label":
				v, err := stringLit(kvExpr.Value)
				if err != nil {
					return nil, false
				}
				m[key.Name] = v
			case "Tone":
				// `inputs.ToneInfo` (or a bare `ToneInfo`) — the tone's wire
				// word ("info"), the same shape the emitter writes back.
				v, ok := toneIdent(kvExpr.Value)
				if !ok {
					return nil, false
				}
				if v != "" {
					m["Tone"] = v
				}
			case "Color":
				v, ok := colorValueExprToString(kvExpr.Value)
				if !ok {
					return nil, false
				}
				m["Color"] = v
			default:
				return nil, false
			}
		}
		if _, ok := m["Value"]; !ok {
			return nil, false
		}
		if _, ok := m["Icon"]; !ok {
			m["Icon"] = ""
		}
		out = append(out, m)
	}
	if len(out) == 0 {
		return nil, false
	}
	return out, true
}

// textPartStyleNames are the inputs.TextPartStyle members by bare name, in
// value order ("Body" is the zero value and stays implicit in a literal).
var textPartStyleNames = []string{"Body", "Strong", "Muted", "Caption"}

func indexOfName(names []string, want string) int {
	for i, n := range names {
		if n == want {
			return i
		}
	}
	return -1
}

// decodeTextPartsLit parses a `[]inputs.TextPart{...}` composite literal into a
// []interface{} of {"Field", "Style", optional "Separator"} maps; Style is the
// bare name ("Body" when the literal omits it). Each element accepts the
// repeated type name (`inputs.TextPart{...}`, `TextPart{...}`) or the elided
// form (`{...}`); Style is `inputs.TextPart<Name>` or bare `TextPart<Name>`.
// Any other key or non-literal value fails the whole literal, as for
// ValueIcons.
func decodeTextPartsLit(e ast.Expr) ([]interface{}, bool) {
	lit, ok := e.(*ast.CompositeLit)
	if !ok {
		return nil, false
	}
	var out []interface{}
	for _, elt := range lit.Elts {
		cl, ok := elt.(*ast.CompositeLit)
		if !ok {
			return nil, false
		}
		if cl.Type != nil {
			switch t := cl.Type.(type) {
			case *ast.Ident:
				if t.Name != "TextPart" {
					return nil, false
				}
			case *ast.SelectorExpr:
				if t.Sel.Name != "TextPart" {
					return nil, false
				}
			default:
				return nil, false
			}
		}
		m := map[string]interface{}{"Style": textPartStyleNames[0]}
		for _, kv := range cl.Elts {
			kvExpr, ok := kv.(*ast.KeyValueExpr)
			if !ok {
				return nil, false
			}
			key, ok := kvExpr.Key.(*ast.Ident)
			if !ok {
				return nil, false
			}
			switch key.Name {
			case "Field", "Separator":
				v, err := stringLit(kvExpr.Value)
				if err != nil {
					return nil, false
				}
				m[key.Name] = v
			case "Style":
				v, ok := columnEnumIdent(kvExpr.Value, "TextPart", textPartStyleNames)
				if !ok {
					return nil, false
				}
				m["Style"] = v
			default:
				return nil, false
			}
		}
		if _, ok := m["Field"]; !ok {
			return nil, false
		}
		out = append(out, m)
	}
	if len(out) == 0 {
		return nil, false
	}
	return out, true
}

// columnFilterKindNames and columnAlignNames are the TreeColumn enum members a
// column literal may spell, by the bare name the props store ("Text" for
// inputs.FilterKindText). Auto is the zero value and stays implicit: the
// emitter omits it and a hand-written inputs.ColumnAlignAuto normalises to
// omitted, the way FilterKindAuto does.
var (
	columnFilterKindNames = []string{"Auto", "Text", "Number", "Enum", "Date", "Flag"}
	columnAlignNames      = []string{"Auto", "Left", "Center", "Right"}
	columnAggregateNames  = []string{"None", "Sum", "Count", "Average", "Min", "Max"}
	// columnValueStyleNames are the inputs.ValueStyle members by bare name, in
	// value order ("Icon" is the zero value and stays implicit in a literal).
	columnValueStyleNames = []string{"Icon", "Chip"}
)

// columnEnumIdent reads `inputs.<prefix><Name>` (or the bare `<prefix><Name>`)
// and returns Name when it is one of names.
func columnEnumIdent(e ast.Expr, prefix string, names []string) (string, bool) {
	var id string
	switch v := e.(type) {
	case *ast.Ident:
		id = v.Name
	case *ast.SelectorExpr:
		id = v.Sel.Name
	default:
		return "", false
	}
	name := strings.TrimPrefix(id, prefix)
	for _, n := range names {
		if n == name {
			return name, true
		}
	}
	return "", false
}

// toneIdent reads a ValueIcon Tone out of a column literal — either
// `inputs.ToneInfo` or a bare `ToneInfo` — and returns the tone's wire word
// ("info"), the shape the emitter writes back. Neutral is the zero value and
// is accepted but yields the empty word, so it emits nothing on save.
func toneIdent(e ast.Expr) (string, bool) {
	var id string
	switch v := e.(type) {
	case *ast.Ident:
		id = v.Name
	case *ast.SelectorExpr:
		id = v.Sel.Name
	default:
		return "", false
	}
	name, found := strings.CutPrefix(id, "Tone")
	if !found || name == "" {
		return "", false
	}
	if name == "Neutral" {
		return "", true
	}
	t := inputs.ParseTone(name)
	if t != inputs.ToneNeutral && t.String() == strings.ToLower(name) {
		return t.String(), true
	}
	return "", false
}

// toneWordToName is the inverse of toneIdent: a tone's wire word ("info") to
// the Go member name ("Info") the emitter writes.
func toneWordToName(word string) string {
	t := inputs.ParseTone(word)
	if t == inputs.ToneNeutral {
		return ""
	}
	switch t {
	case inputs.ToneInfo:
		return "Info"
	case inputs.ToneSuccess:
		return "Success"
	case inputs.ToneWarning:
		return "Warning"
	case inputs.ToneError:
		return "Error"
	case inputs.TonePrimary:
		return "Primary"
	}
	return ""
}

// --- Tree rows: recursive TreeNode literal <-> []map ----------------------

// emitTreeNodeChildren renders a []interface{} of TreeNode maps as a
// `[]*inputs.TreeNode{ &inputs.TreeNode{...}, ... }` Go literal, recursing
// into each node's Children. Only the editable fields (Label / Expanded /
// IsSubheader / Children) are emitted; absent/zero ones are omitted.
func emitTreeNodeChildren(rows []interface{}) string {
	var b strings.Builder
	b.WriteString("[]*inputs.TreeNode{")
	for i, r := range rows {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(emitTreeNodeLit(r))
	}
	b.WriteString("}")
	return b.String()
}

func emitTreeNodeLit(r interface{}) string {
	m, _ := r.(map[string]interface{})
	var fields []string
	if s, ok := m["Label"].(string); ok && s != "" {
		fields = append(fields, fmt.Sprintf("Label: %s", strconv.Quote(s)))
	}
	if b, ok := m["Expanded"].(bool); ok && b {
		fields = append(fields, "Expanded: true")
	}
	if b, ok := m["IsSubheader"].(bool); ok && b {
		fields = append(fields, "IsSubheader: true")
	}
	if texts := asIfaceSlice(m["Texts"]); hasTextsContent(texts) {
		fields = append(fields, "Texts: "+emitStringSliceLit(texts))
	}
	if kids := asIfaceSlice(m["Children"]); len(kids) > 0 {
		fields = append(fields, "Children: "+emitTreeNodeChildren(kids))
	}
	return "&inputs.TreeNode{" + strings.Join(fields, ", ") + "}"
}

// hasTextsContent reports whether texts carries any non-empty entry. A
// row whose Texts slice is all "" (or empty) is indistinguishable from
// one with no Texts at all, so we drop the field to keep emitted source
// terse — the default cell renderer treats missing slots as "".
func hasTextsContent(texts []interface{}) bool {
	for _, t := range texts {
		if s, _ := t.(string); s != "" {
			return true
		}
	}
	return false
}

// emitStringSliceLit renders a []interface{} of strings as a
// `[]string{"a", "b"}` Go literal. Non-string entries are coerced via
// fmt.Sprint so a malformed prop produces compiling output rather than
// a panic — sourcetrip's contract is "always emit valid Go even when the
// inputs aren't ideal".
func emitStringSliceLit(items []interface{}) string {
	var b strings.Builder
	b.WriteString("[]string{")
	for i, item := range items {
		if i > 0 {
			b.WriteString(", ")
		}
		s, ok := item.(string)
		if !ok {
			s = fmt.Sprint(item)
		}
		b.WriteString(strconv.Quote(s))
	}
	b.WriteString("}")
	return b.String()
}

// decodeTreeRootLit decodes the `&inputs.TreeNode{...}` literal passed to
// SetRoot and returns its Children as a []interface{} of TreeNode maps —
// the form props["Rows"] uses. The root node itself is a holder; only its
// Children are the user's rows. Returns (nil, false) if the expression
// isn't the expected literal.
func decodeTreeRootLit(e ast.Expr) ([]interface{}, bool) {
	m, ok := decodeTreeNodeLit(e)
	if !ok {
		return nil, false
	}
	return asIfaceSlice(m["Children"]), true
}

// decodeTreeNodeLit decodes a single `&inputs.TreeNode{...}` literal (a
// pointer to a composite literal) into a map with Label / Expanded /
// IsSubheader / Children keys, recursing into the Children element list.
func decodeTreeNodeLit(e ast.Expr) (map[string]interface{}, bool) {
	un, ok := e.(*ast.UnaryExpr)
	if !ok || un.Op != token.AND {
		return nil, false
	}
	cl, ok := un.X.(*ast.CompositeLit)
	if !ok {
		return nil, false
	}
	m := map[string]interface{}{}
	for _, el := range cl.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		key, ok := kv.Key.(*ast.Ident)
		if !ok {
			continue
		}
		switch key.Name {
		case "Label":
			if s, err := stringLit(kv.Value); err == nil {
				m["Label"] = s
			}
		case "Expanded":
			if b, err := boolLit(kv.Value); err == nil {
				m["Expanded"] = b
			}
		case "IsSubheader":
			if b, err := boolLit(kv.Value); err == nil {
				m["IsSubheader"] = b
			}
		case "Texts":
			m["Texts"] = decodeStringSliceLit(kv.Value)
		case "Children":
			m["Children"] = decodeTreeNodeChildren(kv.Value)
		}
	}
	return m, true
}

// decodeStringSliceLit decodes a `[]string{"a", "b"}` composite literal
// into a []interface{} of strings (matching the shape props carry).
// Non-string element exprs are skipped; that means a malformed literal
// degrades to fewer entries rather than crashing the parser.
func decodeStringSliceLit(e ast.Expr) []interface{} {
	cl, ok := e.(*ast.CompositeLit)
	if !ok {
		return nil
	}
	out := make([]interface{}, 0, len(cl.Elts))
	for _, el := range cl.Elts {
		if s, err := stringLit(el); err == nil {
			out = append(out, s)
		}
	}
	return out
}

// decodeTreeNodeChildren decodes a `[]*inputs.TreeNode{ ... }` composite
// literal into a []interface{} of TreeNode maps.
func decodeTreeNodeChildren(e ast.Expr) []interface{} {
	cl, ok := e.(*ast.CompositeLit)
	if !ok {
		return nil
	}
	var out []interface{}
	for _, el := range cl.Elts {
		// Elements are usually &inputs.TreeNode{...}; tolerate a bare
		// composite literal too (inputs.TreeNode{...} without &).
		if m, ok := decodeTreeNodeLit(el); ok {
			out = append(out, m)
			continue
		}
		if inner, ok := el.(*ast.CompositeLit); ok {
			if m, ok := decodeTreeNodeLit(&ast.UnaryExpr{Op: token.AND, X: inner}); ok {
				out = append(out, m)
			}
		}
	}
	return out
}

// Keep the display import (Spacer etc. instantiation goes through the
// generated Constructors, but the package alias is referenced indirectly
// via fmt.Sprintf("%T")). This var ensures the import isn't pruned by a
// future refactor that loses the only reference.
var _ = inputs.NewSpacer

// explicitZeroLit returns the Go literal of raw when f is a scalar field and
// raw is its zero value ("false", "0", `""`).
func explicitZeroLit(f widgetschema.Field, raw interface{}) (string, bool) {
	if f.Element != nil || len(f.EnumOptions) > 0 {
		return "", false
	}
	switch f.GoType {
	case "bool":
		if b, ok := raw.(bool); ok && !b {
			return "false", true
		}
	case "string":
		if s, ok := raw.(string); ok && s == "" {
			return `""`, true
		}
	case "int", "int8", "int16", "int32", "int64":
		if _, ok := intFromAny(raw); ok && coerceInt(raw) == 0 {
			return "0", true
		}
	case "float64", "float32":
		switch raw.(type) {
		case float64, float32, int, int64:
			if coerceFloat(raw) == 0 {
				return "0", true
			}
		}
	}
	return "", false
}

// dropZeroDefaults deletes a scalar prop that the source set to its zero value
// where the widget's own default is already zero — `button.Checkable = false`
// on a button that is not checkable. The emitter omits such a field (it only
// writes an explicit zero over a non-zero default), so keeping the prop would
// make the document read back different from the one the emit was written
// from; and nothing is lost, the assignment was a no-op.
func dropZeroDefaults(typeName, id string, props map[string]interface{}) {
	schema, ok := widgetschema.WidgetRegistry[typeName]
	if !ok {
		return
	}
	var zeroFields []widgetschema.Field
	for _, f := range schema.ConfigFields {
		if raw, present := props[f.Name]; present && f.Get != nil {
			if _, isZero := explicitZeroLit(f, raw); isZero {
				zeroFields = append(zeroFields, f)
			}
		}
	}
	if len(zeroFields) == 0 {
		return
	}
	w := Construct(typeName, id, nil)
	if w == nil {
		return
	}
	if vn, _ := props["VariantName"].(string); vn != "" {
		_ = glimcat.ApplyVariant(w, catalogBaseName(typeName), vn)
	}
	for _, f := range zeroFields {
		if def := f.Get(w); def == nil || reflect.ValueOf(def).IsZero() {
			delete(props, f.Name)
		}
	}
}

// isZeroEnumLit reports whether lit spells the zero-valued option of an enum
// field (ShapeInherit): the default, so no setter line is written for it.
func isZeroEnumLit(f widgetschema.Field, lit string) bool {
	for _, o := range f.EnumOptions {
		if o.Value == 0 && (lit == o.Name || strings.HasSuffix(lit, "."+o.Name)) {
			return true
		}
	}
	return false
}
