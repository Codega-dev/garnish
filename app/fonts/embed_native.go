//go:build !js

package fonts

import _ "embed"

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

// Files maps each bundled family name to its embedded TTF bytes. It is
// populated only in the native (non-js) build; the browser build leaves it
// empty and fetches each family on first use.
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
