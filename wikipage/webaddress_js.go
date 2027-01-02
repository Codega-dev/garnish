//go:build js

package wikipage

import "syscall/js"

// webAddress is the address of the application without what follows "#".
var webAddress = func() string {
	at := js.Global().Get("location")
	return at.Get("origin").String() + at.Get("pathname").String() + at.Get("search").String()
}
