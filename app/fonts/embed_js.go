//go:build js

package fonts

// Files is empty in the browser build: the eight bundled TTFs are not
// embedded there, and each family is fetched on first use from its own
// origin under the name returned by AssetPath.
var Files = map[string][]byte{}
