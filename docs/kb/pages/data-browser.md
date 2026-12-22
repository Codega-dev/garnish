# garnish / pages / data-browser

The Data destination opens any table the caller can read, with no page
designed for it. A person who just made a table through an AI client
opens Data, picks it, and works in it like a spreadsheet.

<!-- Repo-side source for the server page garnish/pages/data-browser.md.
     Edit HERE and push with kbupload (root docs/kb/pages, dest prefix
     "garnish/pages"); the server copy is replaced wholesale on upload. -->

## Shape

`DataBrowser` (`pages/data_browser.glimmer.go`) is a rail tab, "Data",
whose body is a `TabView` with three tabs, **Tables**, **Views** (see
[saved-views](saved-views.md)) and **Groups**. The rail assigns icons by
index, so a tab inserted before the spacer and menu action moves both:
keep every `SetTabIconByName` index in `main_page.glimmer.go` correct.

`TableBrowser` (`pages/table_browser.glimmer.go` + `table_browser.go`) is
the Tables tab: a schema picker, a table picker, a refresh button, an
alert strip and a `Tree`.

## Groups and handles

**Groups** (`pages/groups.glimmer.go`) is the existing Groups page, mounted
as the third tab. Its tree has an editable **Handle** column bound to
`handle`: the namespace in every table name the group will own, which a group
needs before it can apply a schema fragment. The server owns the rules
(shape, reserved names, unique, fixed once a fragment exists) and the client
does not repeat them. Generated `bindData` discards the error of `Update`, so
`Groups.Wire` overrides it (`updateCell`): a refused write shows the server's
message in the alert strip and reloads the tree. See omni's
`../omni/docs/kb/user-tables.md`, "The group's handle".

## Loading

**Nothing loads until the page first appears** (`OnAppear`). Then
`schemaadmin.Fragments` lists the schemas, group fragments first, then
plugin, then core. Every fragment is offered. A table the caller may not
read shows the server's refusal in the alert strip; the client does not
guess a narrower list.

Choosing a schema runs `Describe` on its DSL and offers its tables.
Choosing a table:

- sets the columns in **declared order**, skipping hidden fields
  (`declaredColumns`; `bindableColumns` sorts by name and is unchanged);
- binds the tree through `gqlsource.NewFromDataset` with an
  `ops.TableQuery` of `lowerFirst(table)`, the usual API-key and
  auth-fail hooks, replacing the previous source, subscriptions and
  watch.

## Editing

A plain table is editable (`Tree.Editable`, insert and delete, through a
`gqlsource.Mutator` built for the chosen columns). File, series and
ticket blocks are **read-only**: their writes have their own rules, and
the alert strip says so in one line.

A column is writable when it is not the primary key, not a foreign key,
not hidden and not `group_id`, `owner_user_id`, `created_at` or
`updated_at`. An edit on any other column is refused locally with a
message and the rows reload, so the cell is never a dead control. The
text is coerced from the column's DSL type: `int`, `decimal`/`numeric`,
`bool`, and enum membership. A value that does not convert shows a
message and sends nothing. An empty cell on a nullable non-text column
is `null`.

**Every failed write shows the server's message in the alert strip and
reloads the source.** No write error is discarded (unlike generated
`bindData`, which drops the error of `Update`). A multi-group caller
inserting into a group-scoped table gets the server's message about
`group_id`; that is acceptable for now.

## Mutation names

`gqlsource.typeRoot` builds `create<T>` / `update<T>` / `delete<T>` and
`<T>CreateInput` from the list field. It capitalises a plain field
(`notes` → `Notes`) but returns a field containing an underscore
unchanged: omni names mutations after the table as written, and an
untrusted table is named `<handle>_<Table>` (`acme_Notes` →
`createacme_Notes`). Both `Source` and `ChainSource` go through it.

## Tests

`pages/table_browser_test.go` drives the page against a fake schema
client and a fake GraphQL server: first-appear loading, fragment order,
declared columns, rebinding, refusals, coercion, server errors, and the
read-only block kinds. `TestEveryPageGoesIdle` opens the Data tab with
the rest of the rail.
