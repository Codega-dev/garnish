package widgets

// Corner radii for garnish chrome that hasn't moved to glimmer's ShapeRole
// system. glimmer removed the radius tokens — corner shape is authored through
// shape roles now (render.Sharp/Soft/Pill + theme.ShapeRadius), not theme
// numbers — so these are private package constants rather than theme.Tokens
// reads. They mirror glimmer/themes/build.go's transitional radius consts: the
// values these chrome elements rendered with. A later cleanup can give each
// widget a shape role and resolve the radius from its size at draw time.
const (
	radiusXS   = 4
	radiusSm   = 8
	radiusMd   = 12
	radiusFull = 999 // pill sentinel — render clamps to half the short extent
)
