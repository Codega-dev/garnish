# glimmer-compare

`cmd/glimmer-compare` compares a built `.glimmer.go` file with an approved
draft of the same screen, so an Epic can be checked mechanically against
what was approved. It reads both files with garnish's reader, with project
widgets registered, and compares nothing but widget identity, type and
parent.

## How to run

```
glimmer-compare [-json] <approved.glimmer.go> <built.glimmer.go>
```

Builds without cgo, like `page-render`:

```
CGO_ENABLED=0 go build ./cmd/glimmer-compare
```

Does not need the server.

## What it compares

For every widget of the approved file that has an id, the root excluded,
it finds the widget with that id in the built file and decides:

- **missing** — the built file has no widget with that id;
- **type** — it has one, of another widget type. Types are compared
  through the catalog, so two spellings of one widget (a shape
  constructor and its base type) are the same type;
- **parent** — it has one, under another parent. A widget's parent is
  the id of the widget it is added to; the two roots count as the same
  parent whatever their ids or types.

Widgets of the built file whose id the approved file does not have are
**extra**. Widgets of the approved file with no id are counted and
reported as not comparable; they fail nothing.

## What it does not compare

Text, variants, field values, the order of siblings, wires or data.
Two files that differ only in those still match.

## Output

Text output, one line per finding, in this order:

```
missing: <id> (<type>, in <parent>)
type: <id> is <built type>, approved as <approved type>
parent: <id> is in <built parent>, approved in <approved parent>
extra: <id> (<type>, in <parent>)
```

followed by one summary line:

```
<n> of <m> approved widgets match; <k> extra
```

With `-json`, one object on standard output: `approved` (m), `matched`
(n), and the arrays `missing`, `type`, `parent` and `extra` with the
same facts as fields.

## Exit codes

- `0` — no missing, type or parent finding. Extra widgets never change
  the exit code.
- `1` — at least one missing, type or parent finding.
- `2` — a file cannot be read, or a file repeats a widget id. One line
  names the file and the reason.
