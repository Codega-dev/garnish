//go:build shots

package pages

import (
	appcatalog "example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
)

// ConfigureNotificationsShot builds the binding dialog on a notification
// feed the way the widget-shots harness needs it: a NotificationList with an
// authored field mapping and audience clauses, fed by a canned offline
// schema — no server, no designer. One shot covers all four steps (Source ·
// Filter · Bind · Actions).
func ConfigureNotificationsShot() core.Widget {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "NotificationList", ID: "feed", Props: map[string]interface{}{
		"TitleField": "title", "BodyField": "body", "SeverityField": "severity",
		"ScopeField": "scope", "VariantName": "Compact",
	}})
	doc.Datasets = []models.Dataset{{
		Name:    "feed",
		Target:  "feed",
		Op:      ops.TableQuery{Field: "Notifications"},
		Columns: []models.ColumnBinding{{Field: "title"}, {Field: "body"}, {Field: "severity"}, {Field: "scope"}},
		Filter: map[string]models.Ref{
			"scope":        models.RefConstant("group"),
			"dismissed_at": {Kind: models.RefKindConstant, Source: "true", Op: models.FilterOp("_is_null")},
		},
		Refresh: models.RefreshOnEvent("notificationsEvents"),
	}}

	ct := NewConfigureBinding()
	ct.SetTarget(TargetNotifications)
	ct.Configure("feed", bindingContext{
		doc:         func() *models.Document { return doc },
		tables:      func() []string { return []string{"Notifications"} },
		columnsFor:  func(table string) []string { return notificationShotColumns(table) },
		columnsMeta: notificationShotMeta,
		kind:        bindRows,
		commit:      func() {},
		// The Actions step's connector, provisioned the way the shell does
		// it: the notice signals in place of the row-action column list.
		rowBehavior: func(targetID string) *cards.SignalConnector {
			sc := cards.NewSignalConnector("configure-notice-behavior", appcatalog.New(), doc)
			sc.SetSignalFilter(actionSignalsFor(TargetNotifications))
			sc.SetSource(targetID, "NotificationList")
			return sc
		},
	})
	return ct
}

// notificationShotColumns is the canned Notifications table the feed shot
// binds against: the core-notifications columns the Bind step prefills by
// exact name.
func notificationShotColumns(table string) []string {
	if table != "Notifications" {
		return nil
	}
	var out []string
	for _, c := range notificationShotMeta(table) {
		out = append(out, c.Name)
	}
	return out
}

// notificationShotMeta is the canned schema the notification feed shot binds
// against: scope carries the audience vocabulary, the timestamps the
// hide/unread switches.
func notificationShotMeta(table string) []schemaColumn {
	if table != "Notifications" {
		return nil
	}
	return []schemaColumn{
		{Name: "title", Base: "text"},
		{Name: "body", Base: "text"},
		{Name: "severity", Base: "enum", EnumValues: []string{"info", "success", "warning", "error"}},
		{Name: "icon", Base: "text"},
		{Name: "created_at", Base: "timestamptz"},
		{Name: "read_at", Base: "timestamptz"},
		{Name: "dismissed_at", Base: "timestamptz"},
		{Name: "action_label", Base: "text"},
		{Name: "action_url", Base: "text"},
		{Name: "scope", Base: "enum", EnumValues: []string{"server", "group", "user"}},
	}
}
