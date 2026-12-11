package variantio

import (
	"strings"

	"example.com/garnish/app/enumcodec"
	"example.com/garnish/app/widgetschema"
	"github.com/ricochet2200/glimmer/catalog"
)

// This file bridges an enum field override between its typed value (as glimmer's
// FieldSpec.Set needs it) and the readable Go constant emitted to / parsed from
// variants_gen.go — reflection-free, via the schema's EnumOptions and the
// enumcodec type registry. A built app never runs this: it compiles the emitted
// constant directly.

// enumPkgImports maps an enum type's package prefix (the part of its GoType
// before the dot, e.g. "containers") to the import path the emitted constant
// needs. Custom-widget enum packages aren't listed, so those overrides fall
// back to being skipped rather than emitting an unresolved import.
var enumPkgImports = map[string]string{
	"theme":     "github.com/ricochet2200/glimmer/theme",
	"inputs":    "github.com/ricochet2200/glimmer/inputs",
	"dialogs":   "github.com/ricochet2200/glimmer/dialogs",
	"files":     "github.com/ricochet2200/glimmer/files",
	"selection": "github.com/ricochet2200/glimmer/selection",
}

// enumFieldOf returns the schema field for base.field when it is an enum (has
// EnumOptions), else ok=false. Virtual child kinds (TreeCell) resolve through
// the owning parent's schema — kinds declare no schema of their own.
func enumFieldOf(base, field string) (widgetschema.Field, bool) {
	name := base
	if parent, _, ok := catalog.VirtualChildSpecs(base); ok {
		name = parent
	}
	w, ok := catalog.Get(name)
	if !ok {
		return widgetschema.Field{}, false
	}
	key := "*" + w.Qualifier + "." + w.Name
	lists := [][]widgetschema.Field{widgetschema.BaseWidgetSchema.ConfigFields}
	if s, ok := widgetschema.WidgetRegistry[key]; ok {
		lists = append(lists, s.ConfigFields)
	}
	for _, list := range lists {
		for _, f := range list {
			if f.Name == field && len(f.EnumOptions) > 0 {
				return f, true
			}
		}
	}
	return widgetschema.Field{}, false
}

func enumPkg(goType string) string {
	if i := strings.IndexByte(goType, '.'); i >= 0 {
		return goType[:i]
	}
	return ""
}

// emitEnumOverride returns the Go constant expression for an enum field override
// (e.g. "inputs.OverflowAuto") and records the package it needs imported.
// When the enum's package is the target package being written (targetPkg),
// the bare constant name is emitted and no import is recorded: a package
// may not import itself, so a qualifier naming the file's own package is
// stripped (the same rule gowrite applies to constructors).
// ok=false when base.field isn't an enum, or its package/ordinal can't be
// resolved — the caller then falls back to emitScalar.
func emitEnumOverride(base string, fo catalog.FieldOverride, pkgs map[string]bool, targetPkg string) (string, bool) {
	f, ok := enumFieldOf(base, fo.Field)
	if !ok {
		return "", false
	}
	ord, ok := overrideOrdinal(f, fo.Value)
	if !ok {
		return "", false
	}
	name := ""
	for _, o := range f.EnumOptions {
		if int(o.Value) == ord {
			name = o.Name
			break
		}
	}
	if name == "" {
		return "", false
	}
	pkg := enumPkg(f.GoType)
	if _, known := enumPkgImports[pkg]; !known {
		return "", false // custom-widget enum package — not yet emittable
	}
	if pkg == targetPkg {
		return name, true // own package — bare, no import
	}
	pkgs[pkg] = true
	return pkg + "." + name, true
}

// overrideOrdinal returns the ordinal for an enum override value, whether stored
// typed (e.g. theme.ButtonSize) or as a bare ordinal int.
func overrideOrdinal(f widgetschema.Field, v any) (int, bool) {
	if i, ok := v.(int); ok {
		return i, true
	}
	return enumcodec.Ordinal(f.GoType, v)
}

// decodeEnumConst resolves a parsed pkg.Const selector for an enum field to its
// typed value. ok=false when base.field isn't an enum or the const is unknown.
func decodeEnumConst(base, field, constName string) (any, bool) {
	f, ok := enumFieldOf(base, field)
	if !ok {
		return nil, false
	}
	for _, o := range f.EnumOptions {
		if o.Name == constName {
			return enumcodec.FromOrdinal(f.GoType, int(o.Value))
		}
	}
	return nil, false
}
