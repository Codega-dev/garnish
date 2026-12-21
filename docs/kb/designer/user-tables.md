# garnish / designer / user-tables

A server-bound Table in the designer can grow its own schema: add a column,
rename one, delete one from the server, or create a server table — without
opening the UML page. People start mini databases in spreadsheets because
adding a column is one click; omni's schema is data and hot-reloads, so the
Table header offers the same one click where the author is already looking
at their data.

<!-- Repo-side source for the server page garnish/designer/user-tables.md.
     Edit HERE and push with kbupload. -->

## Where the actions appear

The three column actions appear only when the Table's Dataset is a server
table whose block lives in a fragment the caller may alter (`GET
/schema/fragments`, `canAlter`). On a core or plugin table, or with no data
token, nothing is shown: no dead controls.

- **Add column** — the header **+** slot opens the column form: name (free
  text; the identifier previews live beside the GraphQL field it will
  become), type (`text`, `int`, `decimal`, `bool`, `timestamptz`, `uuid`,
  plus `enum` with a values list and `reference` with a table picker limited
  to same-fragment and core tables), required (off by default; on requires a
  default), default. Add patches the fragment and appends the binding and
  the widget column in one undoable commit.
- **Rename** — double-click the header title to edit it in place; commit on
  blur. A title that normalises onto the current identifier only relabels
  the header (no schema op per keystroke or per case tweak). A new name
  patches the fragment with a column-rename directive, so the plan previews
  one `rename column` step, no drop, and rows keep their values.
- **Delete from server…** — the header menu item beside **Hide column**.
  **Hide column** touches binding and widget only (the existing behaviour —
  the server never hears about it). **Delete from server…** drops the field
  line, always confirms with the planned steps like the UML page does, and
  removes the binding and the column on apply.
- **New server table** — the Source step of Configure data gains the action
  when any fragment is alterable. The form takes the table name only; the
  scaffold is fixed (`id uuid pk default(gen_random_uuid())`, `group_id
  uuid ->Groups.id filter`, `@scoped`, `@timestamps`). Create patches the
  first alterable fragment and reseeds the Source step's table picker, so
  the new table binds without restarting garnish.

## Table, not spreadsheet

Every column is typed, the row has a key, and the Table remains a view over
a paged source. Runtime (built-app) schema edits are out of scope, as are
table rename, moving a column between tables, and the UML page's own
patching (it keeps its model re-emit path).

## What is not undoable

The schema half of an edit is not undoable; the widget half is, through the
existing commit. The confirm dialog for destructive steps says so. The plan
preview is the same one the UML page shows: a clean migration applies
immediately, a destructive one lists its data-dropping steps and applies
only on confirm, and a no-op still wires the widget side so the Table
catches up with what the server already serves.

## While the server answers

An edit never holds the window: the fetch, patch and plan, the apply, and
the schema refetch after it all run off the UI goroutine, and the outcome
comes back on the next frame. A toast on the table's topic
(`schema:<Table>`) says what is running — "Checking schema changes…", then
"Applying…" — and stays up (`notify.Progress`) until the outcome replaces
it; while the destructive confirm asks, it is taken down. One edit per table
runs at a time: a second edit of the same table, or opening its add-column
form, is refused with a note until the first ends. If the page the edit was
made on is no longer the open page when the server answers, the schema
change stands but the Table is not updated, and the outcome says so.

A column renamed or deleted elsewhere (UML page, another designer) is
caught when the page opens: each binding is checked against the live
schema, a missing field marks the column in the wizard's Columns step, and
the step offers to drop it (untick) or re-point it (the canvas column
kebab) — while an unreachable schema never marks and never strips.
