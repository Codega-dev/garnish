# garnish / pages / saved-filters

Every bound table — a page queue and a table block alike — carries a
**saved-filter picker**: named filters for that table, following the
person across machines. The person opens the bookmark control, applies a
filter, saves the live query under a name, and picks which of their
filters is the default the table opens with.

<!-- Repo-side source for the server page garnish/pages/saved-filters.md.
     Edit HERE and push with kbupload (root docs/kb/pages, dest prefix
     "garnish/pages"); the server copy is replaced wholesale on upload. -->

## Where the store is installed

The generated `bindData` installs one store per `Tree` target, skipped
in the designer canvas (`InDesigner`); a table block installs one for
its omni table the same way. `app/savedfilters` owns the store; no page
writes its own.

The scope key is the table's address: `pages.<Page>/<treeID>` for a page
table (e.g. `pages.Tickets/Tree1`), `omniblocks/<table>` for a table
block. Two blocks over the same table share one filter set — the filters
name that table's columns, so they apply wherever those columns render.

## What the picker shows

- **Private** — no audience ("Only me"): only its author sees it.
- **Shared** — the group's name and the author's name beside the filter.
  Anyone who sees it may apply and copy it.
- **Read-only** — a shared filter the viewer did not write and does not
  curate: it applies, but rename, re-share and delete refuse. The
  viewer's own filters are never read-only, and neither is a shared
  filter when the viewer curates its group.

The default is per person per table: it may point at someone else's
shared filter, and a pointer to a filter that is gone (or no longer
visible) simply means "no default".

## Omni decides

The store reflects what omni says and enforces none of it. Visibility,
who may change a shared filter, and the audiences the picker offers all
come from the server in one round trip; a filter the server hides is
never listed, and a write the server refuses arrives as the server's
own message.

A **curator** of a group may change and delete other people's filters
shared with it. Curatorship is a grant, not a table row: `write` on the
pseudo-resource `sharedfilters` at the group's path (held there, above
it, or in root). Omni's guide
(`omni://docs/saved-tree-filters`, `../omni/docs/kb/saved-tree-filters.md`)
names the exact mutation and who else needs which table grants before a
role's members see the picker at all.

## Tests

`app/savedfilters/savedfilters_test.go` drives the store against a fake
endpoint holding owners, groups, access and default pointers: the
sharing map, the one-request list, audiences, the default pointer, the
best-effort author lookup, saves that share and unshare, pointer moves,
and every failure that must not publish.
`pages/saved_filters_wiring_test.go` opens the Tickets page against a
private plus a shared filter with the shared one as the default, and
reads the result off the page: both listed, the shared one active and
read-only, the picker's button showing its name.
