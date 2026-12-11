package variantio

import (
	"github.com/ricochet2200/glimmer/catalog"
)

// This file decides which package a variant belongs in: the Go package that
// declares its base widget's constructor. A variants file written into a
// package holds only that package's own variants; anything else is dropped
// before emit, so a save can never plant a foreign variant (and its imports)
// into a package that does not own it.
//
// The rule, per the variants KB page: a glimmer widget package's variants
// file holds only variants whose base is declared in that same package —
// every emitted file then compiles (no self-import, step 1's qualifier rule)
// and its init registers without panicking (RegisterVariant validates the
// base, so an unknown base would fail loudly at startup). "Widget package"
// means any package some registered widget names as its constructor
// qualifier, so in the designer garnish's cards counts too. Every other
// package (pages, for one) keeps the project-wide overlay model: it may hold
// variants of dependency (glimmer) widgets and project-local widgets,
// because the project binary imports every owner and the global catalog
// resolves them all.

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

// OwnerPackage reports the Go package that declares base's constructor —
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
	if w, found := catalog.Get(base); found && w.Qualifier != "" {
		return w.Qualifier, true
	}
	return "", false
}

// isGlimmerPackage reports whether pkg names a widget package in the live
// registry: some registered widget claims it as its constructor qualifier.
// The check runs against the live registry, so in a binary that imports
// garnish's cards package "cards" counts as known and a save there holds
// only cards-owned variants; plain project packages (pages, widgets, models)
// stay overlays. Either way a glimmer widget package never receives a
// variant it does not own, which is the incident being fixed.
func isGlimmerPackage(pkg string) bool {
	for _, w := range catalog.All() {
		if w.Qualifier == pkg {
			return true
		}
	}
	return false
}

// FilterForPackage keeps the variants that may be written into packageName:
// the package's own (owner == packageName). A non-glimmer (project) target
// additionally keeps overlays — variants of dependency and project-local
// bases — because the project binary imports every owner. A glimmer target
// drops those: a foreign variant there would either reintroduce a
// cross-project import or panic init (RegisterVariant rejects unknown
// bases), the two failure modes of the 2026-11-13 inputs/variants_gen.go.
func FilterForPackage(packageName string, variants []catalog.Variant) []catalog.Variant {
	if !isGlimmerPackage(packageName) {
		return variants
	}
	out := make([]catalog.Variant, 0, len(variants))
	for _, v := range variants {
		if owner, ok := OwnerPackage(v.Base); ok && owner == packageName {
			out = append(out, v)
		}
	}
	return out
}
