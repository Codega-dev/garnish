// Package gqlrelay is the collab.Relay over omni's ephemeral pub/sub, on the
// subscription pump of app/server/gqlws. It sits apart from package collab so a
// host with its own relay links no websocket client.
//
// **invariant:** a delivery addressed to another channel never reaches the
// session.
package gqlrelay
