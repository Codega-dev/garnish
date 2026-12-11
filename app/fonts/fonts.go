// Package fonts embeds the nine bundled variable-font TTF files and exposes
// them by family name so fontstore can register them at startup without a
// network call or Google Fonts API key.
//
// **invariant:** every family name in Bundled has a non-nil entry in Files.
package fonts

import _ "embed"

// Bundled lists the nine curated family names in display order.
// Names match Google Fonts family names exactly.
var Bundled = []string{
	"Roboto Flex",
	"Montserrat",
	"Roboto Slab",
	"Roboto Mono",
	"Oswald",
	"Playfair Display",
	"Crimson Pro",
	"Dancing Script",
	"Caveat",
}

//go:embed roboto-flex.ttf
var robotoFlex []byte

//go:embed montserrat.ttf
var montserrat []byte

//go:embed roboto-slab.ttf
var robotoSlab []byte

//go:embed roboto-mono.ttf
var robotoMono []byte

//go:embed oswald.ttf
var oswald []byte

//go:embed playfair-display.ttf
var playfairDisplay []byte

//go:embed crimson-pro.ttf
var crimsonPro []byte

//go:embed dancing-script.ttf
var dancingScript []byte

//go:embed caveat.ttf
var caveat []byte

// Files maps each family name to its embedded TTF bytes.
var Files = map[string][]byte{
	"Roboto Flex":      robotoFlex,
	"Montserrat":       montserrat,
	"Roboto Slab":      robotoSlab,
	"Roboto Mono":      robotoMono,
	"Oswald":           oswald,
	"Playfair Display": playfairDisplay,
	"Crimson Pro":      crimsonPro,
	"Dancing Script":   dancingScript,
	"Caveat":           caveat,
}
