# garnish ecosystem primer

Read this first in any new session. It orients people and models in the
four-repo closed world and says where each question is answered.

## The pieces

- **glimmer** (`../glimmer`) — Go retained-mode UI toolkit on Ebiten.
  Owns the widget catalog, theme tokens, layouts, and the conformance
  suite. Holds no consumer concepts. Conventions: `CLAUDE.md` at its
  root (invariants, doc.go, testing, no raw colors, Space multiples).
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
| How do I run the stack? | Each repo `README.md`; operator values via garnish plugins-page config form |

If the answer is not here, search the KBs via omni's `search_find`
before asking a person. File gaps as tickets; do not guess.

## Where the kb goes when uploaded

`cmd/kbupload` (`kbupload <sourceDir> [destPrefix]`, default dest `/`)
mirrors a source tree into the wiki Files store; the server copy is
replaced wholesale on upload. The mapping, stated once here:

| repo | source dir | server root |
|---|---|---|
| garnish | `docs/kb/pages` | `garnish/pages` |
| garnish | `docs/kb/designer` | `garnish/designer` |
| mci | `docs/kb` | `/` (wiki root, beside scaffolded plugin pages: `go run ../garnish/cmd/kbupload ../mci/docs/kb /`) |
| omni | `docs/kb` | `/omni` (per the `cmd/kbupload` example: `.../omni/docs/kb /omni`) |
| glimmer | `docs/kb` | wiki server (prefix not pinned in code; tool default `/`) |

Edit the repo-side markdown and push with `kbupload`; never edit the
server copy directly. The per-page `<!-- Repo-side source ... -->`
comments repeat this mapping per file with its server path.
