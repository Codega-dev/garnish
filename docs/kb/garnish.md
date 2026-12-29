# garnish ecosystem primer

Read this first in any new session. It orients people and models in the
four-repo closed world and says where each question is answered.

## The pieces

- **glimmer** (`../glimmer`) — Go retained-mode UI toolkit on Ebiten.
  Owns the widget catalog, theme tokens, layouts, and the conformance
  suite. Holds no consumer concepts. Conventions and rules: `docs/kb` in that repo (its `CLAUDE.md`
  is only a map to them).
- **garnish** (this repo) — WYSIWYG designer that consumes glimmer.
  Canvas + palette + inspector + exporter; `.glimmer.go` files are
  designed files (Build + Wires + Data). BSD-3. Start at
  `README.md`, then `docs/kb/index.md` for designer surfaces.
- **omni** (`../omni`) — the server: ticket store, GraphQL, auth,
  schema, and extension points. A **plugin** is a resident process
  with a plugin identity that registers reverse-RPC handlers, event
  subscriptions, and ephemeral publish (see `PLUGINS.md`). Plugins
  ship binary + vocabulary (`.dsl` proposal) + identity + packaging.
  Server KB: `docs/kb/index.md`.
- **mci** (`../mci`) — the complete-intelligence resident plugin:
  exclusive writer of requirement trees, bug/task worker, GPU
  scheduler, and the self-improvement loop. Contract:
  `docs/kb/index.md` and `../mci/docs/kb/plugins/mci/mci.md` (four loops,
  one shape: source finds work, worker does it under a gate, ledger
  records, miner files tickets).

## Who every write is attributed to

One rule, one lookup: **the signed-in viewer.** `app/viewer.ID` runs
`{ viewer { id } }` through the caller's own executor and is the only way
garnish picks an identity. A null viewer (signed out) or an empty id is an
error the caller surfaces — never a substitute, and never a guess.

Everything that names a person goes through it: a filed bug or task's
owner (`app/bugintake`, `app/taskintake`), the runs feed's "mine", a
page-design annotation's author (`cards/page_design_annotate.go`), the
ticket thread's posted-comment author (`cards/ticket_discussion.go`) and
the `Mine` flag on every row of it (`app/discussion/ticketsource`), the top bar's
avatar name (`pages/top_bar.go`), and the author id every live-collab
session publishes under (`app/collab`).

**The retired rule was "the first HUMAN user on the server."** Each site
used to run `{ users { id kind } }` and take the first human — a
development-server stand-in from when the server held one person. On a
real server it is wrong for everyone but that first person: the comment a
person writes is signed by somebody else, their bug or task names
somebody else as reporter, the runs feed shows somebody else's runs as
"mine", and in collaboration every client published under the same author
id, so the receiving side's author check (the server stamps the real
actor) dropped everyone else's ops and collaboration silently did nothing
for them. No site may fall back to another user's id: a query that names
`users` for attribution is a regression, and `users` stays for display
only — names and initials.

Nothing caches an id across a sign-in change: each site resolves per call,
or keys its cache on the stored API key (`app/appsettings.Settings`), so
re-signing in as a different person never leaves a stale author behind.

## Harnesses must favor mci tools

Direct `read`/`glob`/`grep` of `glimmer/**` and `garnish/**` is
denied by opencode permission policy. Do not work around it with
shell (`Get-Content`, `cat`, etc.). Use omni's `/mcp` search and the resident `mci_*` tools (mci serves no
search tool; search comes from omni's `/mcp`):

1. START: `search_find` (1–2 queries, k=6) before reading
   files or planning; follow with `search_read` / `search_symbols`
   when an excerpt is not enough, and `mci_context_get` for a
   context page by path.
2. END: after any Go edit, `mci_design_validate` on the edited
   package dir until score is 1.0 / no findings.
3. NEVER shell out for `go test` / `vet` / `build` / `gofmt` — the
   `mci_*` tools run these and distill the output.
4. Pass repo paths WSL-style (`../glimmer/…`, `../garnish/…`).

The `mci` MCP server (`mci mcp` / `POST /mcp`) is how a run reads
the ticket store and requirement trees.

## Where questions are answered

| Question | Answer lives at |
|---|---|
| What does this widget offer / which import provides X? | `mci symcheck` (`-methods`, `-vocab`), then glimmer catalog |
| How do I author a `.glimmer.go` file? | `../mci/docs/kb/plugins/mci/glimmer.md` + `glimmer-naming.md`, enforced by `symcheck --glimmer` |
| How does the designer bind rows/charts/boards? | `docs/kb/pages/configure-data.md` (+ `configure-chart/board/graph/uml`) |
| What is a plugin / how do I ship one? | `../omni/PLUGINS.md`, `../omni/docs/kb/plugins.md` |
| What is mci's contract / loops / gates? | `../mci/docs/kb/index.md`, `../mci/docs/kb/plugins/mci/mci.md` + sub-pages |
| What are the durable requirements? | Ticket store requirement trees, not prose; pages carry component paths |
| What is a User Story, a requirement, an invariant, and what proves each? | `../glimmer/docs/kb/context-files.md`, "User Stories, requirements and invariants" |
| How do I run the stack? | Each repo `README.md`; operator values via garnish plugins-page config form |

If the answer is not here, search the KBs via omni's `search_find`
before asking a person. File gaps as tickets; do not guess.

## Where the kb goes when uploaded

`cmd/kbupload` (`kbupload -root <sourceDir>` and `kbupload -root
<sourceDir> -list-stale`, i.e. `kbupload -root <sourceDir> [-list-stale]`)
uploads a source tree into the wiki Files store
and overwrites pages that already exist at the same destination. It does not
delete: a page removed or renamed locally stays on the server until removed
there. `kbupload -root <sourceDir> -list-stale` only prints server pages
under the repository's folder that have no local file, so a person can see
what would need removing; it changes nothing on the server. The wiki folder
is named after the repository: the last part of the module path in that
repository's go.mod, worked out by the tool and not given as an option. Two
repositories therefore never write the same wiki path. The mapping, stated
once here:

| repo | source dir | wiki folder |
|---|---|---|
| garnish | `docs/kb/pages` | `/garnish/pages` |
| garnish | `docs/kb/designer` | `/garnish/designer` |
| mci | `docs/kb` | `/mci` (e.g. `go run ../garnish/cmd/kbupload -root ../mci/docs/kb`) |
| glimmer | `docs/kb` | `/glimmer` |
| omni | `docs/kb` | the last part of omni's module path (`/omni` if that path ends in omni) |

Edit the repo-side markdown and push with `kbupload`; never edit the
server copy directly. The per-page `<!-- Repo-side source ... -->`
comments say 'push with kbupload'.
