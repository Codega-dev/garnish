// Package expert nominates widget feature checklists and source URLs with
// the frontier mixture-of-experts model (Kimi K3, OpenAI-compatible), so a
// small triage model never has to recall standard features from scratch.
// Nominations are always verified: the returned URLs are pinned into a
// search.query call, and the clarify thread asks the user what to keep.
//
// **invariant:** every nomination consumes at most one metered K3 request,
// counted against Budget, and no caller can exceed MaxRequests per process.
package expert
