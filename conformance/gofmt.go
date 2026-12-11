package conformance

import (
	"bytes"
	"go/format"
)

const ruleGofmt = "gofmt"

// CheckGofmt (advisory) flags a file that is not gofmt-clean. Advisory so a bit
// of pre-existing formatting drift in either repo doesn't fail CI; promote to
// Blocking once the tree is clean. Parse failures are already reported by the
// scanner, so a format error here is ignored.
func CheckGofmt(cfg Config) []Finding {
	return walkFiles(cfg, func(cfg Config, f parsedFile) []Finding {
		if cfg.exempt(ruleGofmt, f.Key) {
			return nil
		}
		formatted, err := format.Source(f.Src)
		if err != nil {
			return nil
		}
		if !bytes.Equal(formatted, f.Src) {
			return []Finding{{File: f.Abs, Line: 1, Rule: ruleGofmt, Severity: Advisory, Message: "not gofmt-clean — run gofmt -w"}}
		}
		return nil
	})
}
