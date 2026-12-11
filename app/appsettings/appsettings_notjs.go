//go:build !js

package appsettings

const inBrowser = false

func browserStore() kvStore { return nil }

func pageOrigin() string { return "" }
