//go:build js

package wikipage

import (
	"strings"
	"syscall/js"
)

// preferredLanguages are the browser's, best first.
func preferredLanguages() string {
	list := js.Global().Get("navigator").Get("languages")
	if list.Type() != js.TypeObject {
		return ""
	}
	out := make([]string, list.Length())
	for i := range out {
		out[i] = list.Index(i).String()
	}
	return strings.Join(out, ",")
}
