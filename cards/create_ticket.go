package cards

import "github.com/ricochet2200/glimmer/core"

// CreateTicket is the root widget defined by create_ticket.glimmer.go. Build() (in that
// file) lays out the initial child tree; add any extra setup below.
type CreateTicket struct {
	*core.BaseWidget
}

// NewCreateTicket constructs a CreateTicket: seeds the base widget, runs Build() to install
// the designer-defined layout, then performs any further wiring.
func NewCreateTicket() *CreateTicket {
	createTicket := &CreateTicket{BaseWidget: core.NewBaseWidget("createTicket")}
	createTicket.Build()
	// ...further setup (window manager, behaviour wiring) goes here.
	return createTicket
}
