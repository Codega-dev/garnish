//go:build !js

package serverproject

// OnPage never calls anything on native builds, where there is no page.
func OnPage(visible func(bool), focused func()) {}
