//go:build !js

package wikipage

import (
	"cmp"
	"os"
	"strings"
)

// preferredLanguages is the one of the environment ("de_AT.UTF-8" is "de_AT").
func preferredLanguages() string {
	at, _, _ := strings.Cut(cmp.Or(os.Getenv("LC_ALL"), os.Getenv("LC_MESSAGES"), os.Getenv("LANG")), ".")
	return at
}
