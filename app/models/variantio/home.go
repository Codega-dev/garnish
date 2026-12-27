package variantio

import (
	"slices"

	"github.com/ricochet2200/glimmer/catalog"
)

// This file decides which package a variant belongs in: the Go package that
// declares its base widget's constructor. A widget package's variants file
// gets only that package's own variants, so a save can never plant a foreign
// variant (and its imports) into a package that does not own it.
//
// The rule, per the variants KB page: a glimmer widget package's variants
// file holds only variants whose base is declared in that same package —
// every emitted file then compiles (no self-import) and its init registers
// without panicking (RegisterVariant validates the base, so an unknown base
// would fail loudly at startup). "Widget package" means any package some
// registered widget names as its own, so in the designer garnish's cards
// counts too. Every other package keeps the project-wide overlay model: it
// may hold variants of dependency (glimmer) widgets and project-local
// widgets, because the project binary imports every owner and the global
// catalog resolves them all.
//
// **invariant:** a package is told by its import path, never by its name: a
// project's own pages or cards folder is not garnish's.

// Package is the package that a variants file belongs to.
type Package struct {
	Name string
	// ImportPath is empty for a folder without a go.mod above it. Such a folder
	// is a project's: widget packages are always in a module.
	ImportPath string
}

const glimmerModule = "github.com/ricochet2200/glimmer"

// widgetPackage is the import path of the package that declares w's
// constructor, "" when w does not say.
func widgetPackage(w catalog.Widget) string {
	if w.ImportPath == "" && w.Qualifier != "" {
		return glimmerModule + "/" + w.Qualifier
	}
	return w.ImportPath
}

// ownerOverlay pins a base to its owning package without importing the
// owner's package: garnish-local widgets (e.g. cards.FontCard) register into
// glimmer's catalog only in binaries that import them, so a test (or a
// glimmer-side saver that must not know garnish) declares the mapping here
// instead. Production binaries that import the owner need no entry —
// OwnerPackage reads the live catalog first-hand.
var ownerOverlay = map[string]string{}

// RegisterOwnerPackage pins base's owning package for OwnerPackage and the
// emit filter. Intended for bases whose owner's package the caller must not
// import (tests) or that register too late to be visible at save time.
func RegisterOwnerPackage(base, pkg string) { ownerOverlay[base] = pkg }

// UnregisterOwnerPackage removes a RegisterOwnerPackage pin.
func UnregisterOwnerPackage(base string) { delete(ownerOverlay, base) }

// OwnerPackage reports the import path of the package that declares base's constructor —
// the package a variant of base belongs in. Virtual child kinds (TreeCell)
// resolve through their owning parent, since kinds declare no schema of
// their own. ok=false when no owner is visible: the base is registered
// nowhere this binary imports.
func OwnerPackage(base string) (pkg string, ok bool) {
	if p, pinned := ownerOverlay[base]; pinned {
		return p, true
	}
	if parent, _, isKind := catalog.VirtualChildSpecs(base); isKind && parent != base {
		return OwnerPackage(parent)
	}
	w, _ := catalog.Get(base)
	pkg = widgetPackage(w)
	return pkg, pkg != ""
}

// isWidgetPackage reports whether pkg declares a widget of the live
// registry. The check runs against the live registry, so in a binary that
// imports garnish's cards package that counts as known and a save there holds
// only cards-owned variants; project packages stay overlays, whatever their
// name. Either way a glimmer widget package never receives a variant it does
// not own, which is the incident being fixed.
func isWidgetPackage(pkg Package) bool {
	return pkg.ImportPath != "" && slices.ContainsFunc(catalog.All(), func(w catalog.Widget) bool {
		return widgetPackage(w) == pkg.ImportPath
	})
}

// FilterForPackage keeps the variants that may be written into pkg: a widget
// package's own. A project's package additionally keeps overlays — variants of
// dependency and project-local bases — because the project binary imports every
// owner. A widget package drops those: a foreign variant there would either
// reintroduce a cross-project import or panic init (RegisterVariant rejects
// unknown bases), the two failure modes of the 2026-11-13 inputs/variants_gen.go.
func FilterForPackage(pkg Package, variants []catalog.Variant) []catalog.Variant {
	if !isWidgetPackage(pkg) {
		return variants
	}
	out := make([]catalog.Variant, 0, len(variants))
	for _, v := range variants {
		if owner, ok := OwnerPackage(v.Base); ok && owner == pkg.ImportPath {
			out = append(out, v)
		}
	}
	return out
}
