// Package adjudication talks to mci's review.* plugin handlers: the human
// adjudication queue behind the Review page (keep / relabel / drop over
// review training rows). It owns no verdict logic — the server decides what
// is reviewable and records decisions; this package carries typed calls
// over the reverse-RPC shim, mirroring pages/assistant_search.go.
//
// **invariant:** decisions are fire-and-record — Decide posts one decision
// and returns what the server stored; retries and dedup belong to the
// server's append-only log, never to a client-side queue.
package adjudication
