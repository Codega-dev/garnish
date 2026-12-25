// Package gqlrelay is the collab.Relay over omni's ephemeral pub/sub. It sits
// apart from package collab because its subscription pump lives in
// app/server/gqlsource, which brings in the document model and the widget
// catalog; a host with its own relay must not pull those in.
//
// **invariant:** a delivery addressed to another channel never reaches the
// session.
package gqlrelay
