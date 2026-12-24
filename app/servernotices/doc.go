// Package servernotices loads a signed-in person's Notifications rows from
// omni and keeps them current. It holds no widgets: callers turn the rows
// into toasts or other surfaces.
//
// omni's Notifications table is personal — a query returns only the caller's
// own rows, and the caller may update readAt and dismissedAt on them. This
// package never imports a widget package.
//
// **invariant:** this package imports no widget package and only reads,
// marks read or dismisses rows that belong to the signed-in person.
package servernotices
