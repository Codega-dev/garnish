// Package models contains code-generated table models for the project.
// Each struct's fields are owned by the designer (the UML diagram); other
// declarations and comments in these files are preserved across saves.
package models

import (
	"github.com/ricochet2200/glimmer/core"
)

// TicketAttachments is the generated table model. Edit fields via the UML diagram —
// the struct's field list is owned by the designer and is overwritten on
// every save. Methods, additional types, and other code in this file are
// preserved across designer saves.
type TicketAttachments struct {
}

// TicketAttachmentsChange is the payload for TicketAttachments update events. Designer-owned.
type TicketAttachmentsChange struct {
	Before *TicketAttachments
	After  *TicketAttachments
}

// Lifecycle publishers for TicketAttachments — fire from the runtime CRUD layer.
// Designer-owned. Subscribers are registered in init() below; handlers
// are user-written and preserved across designer saves.
var (
	TicketAttachmentsInserted core.Publisher[*TicketAttachments]
	TicketAttachmentsUpdated  core.Publisher[TicketAttachmentsChange]
	TicketAttachmentsDeleted  core.Publisher[*TicketAttachments]
)
