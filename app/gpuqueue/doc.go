// Package gpuqueue talks to mci's gpu.* plugin handlers: the shared GPU
// backlog behind the GPU Queue page and the Review page's GPU Queue tab
// (per-card running rows, the ordered queued backlog, up/down/to-back/remove
// over it, retarget to another card, and the placement rules that say which
// job kinds and skills a card accepts). It owns no scheduling logic — the
// server decides drain order, judges fit and records moves; this package
// carries typed calls over the reverse-RPC shim, mirroring app/adjudication.
//
// **invariant:** moves are fire-and-record — Move posts one move and returns
// the server's refreshed view; retries and dedup belong to the server's
// queue lock, never to a client-side reorder.
package gpuqueue
