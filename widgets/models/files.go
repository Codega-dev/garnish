// Package models contains code-generated table models for the project.
// Each struct's fields are owned by the designer (the UML diagram); other
// declarations and comments in these files are preserved across saves.
package models

import (
	"github.com/ricochet2200/glimmer/core"
)

// Files is the generated table model. Edit fields via the UML diagram —
// the struct's field list is owned by the designer and is overwritten on
// every save. Methods, additional types, and other code in this file are
// preserved across designer saves.
type Files struct {
}

// FilesChange is the payload for Files update events. Designer-owned.
type FilesChange struct {
	Before *Files
	After  *Files
}

// Lifecycle publishers for Files — fire from the runtime CRUD layer.
// Designer-owned. Subscribers are registered in init() below; handlers
// are user-written and preserved across designer saves.
var (
	FilesInserted core.Publisher[*Files]
	FilesUpdated  core.Publisher[FilesChange]
	FilesDeleted  core.Publisher[*Files]
)
