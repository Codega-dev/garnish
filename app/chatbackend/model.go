package chatbackend

import "cmp"

// DefaultModel is the model a chat under a profile asks for when the question names
// none: the profile's tier, or with no tier "default", omni's name for the server's own
// choice. A question that names a model is sent with that one.
func DefaultModel(tier string) string { return cmp.Or(tier, "default") }
