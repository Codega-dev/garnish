// genwidgetschema scans a configured set of glimmer packages and emits
// a typed widget-property registry used by the inspector.
//
// Conventions for what counts as a widget and what counts as configurable
// are documented in plan/temporal-badger; in short:
//   - A widget is a struct that embeds (transitively) core.BaseWidget.
//   - A configurable field is exported and not function-typed.
//   - The render.Style fields are exposed by special-case scan.
//
// No struct tags or marker comments live in glimmer; everything below
// derives from naked Go shape.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"go/constant"
	"go/format"
	"go/types"
	"log"
	"os"
	"sort"
	"strings"

	"golang.org/x/tools/go/packages"
)

// scanPackages is the set of glimmer subpackages the generator walks for
// widget types. Add a new package here when glimmer grows a new widget
// subpackage that should appear in the inspector.
//
// Curated, not fully scanned:
//   - editors: Editor is placed in code (a wiki/doc page's body), and most of
//     its public surface (Path, Author, OpLog, History, Doc, Selection,
//     Awareness, Flavor, ...) is runtime state, not inspector-editable
//     properties — emitting it would also leak that state into sourcetrip's
//     literal serialization. So the package is listed in curatedOnlyPackages:
//     only the types/fields named in curatedFields survive (today: the
//     Editable edit/view-only toggle).
var scanPackages = []string{
	"github.com/ricochet2200/glimmer/inputs",
	"github.com/ricochet2200/glimmer/charts",
	"github.com/ricochet2200/glimmer/dialogs",
	"github.com/ricochet2200/glimmer/datetime",
	"github.com/ricochet2200/glimmer/dock",
	"github.com/ricochet2200/glimmer/editors",
	"github.com/ricochet2200/glimmer/files",
	"github.com/ricochet2200/glimmer/graphs",
	"github.com/ricochet2200/glimmer/menus",
	"github.com/ricochet2200/glimmer/uml",
}

// curatedOnlyPackages are scanned, but a type from such a package is emitted
// only when it has a curatedFields entry, and then only its allowlisted fields
// survive. Use this for packages whose widgets are placed in code and whose
// exported surface is mostly runtime state rather than inspector properties.
var curatedOnlyPackages = map[string]bool{
	"github.com/ricochet2200/glimmer/editors": true,
}

// curatedFields restricts which fields reach the schema for a curated type,
// keyed by "<pkg>.<Type>" then field name. See curatedOnlyPackages.
var curatedFields = map[string]map[string]bool{
	// MinRows / MaxRows are the editor's row policy (how many body rows it
	// reserves, and where growth stops and its own viewport takes over), and
	// Variant selects the chrome — which is also what those row bounds and the
	// stretch weight default from, so a Page that reloaded as a Field would
	// come back capped and boxed. All three are inspector-editable, so they
	// have to reach emit/parse: a curated type's fields are invisible to
	// gowrite and goread otherwise, and every inspector edit is lost on the
	// next load.
	//
	// MaxContentWidth, the longest line of text, is part of a page's look.
	//
	// The four style fields join them for the same reason: the editor derives
	// its chrome now, and a page that pins the document's paper — the wiki's
	// near-white page — stores it as a theme.ColorValue on the widget. Leave
	// them out and gowrite drops the assignment on the next save.
	"editors.Editor": {
		"Editable": true, "MinRows": true, "MaxRows": true, "MaxContentWidth": true, "Variant": true,
		"Fill": true, "TextColor": true, "BorderColor": true, "BorderWidth": true,
	},
}

// skipConfigFields are exported fields that are base-widget *behaviour* rather
// than inspector-editable *properties*, so they must never enter the generated
// schema (they'd otherwise show up as generic field editors and serialize as
// bare `x.Field = v` assignments). Selectable is the read-only-text-selection
// toggle promoted from inputs.Label onto every label-derived widget; garnish
// defaults it on for standalone labels and round-trips it through
// SetSelectable in sourcetrip, with no inspector control.
var skipConfigFields = map[string]bool{
	"Selectable": true,
	// Runs is inputs.Label's styled runs ([]inputs.LabelRun) — code-only, like
	// Selectable: there is no inspector editor for it and no saved-props form,
	// so an inspector field would only offer a generic list editor that
	// serializes as a bare assignment. Hosts set it in code.
	"Runs": true,
	// DesignMode is dialogs.Dialog's inline-render toggle. The canvas sets it
	// when a Dialog is the document root so the surface paints in place; it is
	// never persisted or inspector-editable, so keep it out of the schema.
	"DesignMode": true,
	// HSLA is ColorWheel's derived HSLA view (HSLA()/SetHSLA pair), exposed for
	// subscription/data-binding — not an editable scalar property. Keep it out
	// of the inspector (Color is the editable color field); the binding Output
	// declared in the catalog still wires it.
	"HSLA": true,
	// Schema is a condition editor's predicate.Schema (Schema()/SetSchema).
	// It arrives from a field-list data binding (DataShapeSchema) emitted in
	// bindData, never from a node prop — there is no editor for it and no
	// saved-props form, so an inspector field would only collide with the
	// binding.
	"Schema": true,
	// Swatches is the []color.RGBA quick-reference list on ColorField /
	// ColorPickerDialog — a programmatic override seeded at runtime, not an
	// inspector-editable property (there's no []color.RGBA editor), so keep it
	// out of the generated schema.
	"Swatches": true,
	// ColorRef is ColorField's token-binding accessor (ColorRef()/SetColorRef
	// pair). It's the field's bound-token state, surfaced for hosts, not an
	// inspector-editable scalar — keep it out of the schema.
	"ColorRef": true,
	// ColorValue is the same state as ColorRef viewed as theme.ColorValue (the
	// ColorValue()/SetColorValue pair hosts bind to). Same reasoning: it's a
	// host-facing accessor, and there is no editor or props serialization for a
	// theme.ColorValue, so it must not become a generic inspector field.
	"ColorValue": true,
	// Source is SelectableList's data-binding seam (Source()/SetSource pair, a
	// generic data.PagedSource[string]). It's wired through the data-binding
	// wizard, not edited as a scalar property, and a generic type can't be a
	// MethodBacked schema field anyway — keep it out of the schema.
	"Source": true,
	// Query is the chart widgets' data.SeriesQuery binding (range/bucket/
	// aggregate/fill/groupBy/filter), set in code via SetSource wiring. It's a
	// struct with no scalar editor and no sourcetrip serialization — same
	// rationale as Source above — so keep it out of the inspector schema.
	"Query": true,
	// Layers is Chart's composition — the list of marks, channel bindings and
	// statistics that makes it a line chart or a scatter with a regression.
	// It is authored through the data wizard's channel step and persisted as a
	// structured prop, not as a scalar field, so it must not become a generic
	// inspector editor.
	"Layers": true,
	// Frames is Chart's read-only view of the data currently plotted, exposed
	// so a consumer can show the numbers behind the picture. Not a property.
	"Frames": true,
	// Location is Chart's *time.Location — the zone its axis labels in. There
	// is no zone editor and no serialization for it; a dashboard pins it in
	// code or inherits local time.
	"Location": true,
	// VariantName is Chart's chart type. It round-trips through the variant
	// system (catalog.Variant + ApplyChartVariant), which is the mechanism
	// that also swaps the layer recipe — a generic string field would set the
	// name without applying the recipe.
	"VariantName": true,
	// Models is Chat's model list ([]inputs.ChatModel). It comes from the server
	// the chat talks to, so a saved page must not carry one, and there is no
	// editor for it.
	"Models": true,
	// FooterContent is the widget a host pins under ComboBox's open list, built
	// anew while the list is open. A saved page has no place for it.
	"FooterContent": true,
	// render.Style's token-binding slots carry a theme.ColorRef string that the
	// color editor sets via its "Link to token" mode, not a raw string the
	// inspector should expose as a text field. The token round-trips through the
	// dedicated *Token emit/parse in sourcetrip/goread, not the generic schema.
	"BackgroundColorToken": true,
	"TextColorToken":       true,
	"BorderColorToken":     true,
	"GradientStartToken":   true,
	"GradientEndToken":     true,
}

// auxPackages are additional packages we always need to load so the type
// graph resolves cleanly (BaseWidget, Style, support types referenced in
// emitted Get/Set closures).
var auxPackages = []string{
	"github.com/ricochet2200/glimmer/core",
	"github.com/ricochet2200/glimmer/render",
	themePkg,
}

// catalogScanPackages are loaded in addition to scanPackages so the typed
// helper emitter can see every catalog FieldSpec composite literal and its
// Default / option value types (including the catalog package's own built-in
// BaseWidget specs and the editors/golang subpackage).
var catalogScanPackages = []string{
	"github.com/ricochet2200/glimmer/catalog",
}

const (
	baseWidgetPkg  = "github.com/ricochet2200/glimmer/core"
	baseWidgetName = "BaseWidget"
	stylePkg       = "github.com/ricochet2200/glimmer/render"
	styleName      = "Style"
	// themePkg is loaded so the Icon* string constants can be copied into the
	// generated ThemeIconNames map (the reader's name→value table).
	themePkg = "github.com/ricochet2200/glimmer/theme"
)

func main() {
	out := flag.String("out", "internal/widgetschema/widgetschema_gen.go", "output file path")
	flag.Parse()

	cfg := &packages.Config{
		Mode: packages.NeedName | packages.NeedTypes | packages.NeedTypesInfo |
			packages.NeedDeps | packages.NeedImports | packages.NeedSyntax,
	}
	loadPatterns := append([]string{}, scanPackages...)
	loadPatterns = append(loadPatterns, auxPackages...)
	loadPatterns = append(loadPatterns, catalogScanPackages...)
	loaded, err := packages.Load(cfg, loadPatterns...)
	if err != nil {
		log.Fatalf("packages.Load: %v", err)
	}
	if packages.PrintErrors(loaded) > 0 {
		log.Fatal("package load errors")
	}

	pkgByPath := map[string]*packages.Package{}
	for _, p := range loaded {
		pkgByPath[p.PkgPath] = p
	}

	basePkg := pkgByPath[baseWidgetPkg]
	if basePkg == nil {
		log.Fatalf("could not load %s", baseWidgetPkg)
	}
	baseWidgetType := lookupNamedStruct(basePkg, baseWidgetName)
	if baseWidgetType == nil {
		log.Fatalf("%s.%s not found", baseWidgetPkg, baseWidgetName)
	}

	stylePkgRef := pkgByPath[stylePkg]
	if stylePkgRef == nil {
		log.Fatalf("could not load %s", stylePkg)
	}
	styleType := lookupNamedStruct(stylePkgRef, styleName)
	if styleType == nil {
		log.Fatalf("%s.%s not found", stylePkg, styleName)
	}

	themePkgRef := pkgByPath[themePkg]
	if themePkgRef == nil {
		log.Fatalf("could not load %s", themePkg)
	}
	themeIcons := collectIconNames(themePkgRef)

	var widgets []widgetEntry
	usedImports := map[string]string{} // pkgPath -> alias (alias defaults to pkg name)

	addImport := func(p *types.Package) string {
		if p == nil {
			return ""
		}
		if alias, ok := usedImports[p.Path()]; ok {
			return alias
		}
		usedImports[p.Path()] = p.Name()
		return p.Name()
	}

	for _, pkgPath := range scanPackages {
		pkg := pkgByPath[pkgPath]
		if pkg == nil {
			continue
		}
		scope := pkg.Types.Scope()
		for _, name := range scope.Names() {
			obj := scope.Lookup(name)
			tn, ok := obj.(*types.TypeName)
			if !ok || !tn.Exported() {
				continue
			}
			// Resolve type aliases (e.g. `type Foo = Bar`) to the
			// underlying named struct. Without this, the alias' type is a
			// *types.Alias, fails the *types.Named assertion, and the alias is
			// silently dropped — so it gets no schema entry and can't round-trip
			// its fields. types.Unalias is a no-op on non-alias types. The entry
			// is still keyed on the alias' own name + constructor below, so the
			// alias and its target each emit a distinct entry.
			named, ok := types.Unalias(tn.Type()).(*types.Named)
			if !ok {
				continue
			}
			st, ok := named.Underlying().(*types.Struct)
			if !ok {
				continue
			}
			if !embedsBaseWidget(st, baseWidgetType, map[*types.Named]bool{}) {
				continue
			}
			// Curated-only packages emit just the allowlisted types/fields.
			// allow == nil means "every field" (the normal full scan); a
			// non-nil allow filters fields *before* type formatting so a
			// dropped field never pollutes usedImports.
			var allow map[string]bool
			if curatedOnlyPackages[pkgPath] {
				a, ok := curatedFields[pkg.Types.Name()+"."+name]
				if !ok {
					continue
				}
				allow = a
			}
			fields := collectConfigFields(st, baseWidgetType, map[*types.Named]bool{}, addImport, allow, nil)
			fields = append(fields, collectMethodFields(named, addImport, allow)...)
			fields = dedupShadowed(fields)
			for i := range fields {
				fields[i].CallSetter = setterQualifies(named, fields[i])
			}
			ctorArgs, ctorOK := ctorInfo(pkg.Types, name, addImport)
			if overrides, ok := ctorArgOverrides[pkg.Types.Name()+"."+name]; ok {
				ctorArgs, ctorOK = overrides, true
			}
			if skipCtors[pkg.Types.Name()+"."+name] {
				ctorArgs, ctorOK = nil, false
			}
			if len(fields) == 0 && !ctorOK {
				// Nothing useful to emit for this type: no widget-specific
				// config (BaseWidget fields go through BaseWidgetSchema) and
				// no instantiable constructor.
				continue
			}
			widgets = append(widgets, widgetEntry{
				PkgPath:  pkg.PkgPath,
				PkgName:  pkg.Types.Name(),
				TypeName: name,
				Fields:   fields,
				CtorArgs: ctorArgs,
				CtorOK:   ctorOK,
			})
			usedImports[pkg.PkgPath] = pkg.Types.Name()
		}
	}
	sort.Slice(widgets, func(i, j int) bool {
		if widgets[i].PkgName != widgets[j].PkgName {
			return widgets[i].PkgName < widgets[j].PkgName
		}
		return widgets[i].TypeName < widgets[j].TypeName
	})

	baseFields := collectStructFields(baseWidgetType.Underlying().(*types.Struct), addImport)
	baseFields = append(baseFields, shapeBaseField(baseWidgetType))
	styleFields := collectStructFields(styleType.Underlying().(*types.Struct), addImport)

	// core import is mandatory (closures reference core.Widget).
	usedImports[baseWidgetPkg] = "core"
	// render import for StyleSchema closures referencing *render.Style.
	usedImports[stylePkg] = "render"

	tg := newTypedHelpers(addImport)
	tg.addFieldSeeds(baseFields)
	tg.addFieldSeeds(styleFields)
	for _, w := range widgets {
		tg.addFieldSeeds(w.Fields)
	}
	if in := pkgByPath["github.com/ricochet2200/glimmer/inputs"]; in != nil && in.Types != nil {
		if obj := in.Types.Scope().Lookup("TreeNode"); obj != nil {
			tg.addSeedSlice(types.NewSlice(types.NewPointer(obj.Type())))
		}
		if obj := in.Types.Scope().Lookup("TreeColumn"); obj != nil {
			tg.addSeedSlice(types.NewSlice(obj.Type()))
		}
	}
	tg.addCatalogTypes(loaded)

	src := emit(widgets, baseFields, styleFields, usedImports, themeIcons, tg)
	formatted, err := format.Source(src)
	if err != nil {
		// Write the unformatted bytes to make the parse error easier to
		// diagnose before bailing.
		_ = os.WriteFile(*out+".broken", src, 0644)
		log.Fatalf("format.Source: %v (raw written to %s.broken)", err, *out)
	}
	if err := os.MkdirAll(dirOf(*out), 0755); err != nil {
		log.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(*out, formatted, 0644); err != nil {
		log.Fatalf("write %s: %v", *out, err)
	}
	fmt.Fprintf(os.Stderr, "wrote %s (%d widgets, %d Style fields, %d BaseWidget fields)\n",
		*out, len(widgets), len(styleFields), len(baseFields))
}

func dirOf(p string) string {
	for i := len(p) - 1; i >= 0; i-- {
		if p[i] == '/' || p[i] == '\\' {
			return p[:i]
		}
	}
	return "."
}

type fieldEntry struct {
	Name   string
	GoType string // syntactic Go type, e.g. "string", "*color.RGBA", "render.Box"
	// MethodBacked is true when this entry was synthesized from an
	// `X() T` / `SetX(T)` method pair rather than scanned as a public
	// struct field. The emitter wires Get/Set through the methods
	// instead of a direct field assignment.
	MethodBacked bool
	// Element is non-nil when GoType is "[]NamedStruct" — a slice whose
	// element is a named struct type that does not itself embed BaseWidget
	// (so "[]core.Widget" and "[]*inputs.Accordion" are excluded; those
	// are child-widget collections the canvas edits via drag-drop, not
	// inspector rows). It holds the element struct's own config fields,
	// collected the same way a widget's are. The inspector renders such a
	// field as a "tree-shape" editor: a list of rows, each row an inspector
	// over the element's fields, with add/delete affordances. Element fields
	// nest recursively when the element type has its own []NamedStruct field.
	Element []fieldEntry
	// EnumOptions is non-empty when GoType is a named type whose underlying
	// type is an integer AND its declaring package has package-level const
	// declarations of that type — i.e. a Go enum like theme.ButtonVariant.
	// Sorted by constant value (reproducing iota order), aliases deduped.
	// The inspector renders such a field as a combobox over the names and
	// stores the chosen name in props; the value lets a value→name lookup
	// pre-select the combobox and a name→value lookup apply the edit.
	EnumOptions []enumOpt
	// FieldType is the field's declared go/types type (the struct field's
	// type for plain fields, the getter's result type for method-backed
	// ones). It is not emitted; it decides whether the widget's Set<Name>
	// method qualifies for a typed CallSetter dispatch (see
	// setterQualifies). Nil for synthetic entries that carry no Go value
	// (the OnClick "command" field), which never get a setter.
	FieldType types.Type
	// CallSetter is true when the widget type has a qualifying Set<Name>
	// method for this field (see setterQualifies). The emitter then writes
	// a typed CallSetter closure that calls the setter with its side
	// effects, instead of the bare field assignment, with no reflection.
	CallSetter bool
}

// enumOpt is one constant of an enum field's type: the const's exported
// name and its integer value.
type enumOpt struct {
	Name  string
	Value int64
}

type widgetEntry struct {
	PkgPath  string
	PkgName  string
	TypeName string
	Fields   []fieldEntry
	// CtorArgs holds the syntactic Go expressions for the New<Type>
	// constructor's arguments *after* the leading id (which is always
	// the node id). Empty for the common New<Type>(id string) shape.
	// Each entry is a default value the generic Construct path passes —
	// "" for string, nil for slices/interfaces, 0 for ints/enums — so a
	// freshly-instantiated widget gets sensible defaults that props then
	// override. CtorOK is false when the constructor takes an argument
	// the generator can't synthesise (a func, an *ebiten.Image, etc.),
	// or when the widget cannot exist empty (see skipCtors); such
	// widgets are omitted from the Constructors map.
	CtorArgs []string
	CtorOK   bool
}

// skipCtors names composite and bound widgets whose constructor needs a
// live host or target to function: a nil default would compile but panic
// on first use (FilterBar subscribes to its target), so no synthesised
// default is safe. They keep their field schema and round-trip through
// explicit constructor forms; they just can't be freshly dropped by the
// generic Construct path.
var skipCtors = map[string]bool{
	"inputs.FilterBar": true,
}

// ctorArgOverrides overrides the constructor arguments a widget is
// registered with when the type-checked zero literals are wrong for how the
// widget is actually dropped: a nil host in NewBadgeOverlay(id, host, badge)
// compiles and never panics (the constructor builds a fresh hidden Count
// badge, and the host is added later via AddChild as the overlay's child),
// so the override replaces the pointer-typed nils with explicit "nil, nil".
var ctorArgOverrides = map[string][]string{
	"inputs.BadgeOverlay": {"nil", "nil"},
}

// collectIconNames returns the glimmer theme package's semantic icon name
// constants (name → value, e.g. IconClose → "close"), in key order, for the
// generated ThemeIconNames map.
func collectIconNames(p *packages.Package) map[string]string {
	scope := p.Types.Scope()
	names := scope.Names()
	sort.Strings(names)
	out := map[string]string{}
	for _, name := range names {
		c, ok := scope.Lookup(name).(*types.Const)
		if !ok || !strings.HasPrefix(name, "Icon") {
			continue
		}
		if c.Val().Kind() != constant.String {
			continue
		}
		out[name] = constant.StringVal(c.Val())
	}
	return out
}

func lookupNamedStruct(p *packages.Package, name string) *types.Named {
	obj := p.Types.Scope().Lookup(name)
	if obj == nil {
		return nil
	}
	tn, ok := obj.(*types.TypeName)
	if !ok {
		return nil
	}
	named, ok := tn.Type().(*types.Named)
	if !ok {
		return nil
	}
	if _, ok := named.Underlying().(*types.Struct); !ok {
		return nil
	}
	return named
}

// embedsBaseWidget reports whether st transitively embeds the named
// BaseWidget type via any chain of embedded fields (named or pointer).
func embedsBaseWidget(st *types.Struct, base *types.Named, visited map[*types.Named]bool) bool {
	for i := 0; i < st.NumFields(); i++ {
		f := st.Field(i)
		if !f.Embedded() {
			continue
		}
		named := namedFromType(f.Type())
		if named == nil {
			continue
		}
		if named == base {
			return true
		}
		if visited[named] {
			continue
		}
		visited[named] = true
		if embStruct, ok := named.Underlying().(*types.Struct); ok {
			if embedsBaseWidget(embStruct, base, visited) {
				return true
			}
		}
	}
	return false
}

// dedupShadowed removes duplicate-named entries left over from embedded-type
// recursion. Go's field promotion shadows deeper fields with shallower ones
// of the same name; collectConfigFields appends embedded fields first and
// the outer struct's own fields last, so the LAST occurrence wins.
//
// Without this, e.g. FAB (which embeds Button which embeds Label)
// would emit two Variant entries — Label.Variant (TextStyleVariant) AND
// Button.Variant (ButtonVariant) — and the wrong type cast would slip
// through into the generated Set func.
func dedupShadowed(in []fieldEntry) []fieldEntry {
	lastIdx := map[string]int{}
	for i, f := range in {
		lastIdx[f.Name] = i
	}
	out := make([]fieldEntry, 0, len(lastIdx))
	for i, f := range in {
		if lastIdx[f.Name] == i {
			out = append(out, f)
		}
	}
	return out
}

// setterQualifies reports whether the widget type named has a Set<Name>
// method that sourcetrip can call with a value of the field's declared
// type, mirroring the old reflective applySetterMethod rule statically:
//   - "Set"+Name resolves in the method set of *named, including methods
//     promoted from any embedded type (unlike collectMethodFields, which
//     keeps only the type's own pairs — reflection saw every promoted
//     method, so the static dispatch must too);
//   - the method is exported and the selection is unambiguous (an
//     ambiguous same-depth name is absent from the method set, so Lookup
//     returns nil for both a missing and an ambiguous method);
//   - its signature takes exactly one parameter and is not variadic;
//   - the field's type, with aliases removed, is assignable to that
//     parameter's type.
//
// This is sound because setField only ever receives values of the field's
// declared type: the enum branch builds the value from the dynamic type of
// f.Get(w), and coerceScalar returns exactly the field's GoType. Synthetic
// "command" fields (OnClick) and tree-shape element fields carry no typed
// Go value for a setter, so they never qualify.
func setterQualifies(named *types.Named, f fieldEntry) bool {
	if f.GoType == "command" || len(f.Element) > 0 {
		return false
	}
	if f.FieldType == nil {
		return false
	}
	sel := types.NewMethodSet(types.NewPointer(named)).Lookup(named.Obj().Pkg(), "Set"+f.Name)
	if sel == nil {
		return false
	}
	fn, ok := sel.Obj().(*types.Func)
	if !ok || !fn.Exported() {
		return false
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok {
		return false
	}
	if sig.Params().Len() != 1 || sig.Variadic() {
		return false
	}
	if !types.AssignableTo(types.Unalias(f.FieldType), sig.Params().At(0).Type()) {
		return false
	}
	return true
}

// collectConfigFields returns the configurable fields of a widget struct,
// flattening embedded structs (including transitively embedded ones)
// EXCEPT for the BaseWidget portion, which is exposed via the separate
// BaseWidgetSchema. Function-typed and unexported fields are skipped.
// allow, when non-nil, restricts the top-level fields collected to those whose
// name is a key (a curated allowlist); embedded-struct recursion is unfiltered.
// elemPath holds the tree-shape element types being expanded on the way
// down to st (nil at a widget's top level). A self-referential element
// (menus.MenuItem.Items []MenuItem) or a longer element cycle stops at the
// repeat: that field is emitted as a plain field with no Element, so the
// expansion is finite.
func collectConfigFields(st *types.Struct, base *types.Named, visited map[*types.Named]bool, addImport func(*types.Package) string, allow map[string]bool, elemPath map[*types.Named]bool) []fieldEntry {
	var out []fieldEntry
	for i := 0; i < st.NumFields(); i++ {
		f := st.Field(i)
		if !f.Exported() {
			continue
		}
		if skipConfigFields[f.Name()] {
			// A base-behaviour field promoted from inputs.Label (Selectable) —
			// not an inspector-editable property. Selectable is defaulted and
			// round-tripped through SetSelectable in sourcetrip, never shown in
			// the inspector, so it must not leak in as a generic field (that
			// would double-emit it and prune the false opt-out).
			continue
		}
		if allow != nil && !f.Embedded() && !allow[f.Name()] {
			// Filter before formatType/addImport so a dropped field's type
			// never registers an otherwise-unused import.
			continue
		}
		if f.Embedded() {
			named := namedFromType(f.Type())
			if named == nil {
				continue
			}
			// Skip BaseWidget itself — its config goes through BaseWidgetSchema.
			if named == base {
				continue
			}
			if visited[named] {
				continue
			}
			visited[named] = true
			if embStruct, ok := named.Underlying().(*types.Struct); ok {
				// If the embedded type itself transitively embeds BaseWidget
				// (e.g. inputs.Label embedded in inputs.Button), recurse into
				// its non-BaseWidget config fields too.
				out = append(out, collectConfigFields(embStruct, base, visited, addImport, nil, elemPath)...)
			}
			continue
		}
		if sig, isFn := f.Type().(*types.Signature); isFn {
			// A niladic `OnClick func()` field is the one func field with a
			// serializable shape: its action is a command id dispatched via
			// command.Cmd(id). Surface it as a synthetic "command" field so
			// the inspector edits the id (a plain string) and sourcetrip
			// round-trips it as `OnClick: command.Cmd("id")`. Every other
			// func field stays out of the schema — no editor can set an
			// arbitrary closure. Keyed off the name + the empty signature,
			// not a tag, so it stays naked-Go-shape (see package doc).
			if f.Name() == "OnClick" && sig.Params().Len() == 0 && sig.Results().Len() == 0 {
				out = append(out, fieldEntry{Name: f.Name(), GoType: "command"})
			}
			continue
		}
		if isCallbackBundle(f.Type()) {
			// Struct fields whose underlying type contains function
			// fields (e.g. inputs.DesignerHooks: a bundle of
			// designer-mode callbacks) aren't user-configurable
			// properties — no inspector editor can sensibly set a
			// callback. Skip them so the inspector doesn't render an
			// unsupported row.
			continue
		}
		opts := enumOptionsFor(f.Type())
		entry := fieldEntry{
			Name:        f.Name(),
			GoType:      enumAwareGoType(f.Type(), opts, addImport),
			EnumOptions: opts,
			FieldType:   f.Type(),
		}
		if elemNamed, elemStruct := treeShapeElement(f.Type(), base); elemStruct != nil && !elemPath[elemNamed] {
			// Slice-of-named-struct: recurse into the element struct's
			// config fields so the inspector can render a tree-shape editor.
			// Pass a fresh `visited` so the element's own embedding/recursion
			// is tracked independently of the outer widget walk, and extend
			// elemPath so a recursive element type stops at its repeat.
			path := make(map[*types.Named]bool, len(elemPath)+1)
			for k := range elemPath {
				path[k] = true
			}
			path[elemNamed] = true
			entry.Element = collectConfigFields(elemStruct, base, map[*types.Named]bool{}, addImport, nil, path)
		}
		out = append(out, entry)
	}
	return out
}

// promotedThroughUnexported reports whether the method a selection index
// reaches on named is promoted only through unexported embedded fields. An
// unexported embedding is the widget's own implementation (a generic shell
// shared by sibling widgets), so its methods are the widget's API; an
// exported one (core.BaseWidget) is a base with its own schema.
func promotedThroughUnexported(named *types.Named, index []int) bool {
	var t types.Type = named
	for _, i := range index[:len(index)-1] {
		if p, ok := t.(*types.Pointer); ok {
			t = p.Elem()
		}
		st, ok := t.Underlying().(*types.Struct)
		if !ok || i >= st.NumFields() {
			return false
		}
		f := st.Field(i)
		if f.Exported() {
			return false
		}
		t = f.Type()
	}
	return true
}

// collectMethodFields detects method-backed fields: pairs of a no-arg
// getter `X() T` and a single-arg setter `SetX(T)` where T is not a
// function type, AND the pair is the named type's own — declared on it, or
// promoted only through unexported embeddings (promotedThroughUnexported),
// never from an exported base such as BaseWidget. These are
// emitted as if X were a public field of type T, so widgets whose
// fields have migrated from public to getter/setter form
// (TextInput.Text, Switch.Checked, etc.) still appear in the schema
// and round-trip through gowrite/goread.
// allow, when non-nil, restricts the method-backed fields to those whose
// getter name is a key (a curated allowlist).
func collectMethodFields(named *types.Named, addImport func(*types.Package) string, allow map[string]bool) []fieldEntry {
	type entry struct {
		sig   *types.Signature
		local bool
	}
	methods := map[string]entry{}
	for _, mset := range []*types.MethodSet{
		types.NewMethodSet(named),
		types.NewMethodSet(types.NewPointer(named)),
	} {
		for i := 0; i < mset.Len(); i++ {
			sel := mset.At(i)
			fn, ok := sel.Obj().(*types.Func)
			if !ok || !fn.Exported() {
				continue
			}
			sig, ok := fn.Type().(*types.Signature)
			if !ok {
				continue
			}
			// Index length == 1 means the method lives directly on the named
			// type; longer indices mean it's promoted from an embedded field.
			// Promoted through an exported embedding (BaseWidget, Label, etc.)
			// it belongs to that base, not here. Promoted only through
			// unexported embeddings (datetime's generic pickerShell[V]) it is
			// this widget's own API, implemented by a private helper.
			local := len(sel.Index()) == 1 || promotedThroughUnexported(named, sel.Index())
			methods[fn.Name()] = entry{sig: sig, local: local}
		}
	}
	var out []fieldEntry
	for name, e := range methods {
		if strings.HasPrefix(name, "Set") {
			continue
		}
		if skipConfigFields[name] {
			// Base-behaviour / derived method-backed pairs (e.g. ColorWheel's
			// HSLA view) that must not surface as inspector fields.
			continue
		}
		if allow != nil && !allow[name] {
			continue
		}
		if !e.local {
			continue
		}
		if e.sig.Params().Len() != 0 || e.sig.Results().Len() != 1 {
			continue
		}
		setter, ok := methods["Set"+name]
		if !ok || !setter.local {
			continue
		}
		if setter.sig.Params().Len() != 1 || setter.sig.Results().Len() != 0 {
			continue
		}
		// Variadic setters (e.g. Calendar.SetSelected(dates ...time.Time))
		// can't round-trip a single prop value: the emitter would pass one
		// v.(T) where the signature wants a spread. Skip the pair so it
		// never emits uncompilable Set closures.
		if setter.sig.Variadic() {
			continue
		}
		gotT := e.sig.Results().At(0).Type()
		setT := setter.sig.Params().At(0).Type()
		if !types.Identical(gotT, setT) {
			continue
		}
		if _, isFn := gotT.(*types.Signature); isFn {
			continue
		}
		// Map-typed pairs (e.g. Graph.NodePositions/SetNodePositions) are bulk
		// state transfers, not inspector-editable properties: there's no editor
		// for a map and no round-trip representation in a node's saved props
		// (that data persists through a dedicated store). Skip them so they
		// don't leak into the schema and sourcetrip serialization.
		if _, isMap := gotT.Underlying().(*types.Map); isMap {
			continue
		}
		gotOpts := enumOptionsFor(gotT)
		out = append(out, fieldEntry{
			Name:         name,
			GoType:       enumAwareGoType(gotT, gotOpts, addImport),
			EnumOptions:  gotOpts,
			MethodBacked: true,
			FieldType:    gotT,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// dataWithCallback names the data structs that carry one optional callback
// beside their data. containsCallback alone would take them for callback
// bundles, so a widget's saved property vanished from the schema when the
// type gained its callback (inputs.GanttTimescale and TickLabel).
var dataWithCallback = map[string]bool{
	"inputs.GanttTimescale": true,
}

// isCallbackBundle reports whether t is a struct (or pointer to one) that
// injects behaviour rather than data: it contains a callback and is not named
// in dataWithCallback.
func isCallbackBundle(t types.Type) bool {
	if n := namedFromType(t); n != nil && n.Obj().Pkg() != nil &&
		dataWithCallback[n.Obj().Pkg().Name()+"."+n.Obj().Name()] {
		return false
	}
	return containsCallback(t, map[*types.Named]bool{})
}

// containsCallback reports whether t is, or contains, a function-typed
// field at any nesting depth. The visited map
// breaks cycles in self-referential types (e.g. parent pointers on
// widget structs).
func containsCallback(t types.Type, visited map[*types.Named]bool) bool {
	switch x := t.(type) {
	case *types.Signature:
		return true
	case *types.Pointer:
		return containsCallback(x.Elem(), visited)
	case *types.Named:
		if visited[x] {
			return false
		}
		visited[x] = true
		st, ok := x.Underlying().(*types.Struct)
		if !ok {
			return false
		}
		for i := 0; i < st.NumFields(); i++ {
			if containsCallback(st.Field(i).Type(), visited) {
				return true
			}
		}
	case *types.Struct:
		for i := 0; i < x.NumFields(); i++ {
			if containsCallback(x.Field(i).Type(), visited) {
				return true
			}
		}
	}
	return false
}

// collectStructFields returns the exported, non-function-typed fields of
// a flat struct (no embedding traversal). Used for BaseWidget and Style.
func collectStructFields(st *types.Struct, addImport func(*types.Package) string) []fieldEntry {
	var out []fieldEntry
	for i := 0; i < st.NumFields(); i++ {
		f := st.Field(i)
		if !f.Exported() {
			continue
		}
		if skipConfigFields[f.Name()] {
			// Behaviour/binding fields (e.g. render.Style's *Token slots) that
			// must not surface as generic Style/BaseWidget inspector fields.
			continue
		}
		if _, isFn := f.Type().(*types.Signature); isFn {
			continue
		}
		out = append(out, fieldEntry{
			Name:      f.Name(),
			GoType:    formatType(f.Type(), addImport),
			FieldType: f.Type(),
		})
	}
	return out
}

func namedFromType(t types.Type) *types.Named {
	switch x := t.(type) {
	case *types.Named:
		return x
	case *types.Pointer:
		if n, ok := x.Elem().(*types.Named); ok {
			return n
		}
	}
	return nil
}

// ctorInfo inspects the New<TypeName> function in pkg and returns the
// default-value Go expressions for its arguments after the leading id
// string, plus whether every such argument can be defaulted. Returns
// (nil, false) when there's no New<TypeName> func, when its first param
// isn't a string, or when an argument can't be synthesised (a function
// type, a pointer to a struct we don't know how to zero, an interface).
//
// "Defaulted" arguments: string→`""`, []T→`nil`, int/named-int→`0`,
// bool→`false`, float→`0`. The generic Construct path passes these so a
// freshly-dropped widget exists with sane defaults; props then override.
func ctorInfo(pkg *types.Package, typeName string, addImport func(*types.Package) string) ([]string, bool) {
	obj := pkg.Scope().Lookup("New" + typeName)
	if obj == nil {
		return nil, false
	}
	fn, ok := obj.(*types.Func)
	if !ok {
		return nil, false
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig.Params().Len() == 0 {
		return nil, false
	}
	// First param must be the id string.
	if b, ok := sig.Params().At(0).Type().(*types.Basic); !ok || b.Kind() != types.String {
		return nil, false
	}
	args := make([]string, 0, sig.Params().Len()-1)
	for i := 1; i < sig.Params().Len(); i++ {
		// A trailing variadic (e.g. NewDurationField(id, units ...DurationUnit))
		// is omitted: the call compiles with just the required args and the
		// constructor's own empty-means-default rule applies. Emitting a zero
		// literal would pass one nil/wrong-typed element as the spread.
		if sig.Variadic() && i == sig.Params().Len()-1 {
			break
		}
		lit, ok := zeroLiteral(sig.Params().At(i).Type(), addImport)
		if !ok {
			return nil, false
		}
		args = append(args, lit)
	}
	return args, true
}

// zeroLiteral returns a Go expression for the zero value of t, suitable
// as a constructor argument. ok is false for types we won't synthesise
// (functions, channels, maps, struct pointers, etc.). Interfaces take nil:
// every glimmer constructor that accepts one tolerates it (e.g. NewImage
// with a nil source paints an empty frame), and without this the widget
// falls out of CtorExtraArgs and gowrite emits an id-only call that won't
// compile.
func zeroLiteral(t types.Type, addImport func(*types.Package) string) (string, bool) {
	switch x := t.(type) {
	case *types.Interface:
		return "nil", true
	case *types.Basic:
		switch {
		case x.Info()&types.IsString != 0:
			return `""`, true
		case x.Info()&types.IsBoolean != 0:
			return "false", true
		case x.Info()&(types.IsInteger|types.IsFloat) != 0:
			return "0", true
		}
		return "", false
	case *types.Slice:
		return "nil", true
	case *types.Named:
		// A named interface (e.g. image.Image): nil is its zero value.
		if _, ok := x.Underlying().(*types.Interface); ok {
			return "nil", true
		}
		// Named-int (enum) → 0, named-string → "".
		if b, ok := x.Underlying().(*types.Basic); ok && b.Info()&(types.IsInteger|types.IsFloat) != 0 {
			return "0", true
		}
		if b, ok := x.Underlying().(*types.Basic); ok && b.Info()&types.IsString != 0 {
			return `""`, true
		}
		// Named struct (e.g. render.Fill, color.RGBA) → composite zero literal
		// like "color.RGBA{}". Registers the import so the emitted call
		// compiles. Without this, widgets whose constructor takes a struct
		// (e.g. ColorField) fall out of CtorExtraArgs and gowrite emits an
		// id-only call that won't compile.
		if _, ok := x.Underlying().(*types.Struct); ok && x.Obj().Pkg() != nil {
			return formatType(x, addImport) + "{}", true
		}
		return "", false
	case *types.Pointer:
		// e.g. *ebiten.Image — nil is a valid arg, the widget tolerates it.
		return "nil", true
	}
	return "", false
}

// deprecatedEnumConsts are enum constants the schema must not offer, keyed by
// package path + "." + const name. A deprecated alias shares its value with
// the name that replaced it, and the alias tie-break below would otherwise keep
// whichever spelling sorts first; listing the old name here makes the schema
// report the replacement. UITextStyleDisplay is a deprecated alias of
// UITextStyleDisplaySmall (value 9) in glimmer/theme. Remove an entry once
// glimmer drops the alias it names.
var deprecatedEnumConsts = map[string]bool{
	"github.com/ricochet2200/glimmer/theme.UITextStyleDisplay": true,
}

// enumOptionsFor returns the package-level consts of named type t, in
// iota order, when t is an "enum": a named type whose underlying type is
// an integer and whose declaring package declares at least one const of
// that type. Returns nil otherwise (t isn't named, isn't integer-backed,
// has no package, or has no matching consts).
//
// Ordering: consts are sorted by their integer value, then by name for
// ties. That reproduces source iota order for the common `const ( A Type
// = iota; B; C )` shape without needing the AST. Aliases that share a
// value are deduplicated, preferring the name whose prefix matches the
// type name (so type WidgetColor keeps WidgetColorPrimary over an alias
// ButtonColorPrimary), else the lexically first.
func enumOptionsFor(t types.Type) []enumOpt {
	// Unwrap type aliases (e.g. inputs.SelectionMode = selection.Mode) — under
	// Go's default gotypesalias an alias is a *types.Alias, not the *types.Named
	// it points at, so without this the aliased enum yields no options and its
	// inspector cell degrades to a non-editable label.
	named, ok := types.Unalias(t).(*types.Named)
	if !ok {
		return nil
	}
	basic, ok := named.Underlying().(*types.Basic)
	if !ok || basic.Info()&types.IsInteger == 0 {
		return nil
	}
	pkg := named.Obj().Pkg()
	if pkg == nil {
		return nil
	}
	var entries []enumOpt
	scope := pkg.Scope()
	for _, name := range scope.Names() {
		c, ok := scope.Lookup(name).(*types.Const)
		if !ok {
			continue
		}
		if !c.Exported() {
			// Skip internal sentinels like `text styleVariantCount` — they
			// share the named type but aren't user-selectable values.
			continue
		}
		if deprecatedEnumConsts[pkg.Path()+"."+name] {
			// Skip deprecated aliases so the value is named by its replacement.
			continue
		}
		if c.Type() != named {
			continue
		}
		if c.Val().Kind() != constant.Int {
			continue
		}
		v, exact := constant.Int64Val(c.Val())
		if !exact {
			continue
		}
		entries = append(entries, enumOpt{Name: name, Value: v})
	}
	if len(entries) == 0 {
		return nil
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Value != entries[j].Value {
			return entries[i].Value < entries[j].Value
		}
		return entries[i].Name < entries[j].Name
	})
	typeName := named.Obj().Name()
	out := make([]enumOpt, 0, len(entries))
	for i := 0; i < len(entries); {
		j := i
		best := entries[i]
		for j < len(entries) && entries[j].Value == entries[i].Value {
			if strings.HasPrefix(entries[j].Name, typeName) && !strings.HasPrefix(best.Name, typeName) {
				best = entries[j]
			}
			j++
		}
		out = append(out, best)
		i = j
	}
	if typeName == "LayoutKind" && pkg.Path() == "github.com/ricochet2200/glimmer/inputs" {
		// LayoutKind's consts double as the on-disk "layout" prop vocabulary
		// (see inputs.LayoutKind's doc comment): garnish's sourcetrip hand-
		// maintains a string switch over the bare names ("None", "Vertical",
		// …) independent of the Go identifier spelling. The identifiers carry
		// a Layout prefix (LayoutNone, LayoutVertical, …); strip it so the
		// schema reports the vocabulary sourcetrip and the inspector persist.
		for i := range out {
			out[i].Name = strings.TrimPrefix(out[i].Name, "Layout")
		}
	}
	return out
}

// treeShapeElement reports whether t is a slice whose element type is a
// named struct that should be edited as a tree-shape list (a list of
// rows, each row an inspector over the element's fields). Returns the
// element's named type and underlying *types.Struct when so, nils otherwise.
//
// Excluded:
//   - non-slice types
//   - slices of non-struct elements ("[]string", "[]int") — those get a
//     simple list editor, not tree-shape; the renderer keys off Element
//     being nil
//   - slices of widgets ("[]core.Widget", "[]*inputs.Accordion") —
//     child-widget collections the canvas edits via drag-drop, not the
//     inspector; detected by the element struct transitively embedding
//     BaseWidget
//   - "[]color.RGBA" — RGBA's fields are uint8 channels; rendering four
//     number inputs per swatch is worse than the dedicated color editor
//     a later pass will route to. Skipped here so it stays out of the
//     tree-shape path until then.
func treeShapeElement(t types.Type, base *types.Named) (*types.Named, *types.Struct) {
	slice, ok := t.(*types.Slice)
	if !ok {
		return nil, nil
	}
	// Element may be T or *T; unwrap one pointer.
	elem := slice.Elem()
	if ptr, ok := elem.(*types.Pointer); ok {
		elem = ptr.Elem()
	}
	named, ok := elem.(*types.Named)
	if !ok {
		return nil, nil
	}
	st, ok := named.Underlying().(*types.Struct)
	if !ok {
		return nil, nil
	}
	if embedsBaseWidget(st, base, map[*types.Named]bool{}) {
		return nil, nil
	}
	obj := named.Obj()
	if obj.Pkg() != nil && obj.Pkg().Path() == "image/color" && obj.Name() == "RGBA" {
		return nil, nil
	}
	return named, st
}

// formatType renders a Go type as the syntactic string the inspector
// uses to choose an editor (e.g. "string", "*color.RGBA", "render.Box",
// "core.SizeHints"). Imports of named types are registered via addImport.
// enumAwareGoType is formatType, except an ENUM field (one with options) uses
// its UNALIASED type. The emit path qualifies an option as "<GoType pkg>.<Name>"
// and the enum codec is keyed by GoType, both of which live in the package that
// declares the option consts — the underlying type's package, not the alias's.
// So an aliased enum (inputs.SelectionMode = selection.Mode) must report
// "selection.Mode", or emit produces the non-existent inputs.Single.
func enumAwareGoType(t types.Type, opts []enumOpt, addImport func(*types.Package) string) string {
	if len(opts) > 0 {
		return formatType(types.Unalias(t), addImport)
	}
	return formatType(t, addImport)
}

func formatType(t types.Type, addImport func(*types.Package) string) string {
	switch x := t.(type) {
	case *types.Basic:
		return x.Name()
	case *types.Pointer:
		return "*" + formatType(x.Elem(), addImport)
	case *types.Slice:
		return "[]" + formatType(x.Elem(), addImport)
	case *types.Map:
		return "map[" + formatType(x.Key(), addImport) + "]" + formatType(x.Elem(), addImport)
	case *types.Named:
		obj := x.Obj()
		pkg := obj.Pkg()
		if pkg == nil {
			return obj.Name()
		}
		alias := addImport(pkg)
		return alias + "." + obj.Name()
	case *types.Alias:
		// Go 1.22+: type aliases (e.g. inputs.SelectionMode = selection.Mode)
		// appear as *types.Alias rather than being transparently rewritten
		// to the underlying *types.Named. Emit the alias's own qualified
		// name so the generated code references the package the caller
		// typed it as (inputs.SelectionMode), not the underlying package
		// (selection.Mode). Without this case the switch falls through to
		// t.String() which emits the full import path as a type literal —
		// not valid Go.
		obj := x.Obj()
		pkg := obj.Pkg()
		if pkg == nil {
			return obj.Name()
		}
		alias := addImport(pkg)
		return alias + "." + obj.Name()
	case *types.Interface:
		if x.Empty() {
			return "any"
		}
		return x.String()
	}
	return t.String()
}

func emit(widgets []widgetEntry, baseFields, styleFields []fieldEntry, imports map[string]string, themeIcons map[string]string, tg *typedHelpers) []byte {
	var b bytes.Buffer

	b.WriteString("// Code generated by genwidgetschema. DO NOT EDIT.\n")
	b.WriteString("\n")
	b.WriteString("package widgetschema\n")
	b.WriteString("\n")

	// Imports — sorted for stability.
	importPaths := make([]string, 0, len(imports))
	for p := range imports {
		importPaths = append(importPaths, p)
	}
	sort.Strings(importPaths)
	b.WriteString("import (\n")
	for _, p := range importPaths {
		alias := imports[p]
		// Always emit the alias explicitly so a renamed import never
		// silently breaks the closures below.
		fmt.Fprintf(&b, "\t%s %q\n", alias, p)
	}
	b.WriteString(")\n\n")

	// Field type — single shape, accessors take core.Widget.
	b.WriteString(`// EnumOption is one selectable value of an enum-typed field: the Go
// const's exported name (shown in the picker and stored in props) and its
// integer value (used to round-trip to/from the concrete enum type).
type EnumOption struct {
	Name  string
	Value int64
}

// Field describes one configurable property of a widget. Get and Set
// take a core.Widget; for BaseWidget fields they reach in via w.Base(),
// for Style fields via w.Style(), and for widget-specific fields they
// type-assert w to the concrete type. The GoType string lets the
// inspector pick an editor without inspecting the closure body.
//
// EnumOptions is non-empty when GoType is a Go enum (a named integer type
// with package-level const declarations); the options are in iota order
// and the inspector renders a combobox over their names.
//
// Element is non-nil when GoType is "[]NamedStruct" — a slice of a named
// struct that isn't itself a widget. It holds the element struct's own
// fields, so the inspector can render the property as a "tree-shape"
// editor (a list of rows, one inspector per element, with add/delete).
// Element entries carry Name, GoType, EnumOptions, and (recursively)
// Element — their Get/Set are nil because element data lives in the
// node's saved props as []map[string]any, not on a live widget.
type Field struct {
	Name        string
	GoType      string
	Get         func(core.Widget) any
	Set         func(core.Widget, any)
	EnumOptions []EnumOption
	Element     []Field
	// MethodBacked is true when Get / Set call the widget's X() / SetX()
	// methods rather than reading or writing an exported struct field of
	// the same name. Round-trip code (gowrite, goread, sourcetrip) uses
	// this to emit a SetX(v) statement and to recognise that same
	// statement on parse, instead of falling back to X = v.
	MethodBacked bool
	// CallSetter calls the widget's Set<Name> method with its side effects
	// (style re-resolution, spinner allocation, repaint), the way the old
	// reflective method lookup did, but as a generated typed call — so the
	// linker can drop every method nothing references. It is nil when the
	// widget type has no qualifying Set<Name> method for this field; use
	// Set (the bare field assignment) then. The comma-ok assertion keeps
	// the old "wrong dynamic type means fall back" behaviour.
	CallSetter func(core.Widget, any) bool
	// FromMaps builds this element field's typed slice from prop maps, and
	// ToMaps converts the typed slice back to prop maps. Nil for fields
	// without Element.
	FromMaps func(items []any) any
	ToMaps   func(v any) []any
}

// TypeSchema groups the configurable fields of one type.
type TypeSchema struct {
	TypeName     string
	ConfigFields []Field
}

`)

	// BaseWidgetSchema — applies to every widget via .Base().
	b.WriteString("// BaseWidgetSchema is the Tier 1 set of fields every widget exposes.\n")
	b.WriteString("// Inspector iterates this for every selected widget regardless of type.\n")
	b.WriteString("var BaseWidgetSchema = TypeSchema{\n")
	b.WriteString("\tTypeName: \"*core.BaseWidget\",\n")
	b.WriteString("\tConfigFields: []Field{\n")
	for _, f := range baseFields {
		emitBaseField(&b, f)
	}
	b.WriteString("\t},\n")
	b.WriteString("}\n\n")

	// StyleSchema — applies via w.Style().
	b.WriteString("// StyleSchema is the set of fields exposed for a widget's Style.\n")
	b.WriteString("// Inspector iterates this for every selected widget; Get is safe to\n")
	b.WriteString("// call on a nil Style (returns nil), but Set requires the caller to\n")
	b.WriteString("// have ensured Style() is non-nil.\n")
	b.WriteString("var StyleSchema = TypeSchema{\n")
	b.WriteString("\tTypeName: \"*render.Style\",\n")
	b.WriteString("\tConfigFields: []Field{\n")
	for _, f := range styleFields {
		emitStyleField(&b, f)
	}
	b.WriteString("\t},\n")
	b.WriteString("}\n\n")

	// WidgetRegistry.
	b.WriteString("// WidgetRegistry maps a widget's pointer-typed name to its widget-\n")
	b.WriteString("// specific config fields (Tier 2). Tier 1 (BaseWidget, Style) is\n")
	b.WriteString("// handled by BaseWidgetSchema and StyleSchema.\n")
	b.WriteString("var WidgetRegistry = map[string]TypeSchema{\n")
	for _, w := range widgets {
		if len(w.Fields) == 0 {
			continue // present only for the Constructors map below
		}
		typeName := "*" + w.PkgName + "." + w.TypeName
		fmt.Fprintf(&b, "\t%q: {\n", typeName)
		fmt.Fprintf(&b, "\t\tTypeName: %q,\n", typeName)
		b.WriteString("\t\tConfigFields: []Field{\n")
		for _, f := range w.Fields {
			emitWidgetField(&b, w.PkgName, w.TypeName, f)
		}
		b.WriteString("\t\t},\n")
		b.WriteString("\t},\n")
	}
	b.WriteString("}\n\n")

	// Constructors.
	b.WriteString("// Constructors maps a widget's pointer-typed name to a function that\n")
	b.WriteString("// builds a fresh instance with the given id and default values for\n")
	b.WriteString("// any extra constructor arguments. The generic Construct path uses\n")
	b.WriteString("// this to instantiate a widget before applying its saved props.\n")
	b.WriteString("// Widgets whose constructor takes an argument the generator can't\n")
	b.WriteString("// synthesise (a func, an *ebiten.Image element, an interface) are\n")
	b.WriteString("// absent — they aren't palette-droppable.\n")
	b.WriteString("var Constructors = map[string]func(id string) core.Widget{\n")
	// core.BaseWidget isn't a "widget" in the scanned sense (it's the base
	// everything embeds), but the catalog exposes a bare-BaseWidget entry
	// for page roots / layout hosts, so the round-trip needs to instantiate
	// it.
	b.WriteString("\t\"*core.BaseWidget\": func(id string) core.Widget { return core.NewBaseWidget(id) },\n")
	for _, w := range widgets {
		if !w.CtorOK {
			continue
		}
		typeName := "*" + w.PkgName + "." + w.TypeName
		callArgs := "id"
		if len(w.CtorArgs) > 0 {
			callArgs = "id, " + strings.Join(w.CtorArgs, ", ")
		}
		fmt.Fprintf(&b, "\t%q: func(id string) core.Widget { return %s.New%s(%s) },\n",
			typeName, w.PkgName, w.TypeName, callArgs)
	}
	b.WriteString("}\n\n")

	// CtorExtraArgs.
	b.WriteString("// CtorExtraArgs maps a widget's pointer-typed name to the Go source\n")
	b.WriteString("// for its New<Type> constructor arguments *after* the leading id —\n")
	b.WriteString("// e.g. \"0\" for NewSplitter(id, SplitterOrientation), \"nil\" for\n")
	b.WriteString("// NewMenu(id, []MenuItem), \"\\\"\\\"\" for NewButton(id, text). The\n")
	b.WriteString("// generic Emit path uses this to write a constructor call with the\n")
	b.WriteString("// right arity (registry fields / special props then set real values).\n")
	b.WriteString("// Empty string when the constructor takes only id.\n")
	b.WriteString("var CtorExtraArgs = map[string]string{\n")
	b.WriteString("\t\"*core.BaseWidget\": \"\",\n")
	for _, w := range widgets {
		if !w.CtorOK {
			continue
		}
		typeName := "*" + w.PkgName + "." + w.TypeName
		fmt.Fprintf(&b, "\t%q: %q,\n", typeName, strings.Join(w.CtorArgs, ", "))
	}
	b.WriteString("}\n\n")

	// ThemeIconNames.
	b.WriteString("// ThemeIconNames maps a glimmer theme icon constant's name (IconClose)\n")
	b.WriteString("// to its value (\"close\"), so the reader can read theme.IconClose where a\n")
	b.WriteString("// string field takes an icon name.\n")
	b.WriteString("var ThemeIconNames = map[string]string{\n")
	iconNames := make([]string, 0, len(themeIcons))
	for name := range themeIcons {
		iconNames = append(iconNames, name)
	}
	sort.Strings(iconNames)
	for _, name := range iconNames {
		fmt.Fprintf(&b, "\t%q: %q,\n", name, themeIcons[name])
	}
	b.WriteString("}\n\n")
	tg.emit(&b)
	return b.Bytes()
}

func emitBaseField(b *bytes.Buffer, f fieldEntry) {
	fmt.Fprintf(b, "\t\t{Name: %q, GoType: %q,\n", f.Name, f.GoType)
	if f.MethodBacked {
		fmt.Fprintf(b, "\t\t\tGet: func(w core.Widget) any { return w.Base().%s() },\n", f.Name)
		fmt.Fprintf(b, "\t\t\tSet: func(w core.Widget, v any) { w.Base().Set%s(v.(%s)) },\n", f.Name, f.GoType)
		b.WriteString("\t\t\tMethodBacked: true,\n")
	} else {
		fmt.Fprintf(b, "\t\t\tGet: func(w core.Widget) any { return w.Base().%s },\n", f.Name)
		fmt.Fprintf(b, "\t\t\tSet: func(w core.Widget, v any) { w.Base().%s = v.(%s) },\n", f.Name, f.GoType)
	}
	emitElementClosures(b, f, "\t\t\t")
	emitEnumOptions(b, f, "\t\t\t")
	b.WriteString("\t\t},\n")
}

func emitStyleField(b *bytes.Buffer, f fieldEntry) {
	fmt.Fprintf(b, "\t\t{Name: %q, GoType: %q,\n", f.Name, f.GoType)
	fmt.Fprintf(b, "\t\t\tGet: func(w core.Widget) any { if s := w.Style(); s != nil { return s.%s }; return nil },\n", f.Name)
	fmt.Fprintf(b, "\t\t\tSet: func(w core.Widget, v any) { if s := w.Style(); s != nil { s.%s = v.(%s) } },\n", f.Name, f.GoType)
	emitElementClosures(b, f, "\t\t\t")
	b.WriteString("\t\t},\n")
}

// emitElementClosures writes FromMaps/ToMaps for a field with Element.
func emitElementClosures(b *bytes.Buffer, f fieldEntry, indent string) {
	if len(f.Element) == 0 {
		return
	}
	id := sanitizeTypeIdent(f.GoType)
	fmt.Fprintf(b, "%sFromMaps: fromMaps_%s,\n%sToMaps: toMaps_%s,\n", indent, id, indent, id)
}

func emitWidgetField(b *bytes.Buffer, pkgName, typeName string, f fieldEntry) {
	fmt.Fprintf(b, "\t\t{Name: %q, GoType: %q,\n", f.Name, f.GoType)
	if f.CallSetter {
		fmt.Fprintf(b, "\t\t\tCallSetter: func(w core.Widget, v any) bool { x, ok := v.(%s); if !ok { return false }; w.(*%s.%s).Set%s(x); return true },\n", f.GoType, pkgName, typeName, f.Name)
	}
	emitElementClosures(b, f, "\t\t\t")
	if f.MethodBacked {
		fmt.Fprintf(b, "\t\t\tGet: func(w core.Widget) any { return w.(*%s.%s).%s() },\n", pkgName, typeName, f.Name)
		fmt.Fprintf(b, "\t\t\tSet: func(w core.Widget, v any) { w.(*%s.%s).Set%s(v.(%s)) },\n", pkgName, typeName, f.Name, f.GoType)
		b.WriteString("\t\t\tMethodBacked: true,\n")
	} else {
		fmt.Fprintf(b, "\t\t\tGet: func(w core.Widget) any { return w.(*%s.%s).%s },\n", pkgName, typeName, f.Name)
		fmt.Fprintf(b, "\t\t\tSet: func(w core.Widget, v any) { w.(*%s.%s).%s = v.(%s) },\n", pkgName, typeName, f.Name, f.GoType)
	}
	emitEnumOptions(b, f, "\t\t\t")
	emitElementBlock(b, f, "\t\t\t")
	b.WriteString("\t\t},\n")
}

// emitElementField writes one tree-shape element field. Element fields
// have no Get/Set (their data lives in the node's props, not on a live
// widget). They carry EnumOptions for enum-typed element fields and nest
// recursively when the element type has its own []NamedStruct field.
// indent is the leading tabs for this nesting level.
func emitElementField(b *bytes.Buffer, f fieldEntry, indent string) {
	if len(f.Element) == 0 && len(f.EnumOptions) == 0 {
		fmt.Fprintf(b, "%s{Name: %q, GoType: %q},\n", indent, f.Name, f.GoType)
		return
	}
	fmt.Fprintf(b, "%s{Name: %q, GoType: %q,\n", indent, f.Name, f.GoType)
	emitEnumOptions(b, f, indent+"\t")
	emitElementBlock(b, f, indent+"\t")
	fmt.Fprintf(b, "%s},\n", indent)
}

// emitEnumOptions writes the `EnumOptions: []EnumOption{...}` line for f
// when it's an enum field. No-op otherwise. indent is the leading tabs.
func emitEnumOptions(b *bytes.Buffer, f fieldEntry, indent string) {
	if len(f.EnumOptions) == 0 {
		return
	}
	fmt.Fprintf(b, "%sEnumOptions: []EnumOption{", indent)
	for i, opt := range f.EnumOptions {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(b, "{Name: %q, Value: %d}", opt.Name, opt.Value)
	}
	b.WriteString("},\n")
}

// emitElementBlock writes the `Element: []Field{...}` block for f when it
// has element fields. No-op otherwise. indent is the leading tabs.
func emitElementBlock(b *bytes.Buffer, f fieldEntry, indent string) {
	if len(f.Element) == 0 {
		return
	}
	fmt.Fprintf(b, "%sElement: []Field{\n", indent)
	for _, ef := range f.Element {
		emitElementField(b, ef, indent+"\t")
	}
	fmt.Fprintf(b, "%s},\n", indent)
}

// _ = strings is a placeholder so unused-import warnings during early
// iteration don't bury real errors.
var _ = strings.Builder{}

// shapeBaseField builds the Shape entry from the Shape()/SetShape() pair of
// *core.BaseWidget; it is fatal when either method is missing.
func shapeBaseField(base *types.Named) fieldEntry {
	mset := types.NewMethodSet(types.NewPointer(base))
	var getter *types.Func
	for _, name := range []string{"Shape", "SetShape"} {
		var fn *types.Func
		for i := 0; i < mset.Len(); i++ {
			if f, ok := mset.At(i).Obj().(*types.Func); ok && f.Name() == name {
				fn = f
			}
		}
		if fn == nil {
			log.Fatalf("core.BaseWidget has no %s method", name)
		}
		if name == "Shape" {
			getter = fn
		}
	}
	res := getter.Type().(*types.Signature).Results()
	if res.Len() != 1 {
		log.Fatalf("core.BaseWidget.Shape must return one value")
	}
	return fieldEntry{Name: "Shape", GoType: "render.ShapeRole", MethodBacked: true, EnumOptions: enumOptionsFor(res.At(0).Type()), FieldType: res.At(0).Type()}
}
