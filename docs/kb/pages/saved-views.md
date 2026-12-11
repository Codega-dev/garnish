# garnish / pages / saved-views

The Views tab of the Data destination opens a **saved view**: a screen an
AI client wrote as text and stored in omni's `SavedViews` table. The person
opens Data, then Views, picks one, and sees it, with no designer chrome.

<!-- Repo-side source for the server page garnish/pages/saved-views.md.
     Edit HERE and push with kbupload (root docs/kb/pages, dest prefix
     "garnish/pages"); the server copy is replaced wholesale on upload. -->

## Shape

`SavedViewsPage` (`pages/saved_views.glimmer.go` + `saved_views.go`) is the
second tab of `DataBrowser`, beside Tables. A `Splitter` holds a `Tree` of
the group's saved views (title, name, updated) on the left and a
`cards.GlimmerView` on the right. An empty list shows one line saying how a
view gets here: an AI client publishes it with `mutate`,
`createSavedViews`. Omni's guide for writing one is `omni://docs/saved-views`.

## Loading

**Nothing loads until the tab first appears** (`OnAppear`). The list binds
`savedViews` through `gqlsource.NewFromDataset` with the columns `title`,
`name` and `updatedAt`. **The list never selects `source`**: a row's source
can be 256 KiB, and the list needs none of it. Selecting a row fetches that
one row's `source` (`savedViews(filter: {id: {eq: ...}}, limit: 1)`) off the
UI thread, parses it and mounts it. A slow fetch never overwrites a newer
selection. Without a token the page says to sign in and fetches nothing.

## The trust line

A saved view is written by anyone in a group and opened by others, so it
must not gain any power from being opened.

- **It runs with the viewer's token**, like every binding. Omni enforces
  permissions, so a view shows only what the viewer could already read.
- **It mounts under a controller holding only the bare `refresh` command**
  (`savedViewsController`). `views.Proxy`, which forwards dotted command ids
  to plugin handlers, is **never** merged: with it, a button labelled "Save"
  could invoke any handler as the viewer. Every other command id is a no-op.
- **It cannot change a row.** `GlimmerView` installs no `Mutator` and writes
  no record fields; the page installs none either. Lists are read-only.
- **It parses against a registry of the catalog plus project widgets**
  (`savedViewsReg`), **without** the staging slots
  `views.RegisterStagedHosts` adds (Evidence, BeforeAfter, LiveWidget).
  Those are for ticket hosts. An unknown constructor is a rejection with a
  reason.
- A doc can never execute: `views.DocFromGoSource` reads the file with
  `go/ast` and decodes its `Bindings` const as JSON.

A source that fails to fetch or parse mounts nothing and shows its reasons
through `GlimmerView.SetNotice`, so the author can fix it.

## Lists in a served file

`DocFromGoSource` reads `Datasets` from the `Bindings` const beside records,
wires, series and funnels, and `ValidateDoc` rejects a dataset with no
target, no table, no columns, or a target the tree does not contain.
`GlimmerView.bindDataset` renders them, read-only, on `Tree` targets.

## Tests

`pages/saved_views_test.go` covers load-on-first-appear and the absence of
`source` from the list query; selecting a row mounting its doc; a bad source
showing reasons; a staged host type being rejected; a dotted command running
nothing; and the mounted tree having no mutator. `TestEveryPageGoesIdle`
opens the Views tab with the rest of the shell.
`app/views/saved_view_example_test.go` parses
`app/views/testdata/saved_view_example.glimmer.go` with no reasons; omni's
guide quotes that file byte for byte as its worked example.
