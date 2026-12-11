package cards

// Corner radii cards still number directly: tile corners and pill chips.
// Values mirror widgets/radius.go (which mirrors glimmer's transitional
// radius consts) — keep them identical until both sides move to shape
// roles (render.Sharp/Soft/Pill + theme.ShapeRadius). Prefer shape roles
// for anything new.
const (
	cardRadiusXS   = 4
	cardRadiusFull = 999 // pill sentinel — render clamps to half the short extent
)
