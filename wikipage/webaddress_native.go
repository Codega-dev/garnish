//go:build !js

package wikipage

// webAddress is "": a program that is no web page has no address to give away.
var webAddress = func() string { return "" }
