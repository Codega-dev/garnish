//go:build shots

package main

import (
	"os"

	"example.com/garnish/app/designtokens"
)

// emitTokensJSON writes the Design System artifact's tokens.json. The emitter
// lives in app/designtokens so mci's design rounds can generate the same file
// in-process every round instead of reading a copy someone must remember to
// regenerate.
func emitTokensJSON(path string) error {
	raw, err := designtokens.JSON("garnish/cmd/design-bundle -tokens-json")
	if err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o644)
}
