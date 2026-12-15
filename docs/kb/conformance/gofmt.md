# gofmt

Every scanned Go file must be gofmt-clean (`gofmt`).

**Severity:** Advisory.

**Scope:** `glimmer/...`, `garnish/...`.

**Check:** `conformance:CheckGofmt` in [gofmt.go](../../../conformance/gofmt.go).

## Why

The rule is Advisory so that a bit of pre-existing formatting drift in either
repository does not fail CI; it is to be promoted to Blocking once the tree is
clean. Parse failures are already reported by the scanner, so a format error
here is ignored.

## What the check flags

- A file whose bytes differ from `go/format.Source` of those bytes: one
  finding at line 1, "not gofmt-clean — run gofmt -w".

## Fixing a finding

Run `gofmt -w` on the file and commit the result.

## Exemptions

- The check does not honour the line directive `// conformance:ignore`.
- The only exemption is the file-level list: `advisoryBaseline` in
  `conformance/advisory_baseline.go`, the per-file count of Advisory findings
  measured when the ratchet landed.
- The list only shrinks: an entry is never added and a count is never raised.
