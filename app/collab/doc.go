// Package collab syncs open file editors across garnish instances over
// omni's ephemeral pub/sub: each open document gets a Session bound to a
// `doc.<path>` channel, or to the one its host names, with the version of the
// protocol behind it (ChannelName). Local ops publish through the relay; remote ops
// arrive on the subscription and apply into the editor's MergeOpLog on the
// UI thread (via Editor.PostRemote — the doc is never touched
// off-thread), all that has come in since the last frame at once.
//
// # Who sends what to whom
//
// Nobody is in charge and nothing is asked of the relay but that it passes messages
// on. A session says what it has: when it connects, when it saves, and every now and
// then (a hello). It sends the others what they lack, one of them at a time, and asks
// again for what it lacks itself. So a lost message, a dropped connection and a late
// comer are one case.
//
// Two sessions can only merge ops that count from the same document
// (editors.MergeOpLog.Origin). Somebody who opens the page after a save has the saved
// text for theirs, and takes over the document that was opened first, with the ops
// since (editors.Editor.AdoptSnapshot). What they had written goes into it as a merge of
// text (editors.Editor.ApplyIncoming), and out to everybody as ops of theirs.
//
// A save drops nothing. It tells the others which file and which ops it covers; each
// reads that file, waits until it has those ops, and only then counts it as saved.
//
// # Who is who
//
// A session is a person and a part of its own (`ann~k3f9`), since the merge engine
// takes ops with one author for one writer. The person is what the server stamps on
// each message and what comments, suggestions and Peers show.
//
// The relay stays dumb by construction: it fans opaque payloads, stamps
// actorUserID from the verified identity, and persists nothing. A session drops what
// is not from the person who sent it, compares the author of each op somebody sends as
// their own with that, and drops ops the merge engine finds malformed. What
// is handed on, ops of others and whole documents, is taken on the word of who
// hands it on: anybody who may edit the page. File saves remain the durability story.
//
// **invariant:** all MergeOpLog and Editor mutation runs on the UI thread
// (pump callbacks only decode and enqueue); a Session never publishes as its own an
// op it did not observe through its own log's OnRemote fan-out. The session
// stays live while the subscription is up and stands down only after the
// transport reports a drop that is not repaired within the window.
//
// **invariant:** a session is live only once the server has accepted its
// subscription. A channel the server refuses, for reading or for publishing, is
// given up for good: the session asks and publishes no more and the editor is
// edited alone.
//
// **invariant:** the saved baseline moves only by a local save or by one the saved
// file proves (the message's SHA-256 of the saved bytes matches the bytes the
// host reads back), and not before this document holds all that the save covers.
package collab
