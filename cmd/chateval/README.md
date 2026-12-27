# chateval

A fixed tool-calling test set for choosing the chat model: it drives an
`omnichat.Service` (llmchat's turn loop) against a live omni and records which
tools the model called.

## What it measures (and what it does not)

It measures tool choice and arguments only — the design bet that one
modest model with good tools is enough:

- did the model call the expected first decisive tool (`search_find`,
  `search_read`, `query` after `schema_guide`, `mutate` with
  `createTickets` after the `ticket-recipes` page),
- did the call's argument JSON contain the required substrings / match
  the required expression,
- did every `before` tool run earlier in the turn (e.g. `schema_guide`
  before `query`).

It does not judge answer quality: wording, ranking, or whether the final
text is helpful. A case passes on the tool trace, not the prose. The
answer also informs whether omni needs the fallback of generic JSON
tools: if the model cannot reliably pick the typed tools, the fallback
stays on the table.

## Running it

Needs a live omni and the person's saved credential (the same sign-in the
designer uses). It is run by the owner, never by the gate.

```sh
# from the repo root; default model is the chat plugin's default
go run ./cmd/chateval -out /tmp/chateval.json

# two models, only the ticket cases
go run ./cmd/chateval -model id-a -model id-b -only ticket- -out /tmp/chateval.json
```

Flags:

- `-model id` — repeatable; each model runs the whole set. Default is the
  plugin's default (shown as `default`).
- `-cases path` — case file (default `cmd/chateval/cases.json`).
- `-only prefix` — run only cases whose id starts with this prefix.
- `-out path` — write the full JSON detail (one result per case per
  model) to this file.

Each case runs in its own new chat session with a step limit of 6.

## Reading the table

Stdout prints one table per model:

```text
model default:
  find     6/6
  read     5/6
  ...
  FAIL read-06: args do not match "onboarding|checklist"
  total 27/30
```

One row per group with passed over total, then the failing case ids with
their first failing check, then the totals. The `-out` file holds the
full detail per case: pass, the tools called in order, the first failing
check, steps (turns started), and wall time in milliseconds.

Failed cases never change the exit code. A non-zero exit means a setup
error only: unreadable cases, no saved credential, or an unwritable
`-out`.

## Safety

Every write is declined. The approver records each write proposal and
refuses it, so the model's `mutate` / `schema_apply` calls are counted
and never executed. Cases create chat sessions but perform no writes.

## The case set

`cases.json` holds about thirty cases in five groups:

- `find` — expects `search_find`.
- `read` — expects `search_read`, sometimes after `search_find`.
- `rows` — list or count table rows; expects `query` after
  `schema_guide` for a `table:<Name>` page.
- `ticket` — file a plain ticket; expects `mutate` containing
  `createTickets` after `schema_guide` for the `ticket-recipes` page.
- `none` — expects no tool call at all.

Each expectation is typed: `tool` (exact name, empty for none),
`args_contain` (substrings in the argument JSON), `args_match` (a
regular expression), and `before` (tools that must have run earlier in
the turn).

## Tests

`go test -short ./cmd/chateval/...` covers the scoring with fakes (no
network): each check kind, `before` ordering, the no-tool case, a
declined write still counted as called, and validation that the case
file parses with every case naming a known check.
