// Package catalog is the garnish-side view over glimmer's widget catalog.
// It carries identity metadata only — Type, Description, Constructor name,
// Qualifier (subpackage), AcceptsChildren, GoType, Signals/Methods. The
// inspector, canvas instantiation, and the .glimmer.go round-trip are all
// driven by internal/widgetschema (the generated registry of struct fields)
// and internal/sourcetrip (the generic Construct/Emit/Parse). The catalog
// just enumerates "these are the widget types garnish exposes" plus the
// bridge identifiers each one needs (constructor name for AST lookup,
// qualifier for emitted imports, signal/method labels for the UML page).
//
// Glimmer owns the source of truth: every glimmer widget package registers
// its entry in glimmer.catalog at init() time, and this Registry reads those
// entries through glimcat.Get. The Registry also holds an overlay map for
// garnish-only concepts: project widgets (composite Build<Name>() functions
// in user .glimmer.go files) register themselves into the overlay via
// projectwidgets.RegisterAll, and goread synthesizes root stand-ins via
// RegisterRootType when it parses a hand-written receiver type.
package catalog

import (
	"fmt"
	"strings"

	glimcat "github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
)

// MaterialImportPath is the Go import path the exporter emits when a
// node uses an icon. Centralised here so the writer and reader stay in
// sync about the package alias.
const MaterialImportPath = "example.com/garnish/pkg/icons/material"

// UMLImportPath is the Go import path the exporter emits when a project
// contains a UML Diagram node. Same rationale as MaterialImportPath.
const UMLImportPath = "github.com/ricochet2200/glimmer/uml"

// SignalEntry and MethodEntry alias glimmer's catalog types so garnish call
// sites can keep using `entry.Signals[i].Name` etc. without depending on
// the glimcat package directly.
type SignalEntry = glimcat.SignalEntry
type SignalCase = glimcat.SignalCase
type SignalField = glimcat.SignalField
type MethodEntry = glimcat.MethodEntry

// BindOutput / BindInput alias glimmer's data-binding I/O metadata so the
// Configure-data wizard and gowrite emission can read a widget's bindable
// surface (Entry.Outputs / Entry.Inputs) without importing glimcat directly.
type BindOutput = glimcat.BindOutput
type BindInput = glimcat.BindInput

// FieldSpec is the curated per-widget config-field record glimmer publishes
// (one entry per editor-visible field, with display Label, semantic Type,
// and typed Get/Set). Aliased here so the inspector can consult Entry.ConfigFields
// without depending on glimcat directly.
type FieldSpec = glimcat.FieldSpec

// Variant / FieldOverride alias glimmer's unified variant descriptor so the
// designer authors and persists variants without importing glimcat directly.
type Variant = glimcat.Variant
type FieldOverride = glimcat.FieldOverride

// ApplyVariant configures live widget w for the named variant of base (style
// seam + field overrides). Facade over glimcat.
func ApplyVariant(w core.Widget, base, name string) error {
	return glimcat.ApplyVariant(w, base, name)
}

// Variants returns the registered variant names for base, sorted. Facade over
// glimcat.
func Variants(base string) []string { return glimcat.Variants(base) }

// VariantInfo pairs a variant name with its built-in flag. Aliased from glimcat.
type VariantInfo = glimcat.VariantInfo

// VariantsInfo returns base's variants (built-in + project) with each one's
// BuiltIn flag, for a unified designer picker. Facade over glimcat.
func VariantsInfo(base string) []VariantInfo { return glimcat.VariantsInfo(base) }

// CustomVariants returns every project (non-built-in) variant across all bases —
// the authoritative set the designer persists. Facade over glimcat.
func CustomVariants() []Variant { return glimcat.CustomVariants() }

// OwnerVariants returns every variant shipped by owner — the authoritative set
// a single owner persists and unregisters. Facade over glimcat.
func OwnerVariants(owner string) []Variant { return glimcat.OwnerVariants(owner) }

// UnregisterVariant removes one variant.
func UnregisterVariant(base, name string) { glimcat.UnregisterVariant(base, name) }

// UnregisterOwner removes every variant shipped by owner (plugin unload, file
// close, project switch) without touching other owners. Facade over glimcat.
func UnregisterOwner(owner string) { glimcat.UnregisterOwner(owner) }

// RegisterVariant is a facade so the
// designer authors variants without importing glimcat directly.
func RegisterVariant(v Variant) { glimcat.RegisterVariant(v) }

// Entry is the catalog record for one widget type. The exported fields
// match the shape garnish has consumed historically; values are sourced
// from glimmer.catalog.Widget for shipped widgets, or supplied directly
// for overlay entries (project widgets, root stand-ins).
type Entry struct {
	Type        string
	Description string
	// Constructor is the glimmer constructor name this widget uses
	// (e.g. "NewButton"). The .glimmer.go reader uses this for reverse
	// lookup from a parsed AST call back to a widget Type.
	Constructor string
	// Qualifier is the subpackage import name used to qualify this
	// widget's constructor in emitted Go source ("containers" for
	// Container, "inputs" for Button, …). Empty means the widget lives
	// in a different package the catalog doesn't enumerate (project
	// widgets use the "widgets" package implicitly).
	Qualifier string
	// AcceptsChildren tells the designer whether dropping a widget onto
	// this type should nest the new widget as a child.
	AcceptsChildren bool
	// GoType is the qualified Go pointer type used in generated
	// MustFind[T] calls (e.g. "*uml.Diagram"). When empty,
	// ResolvedGoType falls back to "*glimmer." + Type.
	GoType string
	// Signals lists the typed events this widget broadcasts via
	// Publisher[T].
	Signals []SignalEntry
	// Methods lists the public methods that can be wired as subscriber
	// targets.
	Methods []MethodEntry
	// ConfigFields is the curated, ordered list of fields a designer should
	// expose for this widget — sourced from glimmer's catalog.Widget.Fields.
	// When non-empty, the inspector treats it as an allowlist over the
	// auto-generated widgetschema (so runtime-state fields like ScrollY and
	// preset-pinned fields like Table.SuppressHierarchy never appear).
	// Empty means "no curation declared" and the inspector falls back to
	// the full auto-generated field list.
	ConfigFields []FieldSpec
	// DisplayTypes lists the Go type strings this widget can render as a
	// cell display in a data-bound grid (e.g. ["string", "int",
	// "float64"]). Mirrored from glimmer's catalog.Widget.DisplayTypes so
	// the Configure-data wizard can filter the per-field Display dropdown by
	// intersecting the field's type with each registered widget's set.
	DisplayTypes []string

	// Outputs lists the widget's readable values usable as a data-binding
	// filter operand (mirrored from glimmer's catalog.Widget.Outputs). The
	// Configure-data wizard enumerates these when offering a widget as a
	// filter source; gowrite emits the accessor/subscribe calls they name.
	Outputs []BindOutput

	// Inputs lists the widget's settable scalars a value-sink binding can
	// write a query result into (mirrored from catalog.Widget.Inputs).
	Inputs []BindInput

	// DataShape declares what kind of data this widget binds to (mirrored
	// from catalog.Widget.DataShape). It is what routes a widget to the right
	// binding flow: the wizard reads the widget's own declaration instead of
	// matching its name against a hardcoded list, so a new data-bound widget
	// arrives already routed.
	DataShape glimcat.DataShape

	// isRootStandIn is set on entries synthesized by RegisterRootType for
	// a .glimmer.go document root. Such entries construct via
	// RootRegistryKey (*core.BaseWidget) rather than RegistryKey().
	isRootStandIn bool

	// rootBaseKey is the non-BaseWidget base a root stand-in's hand-written
	// struct embeds (e.g. "*dialogs.Dialog" for a dialog-authoring page).
	// Empty means the default *core.BaseWidget root. When set it is both the
	// construct key (ConstructKey) and the round-trip slot (RootRoundTripSlot),
	// since the embedded base is a real widget with its own schema. Only ever
	// set on stand-ins (isRootStandIn).
	rootBaseKey string
}

// rootableBases are the non-BaseWidget base types a document root may embed.
// A page whose receiver struct embeds one of these is constructed and
// round-tripped against that base's own widgetschema slot (rather than the
// generic BaseWidget/Container path). Keyed by registry key ("*pkg.Type").
var rootableBases = map[string]bool{
	"*dialogs.Dialog": true,
}

// IsRootableBase reports whether key names a base type garnish supports as a
// document root beyond the default *core.BaseWidget (e.g. "*dialogs.Dialog").
func IsRootableBase(key string) bool { return rootableBases[key] }

// RootBaseKey returns the non-BaseWidget base a document root embeds, or "" for
// the default BaseWidget/Container root. It resolves both a reopened page (a
// stand-in carrying rootBaseKey) and a fresh, never-saved page whose root is
// still the real widget type (e.g. Root.Type == "Dialog").
func RootBaseKey(e *Entry) string {
	if e == nil {
		return ""
	}
	if e.isRootStandIn {
		return e.rootBaseKey
	}
	if k := e.RegistryKey(); rootableBases[k] {
		return k
	}
	return ""
}

// RootRoundTripSlot returns the sourcetrip slot used to PARSE and EMIT a
// document root's own props: the embedded base's slot when the root embeds a
// rootable base, else the Container superset (RootRoundTripKey).
func RootRoundTripSlot(e *Entry) string {
	if k := RootBaseKey(e); k != "" {
		return k
	}
	return RootRoundTripKey
}

// ResolvedGoType returns the qualified Go pointer type for this widget,
// for use in generated MustFind[T] calls. Falls back to "*glimmer."+Type
// when GoType is empty (the historic default — most entries omit it).
func (e *Entry) ResolvedGoType() string {
	if e.GoType != "" {
		return e.GoType
	}
	return "*glimmer." + e.Type
}

// RegistryKey returns the key this widget has in widgetschema.WidgetRegistry
// and widgetschema.Constructors — "*<qualifier>.<Type>" (e.g.
// "*inputs.Button"). Used to bridge the catalog (which keys by the short
// Type name) to the generated registry / generic round-trip.
func (e *Entry) RegistryKey() string {
	q := e.Qualifier
	if q == "" {
		q = "glimmer"
	}
	return "*" + q + "." + e.Type
}

// ConstructKey is the widgetschema/sourcetrip key to use when constructing,
// emitting, or parsing this entry. Same as RegistryKey() for normal widgets;
// for a root stand-in (RegisterRootType) it's RootRegistryKey
// ("*core.BaseWidget") because there's no generated constructor for the
// hand-written receiver type — the canvas renders a BaseWidget acting as it.
func (e *Entry) ConstructKey() string {
	if e.isRootStandIn {
		if e.rootBaseKey != "" {
			// The struct embeds a real widget base (e.g. *dialogs.Dialog); the
			// canvas constructs a bare instance of that base as the shell and
			// lets the doc children populate it.
			return e.rootBaseKey
		}
		return RootRegistryKey
	}
	return e.RegistryKey()
}

// IsRootStandIn reports whether e was synthesized by RegisterRootType (so
// emit/parse code knows to route construction through *core.BaseWidget
// rather than e.RegistryKey()).
func (e *Entry) IsRootStandIn() bool { return e != nil && e.isRootStandIn }

// RootRegistryKey is the widgetschema/sourcetrip key used to construct a
// root stand-in: always the generic BaseWidget slot.
const RootRegistryKey = "*core.BaseWidget"

// RootRoundTripKey is the sourcetrip key used to PARSE and EMIT a document
// root's own props (not construction — see RootRegistryKey/ConstructKey). It's
// the Container slot, a superset of BaseWidget, so a root that embeds
// *inputs.Container (e.g. a scrolling panel root) round-trips its
// Variant / OverflowX / OverflowY field assignments. BaseWidget-rooted pages
// set none of those, so they're unaffected (Container shares every BaseWidget
// setter via embedding).
const RootRoundTripKey = "*inputs.Container"

// Registry is the garnish-facing widget catalog: an overlay over
// glimmer.catalog. Lookups consult the overlay first (for project widgets
// and root stand-ins), then fall through to glimcat.Get.
type Registry struct {
	overlays map[string]*Entry
	order    []string // overlay registration order
}

// New returns an empty Registry. Glimmer-shipped widgets are read through
// the overlay-then-glimcat fallthrough at Get time; nothing is seeded here.
func New() *Registry {
	return &Registry{overlays: map[string]*Entry{}}
}

// Register adds e to the overlay, overwriting any prior overlay entry under
// the same Type. Glimmer-shipped widget Types must not be passed in — they
// are read from glimmer.catalog and overlaying them would shadow the
// canonical entry. Order is preserved for first-seen Types so Types()
// returns a deterministic, registration-order list.
func (r *Registry) Register(e *Entry) {
	if _, exists := r.overlays[e.Type]; !exists {
		r.order = append(r.order, e.Type)
	}
	r.overlays[e.Type] = e
}

// RegisterRootType registers a synthesized overlay entry for a hand-written
// receiver type used as a .glimmer.go document root (e.g. "MainPage" from
// pages/main_page.glimmer.go). goread calls this when it parses a
// `func (recv *T) Build()` method and the catalog has no entry for T.
//
// The entry is a thin stand-in: it carries the real Type name and a GoType
// of "*<importPath-last-segment>.<T>" so MustFind / inspector reads are
// correct, but it routes construction through the generic BaseWidget path
// (RegistryKey == "*core.BaseWidget") because sourcetrip can't import the
// project's own package to build a literal *T. The canvas therefore renders
// the document's children under a BaseWidget acting as <T>; the real *T is
// only instantiated by the hand-written constructor at runtime.
//
// importPath may be "" when goread can't resolve it (no go.mod found); the
// GoType then falls back to the plain type name without a qualifier.
//
// baseKey is the registry key of the non-BaseWidget base the receiver struct
// embeds (e.g. "*dialogs.Dialog"), or "" for the default *core.BaseWidget
// root. When set, the entry constructs and round-trips against that base's
// schema instead of the generic BaseWidget/Container path.
func (r *Registry) RegisterRootType(typeName, importPath, baseKey string) *Entry {
	if e := r.overlays[typeName]; e != nil {
		return e
	}
	goType := "*" + typeName
	if importPath != "" {
		seg := importPath
		if i := strings.LastIndex(importPath, "/"); i >= 0 {
			seg = importPath[i+1:]
		}
		goType = "*" + seg + "." + typeName
	}
	if baseKey != "" && !rootableBases[baseKey] {
		// Unknown base — fall back to the BaseWidget root rather than emit a
		// construct key sourcetrip can't resolve.
		baseKey = ""
	}
	e := &Entry{
		Type:            typeName,
		Description:     "Document root — see the sibling .go file for the struct definition.",
		Constructor:     "New" + typeName,
		Qualifier:       "core", // RegistryKey -> *core.BaseWidget; see RootRegistryKey
		AcceptsChildren: true,
		GoType:          goType,
		isRootStandIn:   true,
		rootBaseKey:     baseKey,
	}
	r.Register(e)
	return e
}

// Get returns the registered Entry for typ, or nil when typ is unknown.
// Overlay entries shadow glimmer-shipped entries with the same Type — that
// is the existing semantics that lets a project widget named "Button" beat
// glimmer's Button if a user is careless. The DoesNotShadowBuiltins test
// in projectwidgets/ relies on overlay-first ordering being preserved.
// legacyTypeAliases remaps display / cell-type names that once named a widget
// garnish no longer ships onto their current equivalent, so a project saved
// against an older palette still resolves. Glimmer carries no aliases —
// names are canonical — so these point at a *different* widget chosen as the
// closest replacement: the removed HSV ColorChooser resolves to ColorField,
// the color.RGBA editor.
var legacyTypeAliases = map[string]string{
	"ColorChooser": "ColorField",
	// Former glimmer catalog aliases, removed from the catalog so glimmer
	// carries no consumer migration state. Garnish owns the mapping so
	// older saved projects keep resolving.
	"TreeView":             "Tree",
	"DataGrid":             "Tree",
	"DataTable":            "Tree",
	"Table":                "Tree",
	"List":                 "Tree",
	"Select":               "ComboBox",
	"Autocomplete":         "ComboBox",
	"TextField":            "TextInput",
	"RadioGroup":           "RadioButton",
	"FloatingActionButton": "FAB",
	"CircularProgress":     "ProgressBar",
	"Spinner":              "ProgressBar",
	"Divider":              "Separator",
	"Tooltip":              "ToolTip",
	"Tabs":                 "TabView",
	"Stacked":              "StackedWidget",
	"ContextMenu":          "Menu",
	"Modal":                "Dialog",
	"UMLDiagram":           "Diagram",
	"CodeEditor":           "Editor",
	"Switch":               "ButtonGroup",
	// The segmented pickers retired after seg-core: a ToggleButtonGroup
	// becomes a Segmented (or SegmentedMulti) ButtonGroup. Props ride
	// MigrateLegacySegmentedProps below — the alias alone only fixes the
	// type lookup.
	"ToggleButtonGroup": "ButtonGroup",
	"LineChart":         "Chart",
	"Sparkline":         "Chart",
	"AreaChart":         "Chart",
	"BarChart":          "Chart",
	"ScatterChart":      "Chart",
	"Histogram":         "Chart",
	"TimeSeries":        "Chart",
}

// ResolveLegacyType maps a retired or former-alias type name to its current
// canonical widget name (see legacyTypeAliases). It reports ok=false for
// names that need no mapping, so callers can fall through to a direct
// glimmer catalog lookup.
func ResolveLegacyType(typ string) (string, bool) {
	repl, ok := legacyTypeAliases[typ]
	return repl, ok
}

// MigrateLegacySegmentedProps rewrites a saved node that uses a retired
// segmented form — Type "ToggleButtonGroup", or a "RadioButton" wearing
// VariantName "Segmented" — into the ButtonGroup node the designer edits
// today: VariantName Segmented (SegmentedMulti when the saved Mode is
// Multi), members from Options, and the active index from SelectedIndex
// (or Selected). It returns the canonical type plus the converted props
// (the input map is never mutated) and reports whether it migrated.
// Anything the mapping does not model is left behind — the same reported
// drop goread's source reader records, at the NodeJSON layer where no
// drop channel exists.
func MigrateLegacySegmentedProps(typ string, props map[string]interface{}) (string, map[string]interface{}, bool) {
	switch typ {
	case "ToggleButtonGroup":
	case "RadioButton":
		if vn, _ := props["VariantName"].(string); vn != "Segmented" {
			return "", nil, false
		}
	default:
		return "", nil, false
	}
	out := map[string]interface{}{}
	if members := legacySegmentedMembers(props["Options"]); len(members) > 0 {
		out["members"] = members
	}
	if n, ok := legacySegmentedActive(props); ok {
		out["Active"] = n
	}
	if m, _ := props["Mode"].(string); strings.HasSuffix(m, "Multi") {
		out["VariantName"] = "SegmentedMulti"
	} else {
		out["VariantName"] = "Segmented"
	}
	if legacySegmentedVertical(props) {
		out["Vertical"] = true
	}
	if size, ok := legacySegmentedSize(props["Size"]); ok {
		out["Size"] = size
	}
	// Cross-cutting keys ride every widget, so they survive the migration:
	// user build comments, the style sub-map, and layout hints are not old
	// forms.
	for _, key := range []string{"buildComments", "style", "hints"} {
		if v, ok := props[key]; ok {
			out[key] = v
		}
	}
	return "ButtonGroup", out, true
}

// legacySegmentedMembers converts a saved Options list into ButtonGroup
// member maps. Strings become label-only members; maps keep the member
// shape (Label, Icon, OnClick) the inspector edits.
func legacySegmentedMembers(raw interface{}) []interface{} {
	var out []interface{}
	add := func(label string) {
		if label != "" {
			out = append(out, map[string]interface{}{"Label": label})
		}
	}
	switch v := raw.(type) {
	case []string:
		for _, s := range v {
			add(s)
		}
	case []interface{}:
		for _, e := range v {
			switch m := e.(type) {
			case string:
				add(m)
			case map[string]interface{}:
				if label, _ := m["Label"].(string); label != "" {
					kept := map[string]interface{}{"Label": label}
					if icon, _ := m["Icon"].(string); icon != "" {
						kept["Icon"] = icon
					}
					if onClick, _ := m["OnClick"].(string); onClick != "" {
						kept["OnClick"] = onClick
					}
					out = append(out, kept)
				}
			}
		}
	}
	return out
}

// legacySegmentedActive reads the saved selection: SelectedIndex first,
// then the Selected set (lowest true index wins).
func legacySegmentedActive(props map[string]interface{}) (int, bool) {
	if n, ok := legacySegmentedInt(props["SelectedIndex"]); ok && n >= 0 {
		return n, true
	}
	switch v := props["Selected"].(type) {
	case []int:
		if len(v) > 0 {
			return minLegacySegmented(v), true
		}
	case []interface{}:
		var idx []int
		for _, e := range v {
			if n, ok := legacySegmentedInt(e); ok {
				idx = append(idx, n)
			}
		}
		if len(idx) > 0 {
			return minLegacySegmented(idx), true
		}
	case map[string]interface{}:
		var idx []int
		for k, e := range v {
			on, _ := e.(bool)
			if !on {
				continue
			}
			n := 0
			if _, err := fmt.Sscanf(k, "%d", &n); err != nil {
				continue
			}
			idx = append(idx, n)
		}
		if len(idx) > 0 {
			return minLegacySegmented(idx), true
		}
	case map[string]bool:
		var idx []int
		for k, on := range v {
			if !on {
				continue
			}
			n := 0
			if _, err := fmt.Sscanf(k, "%d", &n); err != nil {
				continue
			}
			idx = append(idx, n)
		}
		if len(idx) > 0 {
			return minLegacySegmented(idx), true
		}
	}
	return 0, false
}

// minLegacySegmented returns the smallest non-negative index, falling back
// to the smallest overall when every entry is negative.
func minLegacySegmented(idx []int) int {
	best, ok := 0, false
	for _, n := range idx {
		if n < 0 {
			continue
		}
		if !ok || n < best {
			best, ok = n, true
		}
	}
	if ok {
		return best
	}
	best = idx[0]
	for _, n := range idx[1:] {
		if n < best {
			best = n
		}
	}
	return best
}

// legacySegmentedInt normalizes the int shapes a saved index takes.
func legacySegmentedInt(v interface{}) (int, bool) {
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

// legacySegmentedVertical reports whether the saved rail ran vertically:
// an explicit Vertical opt-in, or the retired SelectableOrientationVertical.
func legacySegmentedVertical(props map[string]interface{}) bool {
	if v, _ := props["Vertical"].(bool); v {
		return true
	}
	if o, _ := props["Orientation"].(string); strings.HasSuffix(o, "Vertical") {
		return true
	}
	return false
}

// legacySegmentedSize maps a retired SelectableSize name onto the
// ButtonGroup Size name the writer emits.
func legacySegmentedSize(v interface{}) (string, bool) {
	s, _ := v.(string)
	switch {
	case strings.HasSuffix(s, "Small"):
		return "ButtonSizeSmall", true
	case strings.HasSuffix(s, "Medium"):
		return "ButtonSizeMedium", true
	case strings.HasSuffix(s, "Large"):
		return "ButtonSizeLarge", true
	}
	return "", false
}

func (r *Registry) Get(typ string) *Entry {
	if e := r.overlays[typ]; e != nil {
		return e
	}
	return r.getShipped(typ)
}

// GetForConstruction resolves typ for widget construction (emit,
// materialise): like Get, but a root stand-in never shadows the real
// widget. The stand-in exists for the document receiver; a construction
// site always means an instance — a page called Card containing a Card
// must build inputs.Card, not the receiver's BaseWidget route.
func (r *Registry) GetForConstruction(typ string) *Entry {
	if e := r.overlays[typ]; e != nil && !e.isRootStandIn {
		return e
	}
	return r.getShipped(typ)
}

func (r *Registry) getShipped(typ string) *Entry {
	w, ok := glimcat.Get(typ)
	if !ok {
		// A widget garnish has since retired, or a former glimmer alias,
		// maps to its replacement so older saved projects keep working.
		if repl, legacy := legacyTypeAliases[typ]; legacy {
			return r.GetForConstruction(repl)
		}
		return nil
	}
	return toEntry(w)
}

// IsRootStandIn reports whether typ resolved to a synthesized document-root
// stand-in (RegisterRootType) rather than a real widget entry. Served panel
// docs use it to tell a hand-written receiver (unwrap to a synthetic root)
// from a file whose receiver is itself a widget (serve as-is): goread
// registers the stand-in while parsing Build, so a plain Get would find
// every successfully parsed receiver and the unwrap would never fire.
func (r *Registry) IsRootStandIn(typ string) bool {
	if e := r.overlays[typ]; e != nil {
		return e.isRootStandIn
	}
	return false
}

// Types returns every known Type — overlay entries in registration order,
// then glimmer-shipped entries in canonical-Name order, deduplicated. Used
// by gowrite import bookkeeping where order rarely matters but stability
// across runs does.
func (r *Registry) Types() []string {
	out := make([]string, 0, len(r.order)+len(r.overlays))
	seen := map[string]struct{}{}
	for _, t := range r.order {
		out = append(out, t)
		seen[t] = struct{}{}
	}
	for _, w := range glimcat.All() {
		if _, dup := seen[w.Name]; dup {
			continue
		}
		out = append(out, w.Name)
	}
	return out
}

// ChildSeed is one child node a freshly-dropped widget starts with: the
// catalog Type to instantiate plus the props that child carries. Child seeds
// are the structural counterpart of [Registry.DefaultProps] — a widget whose
// content lives in *child nodes* rather than a scalar prop can't be seeded
// through a props map, and without seeds it drops empty (a Stepper with no
// steps measures 0x0, so its drag ghost, its inline drop preview, and the
// dropped node all render blank).
//
// Props is shared, so callers must copy it before mutating.
type ChildSeed struct {
	Type  string
	Props map[string]interface{}
}

// stepperSeedSteps is how many steps a freshly-dropped Stepper starts with —
// enough to show the rail, connectors, and the completed/active/upcoming
// states MUI's Stepper is built around.
const stepperSeedSteps = 3

// DefaultChildren returns the child nodes a fresh node of typ is seeded with
// when it is dropped from the palette. Nil for everything that renders on its
// own; non-nil only for a child-hosted widget that has no inline appearance
// until it holds children.
//
// The canvas instantiates these through the same path as a user drop, so the
// host's own child routing runs (a Stepper's AddStep stamps each seed with its
// Props["stepLabel"]) and the seeded children are ordinary selectable,
// deletable, round-trippable nodes — not hidden internals.
func (r *Registry) DefaultChildren(typ string) []ChildSeed {
	if r.Get(typ) == nil {
		return nil
	}
	switch typ {
	case "Stepper":
		// Steps are child nodes, not a scalar prop, so DefaultProps can't seed
		// them. Each step is a layout host so the user can immediately drop
		// content into the step they navigate to.
		seeds := make([]ChildSeed, stepperSeedSteps)
		for i := range seeds {
			seeds[i] = ChildSeed{Type: "Container", Props: map[string]interface{}{"layout": "Vertical", "spacing": 8}}
		}
		return seeds
	case "AppShell":
		// An AppShell with no pages measures to chrome only, so its drag
		// ghost, inline drop preview and dropped node all render blank.
		// Seed one page Container so the user can immediately drop into it.
		return []ChildSeed{{Type: "Container", Props: map[string]interface{}{"layout": "Vertical", "spacing": 8}}}
	case "TabView", "Tabs", "SidebarTabs":
		// A tab-less TabView measures to a bare strip with no content, so its
		// drag ghost, inline drop preview, and dropped node all render blank.
		// Seed one tab: the content Container is a layout host so the user
		// can immediately drop into it, and the host routing stamps its
		// Props["tabLabels"] entry ("Tab 1") via instantiate's TabView
		// branch. "Tabs" is a legacy type name (see legacyTypeAliases),
		// "SidebarTabs" the doc name for the vertical variant — all three
		// resolve to the same host.
		return []ChildSeed{{Type: "Container", Props: map[string]interface{}{"layout": "Vertical", "spacing": 8}}}
	case "BadgeOverlay":
		// A BadgeOverlay with no host is inert (it measures zero and draws
		// nothing), and the generated constructor passes a nil host so the
		// designed file declares the host as a child. Seed glimmer's bell:
		// an Icon-variant Button with the notifications glyph and tooltip, so
		// a fresh drop reads as the bell-with-count and the host is an
		// ordinary selectable, round-trippable child node.
		return []ChildSeed{{Type: "Button", Props: map[string]interface{}{
			"VariantName": "Icon",
			"IconName":    "notifications",
			"Tooltip":     "Notifications",
		}}}
	}
	return nil
}

// DefaultProps returns the props map used when a fresh node of typ is
// dropped on the canvas. The generic instantiation path
// (sourcetrip.Construct) reads the props' style/hints/synthetic-prop
// keys; everything else flows from constructor defaults + the field
// registry. The only Types that need a non-empty default are the
// layout-host ones — without a default layout they render with no
// engine, so children can't be measured and a freshly-dropped Container
// reads as zero-sized.
func (r *Registry) DefaultProps(typ string) map[string]interface{} {
	if r.Get(typ) == nil {
		return nil
	}
	switch typ {
	case "Container", "BaseWidget", "Dialog":
		// Dialog is a layout host too (its body arranges dropped children via
		// SetLayout); seed the same default so a freshly-dropped dialog can
		// measure its children instead of rendering a zero-sized body.
		return map[string]interface{}{"layout": "Vertical", "spacing": 8}
	case "ButtonGroup":
		// Start with two members so a freshly-dropped group is visible and
		// the "+" affordance has context. "members" is the per-member
		// record list (Label / Icon / OnClick); each member is a full
		// Button under the hood. (The legacy "buttonLabels" []string form is
		// auto-migrated to this on load — see migrateButtonGroupMembers.)
		return map[string]interface{}{"members": []interface{}{
			map[string]interface{}{"Label": "One"},
			map[string]interface{}{"Label": "Two"},
		}}
	case "Checkbox":
		// Seed options so a freshly-dropped selection widget is visible — an
		// itemless one measures to zero content height and renders as a thin
		// strip. Same rationale as the ButtonGroup default above. Pin the
		// Checkbox variant too: the strike treatment is variant-owned, so an
		// unpinned drop would render standard but read as variant-less in
		// the inspector (same rationale as Editor/Plain below).
		return map[string]interface{}{"Options": []interface{}{"Option 1", "Option 2"}, "VariantName": "Checkbox"}
	case "RadioButton", "SelectableList":
		// Seed options so a freshly-dropped selection widget is visible — an
		// itemless one measures to zero content height and renders as a thin
		// strip. Same rationale as the ButtonGroup default above.
		// SelectableList is the shared base Checkbox/RadioButton compose
		// over; a raw drop needs the same seed to preview.
		return map[string]interface{}{"Options": []interface{}{"Option 1", "Option 2"}}
	case "Label":
		// A standalone label is read-only text the end user should be able to
		// select and copy, so default it selectable. There is no inspector
		// control (Selectable isn't a schema field); opting out is a one-line
		// SetSelectable(false) in code, which round-trips. Composed labels
		// (a Button's text, list cells, …) are different node types and are
		// unaffected.
		return map[string]interface{}{"Selectable": true}
	case "Editor":
		// Pin the Plain variant: the document behavior is variant-owned,
		// so an unpinned drop would render Plain but read as variant-less
		// in the inspector (same rationale as Checkbox's pinned variant
		// above). Plain
		// pins the constructor defaults (PlainText flavor, Field chrome),
		// so this changes nothing rendered — only what the picker shows.
		return map[string]interface{}{"VariantName": "Plain"}
	case "Kanban":
		// A laned board is the only Kanban with an inline appearance: a
		// lane-less board measures 0x0, so its drag ghost, its inline drop
		// preview, and the dropped node all render blank (and the node can't
		// even be clicked to configure). Seed the universal three lanes —
		// states, not rows, so they are data values any source can route
		// into, and the Lanes step reshapes them on binding.
		return map[string]interface{}{"Lanes": []interface{}{
			map[string]interface{}{"Key": "todo", "Title": "To Do"},
			map[string]interface{}{"Key": "doing", "Title": "Doing"},
			map[string]interface{}{"Key": "done", "Title": "Done"},
		}}
	case "AvatarGroup":
		// A name-less group measures zero wide (one avatar per name, none
		// without), so its drag ghost, its inline drop preview, and the
		// dropped node all render blank. Seed three sample display names —
		// enough to show the overlapping stack — through Names, the field
		// the catalog's names binding writes (SetNames); a binding replaces
		// them with the record's people.
		return map[string]interface{}{"Names": "Ada Lovelace, Grace Hopper, Alan Turing"}
	}
	// Non-nil empty map: callers store this directly as NodeJSON.Props and
	// later mutate it (e.g. appending tab labels), so it must not be nil.
	return map[string]interface{}{}
}

// LookupByConstructor finds the Entry whose Constructor matches name (a
// linear scan — registries are small, so the map keyed by Type stays the
// primary index). Used by goread.Parse when it sees `widgets.NewX(…)` and
// needs to map back to a Type. Overlay entries are scanned first to
// preserve their precedence — except root stand-ins: RegisterRootType names
// its stand-in constructor "New"+typeName, so a page called Card that
// contains a Card would otherwise resolve the child's NewCard to the
// root's BaseWidget-routed stand-in, and the child would silently degrade
// on re-emit. The stand-in exists for the receiver, never for construction.
func (r *Registry) LookupByConstructor(name string) *Entry {
	for _, e := range r.overlays {
		if e.Constructor == name && !e.isRootStandIn {
			return e
		}
	}
	for _, w := range glimcat.All() {
		if w.Constructor == name {
			return toEntry(w)
		}
	}
	return nil
}

// toEntry projects a glimcat.Widget into a garnish Entry. Glimmer's
// Summary maps to Description; the rest are field-by-field copies.
func toEntry(w glimcat.Widget) *Entry {
	return &Entry{
		Type:            w.Name,
		Description:     w.Summary,
		Constructor:     w.Constructor,
		Qualifier:       w.Qualifier,
		AcceptsChildren: w.AcceptsChildren,
		GoType:          w.GoType,
		Signals:         w.Signals,
		Methods:         w.Methods,
		ConfigFields:    w.Fields,
		DisplayTypes:    w.DisplayTypes,
		Outputs:         w.Outputs,
		Inputs:          w.Inputs,
		DataShape:       w.DataShape,
	}
}

// VarName converts a widget id to a valid Go identifier used as the local
// variable name in generated Build() / Wire() functions. Hyphens and other
// non-identifier characters become underscores; a digit-leading id gets a
// leading underscore. Exported because gowrite emits names the reader
// must reproduce verbatim.
func VarName(id string) string {
	// A per-use composite's child id carries the "{ID}" placeholder (see
	// sourcetrip.IDPrefix — mirrored textually here to avoid an import edge):
	// "{ID}-onswatch" names the widget "onswatch", not "_ID__onswatch".
	id = strings.TrimPrefix(id, "{ID}")
	id = strings.TrimLeft(id, "-_")
	if id == "" {
		return "w"
	}
	var b strings.Builder
	for i, r := range id {
		switch {
		case r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z'):
			b.WriteRune(r)
		case i > 0 && r >= '0' && r <= '9':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	out := b.String()
	if out == "" {
		return "w"
	}
	if c := out[0]; !(c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')) {
		out = "_" + out
	}
	if isGoKeyword(out) {
		return out + "_"
	}
	return out
}

func isGoKeyword(s string) bool {
	switch s {
	case "break", "case", "chan", "const", "continue", "default", "defer",
		"else", "fallthrough", "for", "func", "go", "goto", "if", "import",
		"interface", "map", "package", "range", "return", "select", "struct",
		"switch", "type", "var":
		return true
	}
	return false
}
