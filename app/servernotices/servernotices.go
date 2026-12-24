package servernotices

import (
	"context"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/app/server/gqlsource"
)

// Notice is one Notifications row projected to the fields a surface needs.
type Notice struct {
	ID          string
	Title       string
	Body        string
	Severity    string
	Icon        string
	ActionLabel string
	ActionURL   string
	ReadAt      string
	DismissedAt string
}

// NewSource builds a gqlsource.Source over the caller's Notifications table,
// newest first, excluding dismissed rows. Returns nil when no server is
// configured, so callers can treat a nil source as "nothing to show".
func NewSource() *gqlsource.Source {
	cfg := appsettings.Load()
	if cfg.ServerURL == "" || cfg.DataToken() == "" {
		return nil
	}
	src := gqlsource.New(gqlsource.Config{
		Endpoint: cfg.ServerURL,
		APIKey:   cfg.DataToken(),
		Query:    "notifications",
		Fields: gqlsource.FieldsFromNames([]string{
			"id", "title", "body", "severity", "icon",
			"actionLabel", "actionUrl", "readAt", "dismissedAt", "createdAt",
		}),
		Filter: map[string]any{
			"dismissedAt": map[string]any{"_is_null": true},
		},
		OrderBy: []gqlsource.OrderClause{
			{Field: "createdAt", Direction: "DESC"},
		},
		PageSize: 20,
	})
	return src
}

// Configured reports whether src will talk to a server.
func Configured(src *gqlsource.Source) bool { return src != nil }

// FromRecord projects a gqlsource row record into a Notice.
func FromRecord(rec map[string]any) Notice {
	n := Notice{}
	if rec == nil {
		return n
	}
	n.ID = toString(rec["id"])
	n.Title = toString(rec["title"])
	n.Body = toString(rec["body"])
	n.Severity = toString(rec["severity"])
	n.Icon = toString(rec["icon"])
	n.ActionLabel = toString(rec["actionLabel"])
	n.ActionURL = toString(rec["actionUrl"])
	n.ReadAt = toString(rec["readAt"])
	n.DismissedAt = toString(rec["dismissedAt"])
	return n
}

// IsOpen reports whether a notice is still open: dismissedAt empty, and for
// info/success readAt empty too; warning/error stay open until dismissed.
func IsOpen(n Notice) bool {
	if n.DismissedAt != "" {
		return false
	}
	if n.Severity == "info" || n.Severity == "success" {
		return n.ReadAt == ""
	}
	return true
}

// Dismiss sets dismissedAt on the row.
func Dismiss(ctx context.Context, src *gqlsource.Source, id string) error {
	if src == nil || id == "" {
		return nil
	}
	return src.Update(ctx, id, map[string]any{
		"dismissedAt": time.Now().UTC().Format(time.RFC3339),
	})
}

// MarkRead sets readAt on the row.
func MarkRead(ctx context.Context, src *gqlsource.Source, id string) error {
	if src == nil || id == "" {
		return nil
	}
	return src.Update(ctx, id, map[string]any{
		"readAt": time.Now().UTC().Format(time.RFC3339),
	})
}

// Keep gql import used? It may be unused. Use alias.
var _ = gql.New

func toString(v any) string {
	if v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return t
	case bool:
		if t {
			return "true"
		}
		return "false"
	default:
		return ""
	}
}
