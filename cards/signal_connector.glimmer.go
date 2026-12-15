// Edit this file visually:
//
//	GARNISH_OPEN=cards/signal_connector.glimmer.go go run ./cmd/garnish
package cards

import (
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (signalConnector *SignalConnector) Build() {
	signalConnector.SetLayout(layout.NewVerticalLayout(0))
	signalConnector.SetStretch(1, 1)
	signal_connector_body := core.NewBaseWidget("signal-connector-body")
	signal_connector_body.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitLoose)))
	signal_connector_body.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(theme.InsetUnitSm), Top: theme.Active().Tokens.Space(theme.InsetUnitSm), Right: theme.Active().Tokens.Space(theme.InsetUnitSm), Bottom: theme.Active().Tokens.Space(theme.InsetUnitSm)}})
	signal_connector_body.SetStretch(1, 1)
	Connections := inputs.NewPropertyGrid("Connections")
	Connections.SetStretch(1, 1)
	signal_connector_body.AddChild(Connections)
	signalConnector.AddChild(signal_connector_body)

	// Wires
	Connections.SubscribeEdited(func(v inputs.PropertyEdited) { signalConnector.OnConnectionsEdited(v) })
	Connections.SubscribeAction(func(v inputs.PropertyActionEvent) { signalConnector.OnConnectionsAction(v) })
	Connections.SubscribeActivated(func(v inputs.PropertyActivated) { signalConnector.OnConnectionsActivated(v) })

	// Data
	signalConnector.bindData()
}

// Data bindings — authored in the designer's Configure data wizard. Each Dataset binds a
// widget (its Target) to a query; the binding runtime reads these to wire it.
var SignalConnectorConnectionsDataset = models.Dataset{
	Name:       "connections",
	Target:     "Connections",
	SourceFunc: &models.FuncSource{Recv: "SignalConnector", Name: "ConnectionsSource"},
}

// bindData wires this page's datasets to their widgets — generated from
// the Configure data wizard; re-generated on every save.
func (signalConnector *SignalConnector) bindData() {
	Connections, _ := core.FindByID(signalConnector, "Connections").(*inputs.PropertyGrid)

	// Connections ← SignalConnectorConnectionsDataset
	Connections.SetSource(signalConnector.ConnectionsSource())
}
