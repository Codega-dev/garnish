# garnish / pages / new-page

The New Page dialog (`pages/new_page_dialog.go`) is the picker shown when
creating a `.glimmer.go` page: a grid of starting points (Blank, Blank
dialog, curated page templates) with a search box that ranks the registry,
plus a Generate flow that files the description as a Task.

<!-- Repo-side source for the server page garnish/pages/new-page.md.
     Edit HERE and push with kbupload (root docs/kb/pages, dest prefix
     "garnish/pages"); the server copy is replaced wholesale on upload. -->

## Every model call is server-side

The dialog never dials a model. Both of its model turns go through mci
handlers over omni's plugin reverse-RPC transport:

- **Clarify thread** → `mci.clarify` with
  `{history: [{role, content}], system, task}`, answered as `{text}`.
  The first turn carries the expert's feature list when one is available;
  later turns refine on the thread alone.
- **Feature nomination** → `mci.nominate` with `{brief}`, verified
  against pinned search sources before the list is shown.

With no data server configured there is no nomination and no clarify
turn — the dialog says to set the data server in Settings rather than
falling back to any local path. There is no local agent loop, no stdio
tool child, and no model endpoint, model name, or API key anywhere in
the desktop settings: `appsettings` keeps only connection config (server
URL, tokens, schema path) plus the `ExpertAskFirst` spend-guard toggle,
which decides whether the first clarify turn fetches suggestions or
merely offers them.

## What each control does

- **Cards + search** — local ranking over the page-template registry
  (`pagetemplates`); semantic ranking when an embedder is set.
- **Create / Create + connect data** — hands a `NewPageChoice` back to
  the host, which owns creating and opening. Nothing is written here.
- **Generate with AI** — files the brief (plus the picked template, if
  any) as a generation Task through `taskintake`; the result returns
  through `pendingUI` so `OnGenerate` fires on the UI goroutine.
- **Use thread as brief** — distills the clarify thread into the search
  box (one more `mci.clarify` turn) and re-ranks the cards on it.

Footer emphasis: Create is the Filled primary, Create + connect data is the
Outlined alternative, and Generate with AI and Use thread as brief are Text.
