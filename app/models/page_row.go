package models

import (
	"fmt"
	"strings"
)

// PageRow is one sourced page-list row: a shell destination contributed
// by a query, a function, or a plugin describe answer — never hand-typed
// Go. It is the row shape behind a sourced shell page list, the same
// role table rows play for Trees and members play for ButtonGroups.
//
// Rows reconcile against the doc's page host by ID: present rows refresh
// title/icon, missing rows mount, and rows no answer carries become
// placeholders (user renames and order always win). An empty Title falls
// back to the ID at mount; an empty View mounts a placeholder until the
// owning plugin serves content. Empty Roles means every role.
type PageRow struct {
	// ID is the stable contribution id, e.g. "plugin:mci/bugs".
	ID string `json:"id"`
	// Title is the nav label.
	Title string `json:"title"`
	// Icon is the semantic icon name; "" means none.
	Icon string `json:"icon,omitempty"`
	// View names the served view backing the page content; "" mounts a
	// placeholder.
	View string `json:"view,omitempty"`
	// Plugin owns the content; "" is a host-defined row.
	Plugin string `json:"plugin,omitempty"`
	// Roles are the actor roles allowed to see the page; empty is all.
	Roles []string `json:"roles,omitempty"`
}

// ValidatePageRow checks one row, returning rejection reasons. A bad row
// drops while the rest of the answer mounts — the describe-envelope
// rule: per-entry reasons, never whole-answer rejection.
func ValidatePageRow(r PageRow) []string {
	var out []string
	if strings.TrimSpace(r.ID) == "" {
		out = append(out, "page row with no id")
	} else if strings.ContainsAny(r.ID, " \t\n?") {
		out = append(out, fmt.Sprintf("page row id %q carries whitespace or ? — use a stable contribution id", r.ID))
	}
	for _, role := range r.Roles {
		if strings.TrimSpace(role) == "" {
			out = append(out, fmt.Sprintf("page row %q lists a blank role", r.ID))
			break
		}
	}
	return out
}
