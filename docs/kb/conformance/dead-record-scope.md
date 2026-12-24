# dead-record-scope

A persisted record binding must name at least one field (`dead-record-scope`).

**Severity:** Blocking.

**Scope:** `garnish/...`.

**Check:** `conformance:CheckDeadRecordScope` in [wiring.go](../../../conformance/wiring.go).

## Why

A `models.RecordBinding{…}` descriptor without a `Fields` entry re-fetches a
row on every key change and shows none of it. The rule is Blocking because a
scope is legitimately field-less only mid-configuration and must not survive to
a commit. It sits beside the wiring rules in
[hand-wiring.md](hand-wiring.md).

## What the check flags

- In a Consumer-tier (garnish) `.glimmer.go` file, a `models.RecordBinding`
  composite literal with no `Fields` key: one finding at the literal.

## Fixing a finding

Bind fields (the inspector's "Bind field" combo on widgets inside the scope),
or remove the scope.

## Exemptions

- The check does not honour the line directive `// conformance:ignore`.
- The only exemption is the file-level list, and this rule has no entry in
  it: none.
- The list only shrinks: a new entry is never added.
