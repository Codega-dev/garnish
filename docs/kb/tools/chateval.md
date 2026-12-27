# chateval

`cmd/chateval` runs the chat evaluation harness against a case file and
prints a scored table. It drives an `omnichat.Service` (llmchat's turn
loop over omni's /v1 and /mcp) against a live omni, declining every
approval, so cases that expect a write touch no real data.

## How to run

```
chateval [-cases path] [-only prefix] [-out file]
```

Flags (from source):
- `-cases` — case file (repo-root-relative), default `cmd/chateval/cases.json`.
- `-only` — run only cases whose id starts with this prefix.
- `-out` — write full JSON results to this file.

## Reads and writes

Reads the case file; writes results to stdout and optionally to `-out`.
Needs a live omni and a signed-in credential (app settings).

