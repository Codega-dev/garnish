package datasetio

import (
	"fmt"
	"strings"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	glimcat "github.com/ricochet2200/glimmer/catalog"
)

// bind_notifications is the notification feed's binding: one row per notice
// copy from the known Notifications table, rendered through the widget's
// field mapping (TitleField … — authored props on the target node, emitted
// in Build as Set<Field> calls) rather than a column list. The dataset is
// rows-shaped (a table query plus audience clauses); only the projection
// differs — the mapped columns, not the widget's columns (a NotificationList
// has no Columns to zip).

// IsNotificationsTarget reports whether ds is a notification-feed query: a
// rows-shaped dataset (a table query with no aggregate, series, board,
// graph, diagram, schema, levels, or function source) targeting a
// NotificationList.
func IsNotificationsTarget(ds models.Dataset, reg *catalog.Registry, nodeType func(string) string) bool {
	if ds.Aggregate != nil || ds.IsStatic() || ds.IsSeries() || ds.IsBoard() ||
		ds.IsGraph() || ds.IsUML() || ds.IsSchema() || len(ds.Levels) > 0 || ds.SourceFunc != nil {
		return false
	}
	e := reg.Get(nodeType(ds.Target))
	return e != nil && e.DataShape == glimcat.DataShapeNotifications
}

// emitNotificationsBinding renders one feed's binding block: the source
// projecting the mapped columns, SetSource onto the feed, and the filter
// binding pumped off the feed's own per-frame hook. Like a stamping
// container, the feed carries no column funnels, mutators, or OnReload
// affordance — the mapping is static props, and rows are read-only copies.
func emitNotificationsBinding(ds models.Dataset, srcVar, bindingVar, targetVar, dsVar, manual, filters, appear, watch string) (string, error) {
	var b strings.Builder
	fmt.Fprintf(&b, "\t%s := gqlsource.NewFromDataset(cfg.ServerURL, cfg.DataToken(), %s, gqlsource.FieldsFromNames(%s.Fields()))\n",
		srcVar, dsVar, dsVar)
	fmt.Fprintf(&b, "\t%s.SetAPIKeyFn(func() string { return appsettings.Load().DataToken() })\n", srcVar)
	fmt.Fprintf(&b, "\t%s.SetAuthFailFn(authstate.Fail)\n", srcVar)
	fmt.Fprintf(&b, "\t%s.SetSource(%s)\n", targetVar, srcVar)
	fmt.Fprintf(&b, "\t%s := databinding.Bind(databinding.Config{Source: %s, %sFilters: %s})\n",
		bindingVar, srcVar, manual, filters)
	// The feed pumps off its own per-frame hook (the BaseWidget OnUpdate a
	// NotificationList carries), the way a stamping container pumps off its
	// container's.
	fmt.Fprintf(&b, "\t%s.OnUpdate = %s.Poll\n", targetVar, bindingVar)
	b.WriteString(appear)
	b.WriteString(watch)
	return b.String(), nil
}
