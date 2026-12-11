// Package models contains code-generated table models for the project.
// Each struct's fields are owned by the designer (the UML diagram); other
// declarations and comments in these files are preserved across saves.
package models

import (
	"github.com/ricochet2200/glimmer/core"
)

// SignupRules is the generated table model. Edit fields via the UML diagram —
// the struct's field list is owned by the designer and is overwritten on
// every save. Methods, additional types, and other code in this file are
// preserved across designer saves.
type SignupRules struct {
}

// SignupRulesChange is the payload for SignupRules update events. Designer-owned.
type SignupRulesChange struct {
	Before *SignupRules
	After  *SignupRules
}

// Lifecycle publishers for SignupRules — fire from the runtime CRUD layer.
// Designer-owned. Subscribers are registered in init() below; handlers
// are user-written and preserved across designer saves.
var (
	SignupRulesInserted core.Publisher[*SignupRules]
	SignupRulesUpdated  core.Publisher[SignupRulesChange]
	SignupRulesDeleted  core.Publisher[*SignupRules]
)
