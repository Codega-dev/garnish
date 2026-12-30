package servedpage

import (
	"encoding/json"
	"fmt"
)

// Core is the owner of the pages of the server itself.
const Core = "omni"

// Source asks owner for its page kind and answers the source, "" when it has none.
//
// **On error:** the owner did not answer, or the person may not ask it.
func Source(call Call, owner, kind string, done func(source string, err error)) {
	call(owner+".views.describe", map[string]any{}, func(raw json.RawMessage, err error) {
		var a struct {
			Views []struct{ Kind, Source string }
		}
		if err == nil {
			err = json.Unmarshal(raw, &a)
		}
		if err != nil {
			done("", fmt.Errorf("the pages of %s: %w", owner, err))
			return
		}
		for _, v := range a.Views {
			if v.Kind == kind {
				done(v.Source, nil)
				return
			}
		}
		done("", nil)
	})
}
