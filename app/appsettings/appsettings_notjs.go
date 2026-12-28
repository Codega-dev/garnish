//go:build !js

package appsettings

const inBrowser = false

func browserStore() KVStore { return nil }

func pageOrigin() string { return "" }

// ReloadPage does nothing on native builds, which have no page.
func ReloadPage(string) {}

// Goodbye is "" on native builds.
func Goodbye() string { return "" }
