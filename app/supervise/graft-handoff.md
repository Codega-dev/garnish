# Graft builds — handoff

## Situation

`go run ./cmd/garnish` supervises itself (`app/supervise`): it syncs the fix
queue, builds a child GUI, and runs it. There is one build source, and the
window you look at is always your checkout:

- **checkout** — your tree, uncommitted work included, no fixes.
- **graft** — your checkout with the queued fixes grafted on. Uncommitted
  work IS included; that is the whole point.

Which source wins lives in `prepare()` (`app/supervise/supervise.go`):
no live fixes → checkout; anything live → graft. The designer canvas parses
`.glimmer.go` from disk (your checkout, inherited cwd), so canvas and window
can never disagree about which tree they show.

This used to be three sources — checkout, worktree (committed code plus
cherry-picked fix commits, uncommitted work NEVER in the window), and overlay
— chosen per build by whether every queued fix carried file contents. One
commit-only fix dragged the whole build into a worktree, sessions flip-flopped
between showing uncommitted work and hiding it, and cherry-picks failed with
"does not apply on top of your current HEAD". The worktree transport
(`app/reviewtree`, now deleted) is gone: commit-only fixes are materialized
into content from local git objects (`app/fixgraft.Materialize`) and follow
the same path as content fixes.

## Incident evidence (2026-09-12, worktree era — kept: it is why this exists)

Symptoms: plugins page showed the old registrations tree despite the
worktree carrying the accordion rewrite; struct-file probes (a label, then
`println`s in `NewPlugins`) never appeared in the terminal or on screen.

Root cause: 22 queued fixes forced the worktree path, and the worktree
builds committed code only. Proof chain:

- `go version -m` on the built exe: current revision, `modified=true`,
  new strings present — the PARENT binary was fine.
- The WINDOW is the supervisor's child (`cycle` → `buildGUI` →
  `runGUI`), built from `p.Roots["garnish"]` = the worktree.
- Designer canvas showed the new design (disk parse) while the app ran the
  old behavior (worktree binary) — the telltale split.
- Earlier the same week, worktree prep was broken ("not a git repository"),
  the fallback built the dirty checkout, and the new UI appeared — then
  disappeared again once prep succeeded.

Related quirk, same area: the supervisor prints 16+ "skipped" lines and a
fix list to the terminal, which nobody reads once the window opens.

## Design notes (graft era)

- Whole-or-nothing per fix, no 3-way merge (`app/fixgraft` package doc):
  the thing approved must be the thing that lands. A fix whose base moved
  skips with the file named; the producer redrafts.
- `fixgraft.Materialize` needs the fix commit's objects locally (same
  requirement the worktree's shared object database had). Missing objects
  skip as "no commit recorded".
- Landing is always content (`fixgraft.Land`), materializing first when the
  ticket carries only a SHA — so kept fixes land the exact bytes that were
  built, closing the old patch-reapplication gap in `reviewtree.Land`.
- Instant previews (`app/fixshadow`) are unchanged mechanically: the before
  copy is the HEAD blob, siblings the working tree, and the compile gate
  still filters Frankensteins. In graft mode the siblings match the build
  by construction (the graft lives outside the tree), so the gate fires
  less often.
- Graft staging is per-process (`graft-<pid>` under `src/garnish-review/`),
  with best-effort pruning of day-old siblings — so parallel sessions stop
  interleaving each other's grafts. `fixshadow` still generates into the
  checkout (`internal/fixshadow/gen`); concurrent runs can race there, as
  before.
- Producer contract: fixes must carry `Files` going forward; SHA stays as
  provenance and as the materialization source for legacy entries.

## Verify

```powershell
go test ./app/supervise/ ./app/fixgraft/ ./app/fixshadow/
go test ./pages/ -run 'TestMainPage_BuildReportAlert|TestTicketPanel_KeepingApprovesTheTicketAndLandsTheCommit'
GARNISH_SUPERVISE_CHECK=1 go run ./cmd/garnish # sync+build only, no window
```

## Pitfalls (lived)

- Parallel sessions edit these files concurrently — re-verify file contents
  after any surprising failure, and prefer small sequential edits. Staged
  graft work with `git status` before every commit; never `git add -A`.
- A graft that touches your dirty files skips with the file named. That is
  the design (whole-or-nothing), not a bug: commit or revert the file, or
  wait for the redraft, and the fix grafts next cycle.
- Env transport: keep the report to a few lines (Windows env limits);
  terminal keeps the full skip list.
