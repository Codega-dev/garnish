// Package collab syncs open file editors across garnish instances over
// omni's ephemeral pub/sub: each open document gets a Session bound to a
// `doc.<path>` channel, or to the one its host names. Local ops publish through the relay; remote ops
// arrive on the subscription and apply into the editor's MergeOpLog on the
// UI thread (via Editor.PostRemote — the doc is never touched
// off-thread). Epoch announcements ride the same channel (epoch-on-save
// compaction); hellos carry (epoch, version vector) for catch-up; presence
// tracks live peers.
//
// The relay stays dumb by construction: it fans opaque payloads, stamps
// actorUserID from the verified identity, and persists nothing. Identity
// verification compares the op's author against the server-stamped actor;
// file saves remain the durability story.
//
// **invariant:** all MergeOpLog and Editor mutation runs on the UI thread
// (pump callbacks only decode and enqueue); a Session never publishes an
// op it did not observe through its own log's OnRemote fan-out, so each
// op enters the channel exactly once per authoring replica. The session
// stays live while the subscription is up and stands down only after the
// transport reports a drop that is not repaired within the window.
//
// **invariant:** a session is live only once the server has accepted its
// subscription. A channel the server refuses, for reading or for publishing, is
// given up for good: the session asks and publishes no more and the editor is
// edited alone.
//
// **invariant:** the merge log's history is dropped only by a local save or
// by an epoch the saved file proves (the message's SHA-256 of the saved bytes
// matches the bytes the host reads back); an unproven epoch announcement
// leaves epoch and history unchanged.
package collab
