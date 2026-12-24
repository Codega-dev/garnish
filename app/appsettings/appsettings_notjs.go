//go:build !js

package appsettings

const inBrowser = false

func browserStore() KVStore { return nil }

func pageOrigin() string { return "" }
