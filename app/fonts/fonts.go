// Package fonts exposes the bundled design-font families and their on-demand
// asset paths.
//
// The desktop build embeds the eight variable-font TTF files and registers
// them at startup without a network call. The browser (js/wasm) build does
// not embed them: Files is empty there and each family is fetched on first
// use from its own origin, under the name returned by AssetPath.
//
// **invariant:** every family name in Bundled has an entry in the asset table
// below; in the native build it also has a non-nil entry in Files.
package fonts

// Bundled lists the bundled family names in display order. Names match Google
// Fonts family names exactly. The curated family Roboto Slab
// (fontstore.Curated) is not bundled: the file once kept for it was a saved
// web page, not a font. It is available when the font catalog is.
var Bundled = []string{
	"Roboto Flex",
	"Montserrat",
	"Roboto Mono",
	"Oswald",
	"Playfair Display",
	"Crimson Pro",
	"Dancing Script",
	"Caveat",
}

// fontAsset is the on-disk asset for one bundled family: the file's base name
// without ".ttf" and the first 12 hex digits of the SHA-256 of its bytes.
type fontAsset struct {
	base string
	hash string
}

// fontAssets maps each bundled family to its on-demand asset identity. The
// hashes are committed constants; replacing a font file without updating its
// hash (and the file name build-webapp.sh derives from it) breaks the
// native test in fonts_test.go.
var fontAssets = map[string]fontAsset{
	"Roboto Flex":      {"roboto-flex", "9b523f7d8259"},
	"Montserrat":       {"montserrat", "0f7b311b2f32"},
	"Roboto Mono":      {"roboto-mono", "66a80e79d17e"},
	"Oswald":           {"oswald", "5b38c246e255"},
	"Playfair Display": {"playfair-display", "c40f2293766a"},
	"Crimson Pro":      {"crimson-pro", "16aa9fb7300a"},
	"Dancing Script":   {"dancing-script", "21808625578f"},
	"Caveat":           {"caveat", "0bdb6b660482"},
}

// AssetPath returns the on-demand path for family's font file, of the form
// "fonts/<base>.<hash>.ttf", where <base> is the file's base name without
// ".ttf" and <hash> is the first 12 hex digits of the SHA-256 of its bytes.
// It is available in both the native and the js/wasm builds. The second
// return value is false for families that are not bundled.
func AssetPath(family string) (string, bool) {
	a, ok := fontAssets[family]
	if !ok {
		return "", false
	}
	return "fonts/" + a.base + "." + a.hash + ".ttf", true
}
