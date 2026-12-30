//go:build js

package servedpage

import "syscall/js"

// zone is the name of the person's time zone as the browser has it, such as
// "Europe/Paris", and "" when it does not say.
func zone() string {
	intl := js.Global().Get("Intl")
	if !intl.Truthy() {
		return ""
	}
	name := intl.Call("DateTimeFormat").Call("resolvedOptions").Get("timeZone")
	if name.Type() != js.TypeString {
		return ""
	}
	return name.String()
}
