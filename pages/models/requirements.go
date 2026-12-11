// Package models contains code-generated table models for the project.
// Each struct's fields are owned by the designer (the UML diagram); other
// declarations and comments in these files are preserved across saves.
package models

import (
	"github.com/ricochet2200/glimmer/core"
)

// Requirements is the generated table model. Edit fields via the UML diagram —
// the struct's field list is owned by the designer and is overwritten on
// every save. Methods, additional types, and other code in this file are
// preserved across designer saves.
type Requirements struct {
}

// RequirementsChange is the payload for Requirements update events. Designer-owned.
type RequirementsChange struct {
	Before *Requirements
	After  *Requirements
}

// Lifecycle publishers for Requirements — fire from the runtime CRUD layer.
// Designer-owned. Subscribers are registered in init() below; handlers
// are user-written and preserved across designer saves.
var (
	RequirementsInserted core.Publisher[*Requirements]
	RequirementsUpdated  core.Publisher[RequirementsChange]
	RequirementsDeleted  core.Publisher[*Requirements]
)
