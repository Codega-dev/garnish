//go:build !js

package wikipage

import (
	"strings"

	"example.com/omni/platform"
)

// preferredLanguages is the one of the environment ("de_AT.UTF-8" is "de_AT").
func preferredLanguages() string {
	at, _, _ := strings.Cut(platform.MessagesLocale(), ".")
	return at
}
