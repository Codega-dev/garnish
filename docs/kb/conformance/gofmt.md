# gofmt

Every tracked Go file must be gofmt-clean (`gofmt`).

**Severity:** Blocking.

**Scope:** `glimmer/...`, `garnish/...` — every tracked Go file in the scanned
repositories, test files and files outside the scan roots included.

**Check:** `conformance:CheckGofmt` in [gofmt.go](../../../conformance/gofmt.go).

## Why

Formatting drift is mechanical and inexcusable now that the tree is clean; a
blocking check keeps it that way. Every file a task may edit is formatted, and
`gofmt -l $(git ls-files '*.go')` is empty.

## What the check flags

- A tracked Go file whose bytes differ from `go/format.Source` of those bytes
  (including `_test.go` and files outside the widget scan roots): one finding
  at line 1, "not gofmt-clean — run gofmt -w". Parse failures are already
  reported by the scanner, so a format error here is ignored.

## Fixing a finding

Run `gofmt -w` on the file and commit the result.

## Exemptions

- The check does not honour the line directive `// conformance:ignore`.
- The only file-level exception is `gofmtBacklog` in `conformance/gofmt.go`:
  an exact list reserved solely for unformatted tracked files under the paths
  this task may not change (`app/supervise/`, `app/fixgraft/`,
  `app/fixshadow/`, `app/fixset/`, `app/mutantoverlay/`,
  `internal/fixshadow/`, `pages/review_mutants.go` — packages being removed
  separately). An unlisted file there fails, and a listed file that is clean
  or gone fails as stale. The list is currently empty because all of those
  files are gofmt-clean.
