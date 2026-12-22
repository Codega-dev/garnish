# chateval

`cmd/chateval` runs the chat evaluation harness against a case file and
prints a scored table.

<!-- Repo-side source for the server page garnish/pages/tools/chateval.md? no. -->

## How to run

```
chateval [-cases path] [-only prefix] [-out file]
```

Flags (from source):
- `-cases` — case file (repo-root-relative), default `cmd/chateval/cases.json`.
- `-only` — run only cases whose id starts with this prefix.
- `-out` — write full JSON results to this file.

## Reads and writes

Reads the case file; writes results to stdout and optionally to `-out`. Does
not need the server.

