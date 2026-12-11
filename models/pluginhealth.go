// Package models contains code-generated table models for the project.
// Each struct's fields are owned by the designer (the UML diagram); other
// declarations and comments in these files are preserved across saves.
package models

import (
	"github.com/ricochet2200/glimmer/core"
)

// PluginHealth is the generated table model. Edit fields via the UML diagram —
// the struct's field list is owned by the designer and is overwritten on
// every save. Methods, additional types, and other code in this file are
// preserved across designer saves.
type PluginHealth struct {
}

// PluginHealthChange is the payload for PluginHealth update events. Designer-owned.
type PluginHealthChange struct {
	Before *PluginHealth
	After  *PluginHealth
}

// Lifecycle publishers for PluginHealth — fire from the runtime CRUD layer.
// Designer-owned. Subscribers are registered in init() below; handlers
// are user-written and preserved across designer saves.
var (
	PluginHealthInserted core.Publisher[*PluginHealth]
	PluginHealthUpdated  core.Publisher[PluginHealthChange]
	PluginHealthDeleted  core.Publisher[*PluginHealth]
)
