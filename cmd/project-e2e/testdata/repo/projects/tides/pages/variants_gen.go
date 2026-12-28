package pages

import "github.com/ricochet2200/glimmer/catalog"

// Written by hand, in an order and with words that no generator would choose. A save of
// a page leaves this file as it is.

func init() {
	springTide()
}

// springTide is not in init, where the app looks for variants.
func springTide() {
	catalog.RegisterVariant(catalog.Variant{Base: "Label", Name: "SpringTide", Summary: "twice a month"})
}

func init() {
	// The low one.
	catalog.RegisterVariant(catalog.Variant{Base: "Label", Name: "NeapTide",
		Summary: "in between"})
}
