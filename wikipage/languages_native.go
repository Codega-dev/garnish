//go:build !js

package wikipage

import (
	"cmp"
	"strings"

	"example.com/omni/platform"
)

// preferredLanguages is the one of the environment ("de_AT.UTF-8" is "de_AT").
func preferredLanguages() string {
	at, _, _ := strings.Cut(cmp.Or(envValue("LC_ALL"), envValue("LC_MESSAGES"), envValue("LANG")), ".")
	return at
}

func envValue(key string) string {
	for _, kv := range platform.Environ() {
		if v, ok := strings.CutPrefix(kv, key+"="); ok {
			return v
		}
	}
	return ""
}
