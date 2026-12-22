# garnish

`cmd/garnish` is the garnish application entry point: the WYSIWYG designer.
When run from a source checkout it first acts as its own supervisor for the
fix-review loop.

## How to run

```
go run ./cmd/garnish
```

No command-line flags. Needs the server for data-backed pages; runs offline
otherwise.
