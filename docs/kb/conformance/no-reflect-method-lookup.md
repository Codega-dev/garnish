# no-reflect-method-lookup

Garnish code must never look up a method by reflection
(`no-reflect-method-lookup`).

**Severity:** Blocking.

**Scope:** `garnish/...`.

**Check:** `conformance:CheckNoReflectMethodLookup` in [nomethodlookup.go](../../../conformance/nomethodlookup.go).

## Why

A reflective method lookup anywhere in the program makes the Go linker keep
every exported method of every type; it cost about 20 MB of the browser
binary. Framework-tier (glimmer) files are not this rule's concern, because
`no-runtime-reflect` already forbids importing reflect there; see
[framework-discipline.md](framework-discipline.md).

## What the check flags

- In a Consumer-tier (garnish) file that imports `reflect`, any call to a
  `MethodByName` or `Method` selector. Without type information the check
  cannot tell `reflect.Value.Method` from another `Method`, so the import
  narrows it. A comment mention is not flagged: the check reads call
  expressions, not text.

## Fixing a finding

Generate a typed call instead (see `widgetschema` `Field.CallSetter`).

## Exemptions

- The check does not honour the line directive `// conformance:ignore`.
- The only exemption is the file-level list, and this rule has no entry in
  it: none.
- The list only shrinks: a new entry is never added.
