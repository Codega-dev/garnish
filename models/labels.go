// Package models contains code-generated table models for the project.
// Each struct's fields are owned by the designer (the UML diagram); other
// declarations and comments in these files are preserved across saves.
package models

import (
	"github.com/ricochet2200/glimmer/core"
)

// Labels is the generated table model. Edit fields via the UML diagram —
// the struct's field list is owned by the designer and is overwritten on
// every save. Methods, additional types, and other code in this file are
// preserved across designer saves.
type Labels struct {
}

// LabelsChange is the payload for Labels update events. Designer-owned.
type LabelsChange struct {
	Before *Labels
	After  *Labels
}

// Lifecycle publishers for Labels — fire from the runtime CRUD layer.
// Designer-owned. Subscribers are registered in init() below; handlers
// are user-written and preserved across designer saves.
var (
	LabelsInserted core.Publisher[*Labels]
	LabelsUpdated  core.Publisher[LabelsChange]
	LabelsDeleted  core.Publisher[*Labels]
)
