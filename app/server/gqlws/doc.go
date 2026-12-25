// Package gqlws keeps GraphQL subscriptions open: graphql-transport-ws over a
// WebSocket, with the reconnect loop, the backoff and the liveness checks. The
// data sources in app/server/gqlsource and the co-editing relay in
// app/collab/gqlrelay share it. It knows no row, page or widget, so a package
// that only needs events does not link the document model behind gqlsource.
//
// The protocol runs over a wsTransport: the hand-rolled raw-socket client
// natively (wsConn in websocket.go) and the browser's WebSocket under GOOS=js
// (jsConn in websocket_js.go).
//
// **invariant:** the protocol, liveness and reconnect logic is build-neutral
// and tested natively.
// **invariant:** a subscription that cannot connect is logged once per
// failure streak.
package gqlws
