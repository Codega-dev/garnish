# page-render

`cmd/page-render` renders a page to a PNG.

## How to run

```
page-render [-o path] [-w px] [-h px] [-dark] [-layout path] [-samples file]
```

Flags (from source): `-o`, `-w`, `-h`, `-dark`, `-layout`, `-samples`.

## Sample rows

Without `-samples`, every Tree, Table and List is filled with placeholder
rows ("Person 1", "Role 1", …) by `core.PreviewTree`. With `-samples
<file>`, the named Trees instead show the rows the caller supplies, so a
picture of a screen whose point is its data shows that data.

The file is a JSON object: each key is a widget id, each value an array of
rows, each row an array of strings, one per column, in column order:

```
{"people-tree": [["Sam Iyer", "Editor", "Entra sync"], ["Lee Park", "Viewer", "Request 412"]]}
```

After the tree is materialized and before `PreviewTree` runs, each named
`*inputs.Tree` gets a `SliceSource[inputs.Row]` holding those rows: one
`Row` per given row, its `Label` the first string, its `Texts` the strings,
its `Cells` one `inputs.NewLabel` per string. A row with fewer strings than
the Tree has columns is padded with empty strings. The filled Trees already
hold a source, so `PreviewTree` leaves them alone.

The render exits non-zero, with one line and no picture written, when:

- the file is not that JSON shape — `samples: <why>` (unreadable file,
  invalid JSON, a non-object top level, a non-array row, or a non-string
  cell);
- an id names no widget, or one that is not a Tree, Table or List —
  `samples: no Tree, Table or List with id "<id>"`;
- a row has more strings than the Tree has columns — `samples: row <n> of
  "<id>" has <m> cells, the tree has <k> columns` (rows are 1-based).

Without the flag nothing changes.

## Reads and writes

Writes a PNG (and optional layout JSON). Does not need the server.
