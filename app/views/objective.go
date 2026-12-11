package views

import (
	"fmt"
	"strings"
	"time"

	"example.com/garnish/app/models/datasetio"
)

// ValueText renders current against target for an objective's value label.
// An empty current has no honest number to show, so it reads as an em dash
// rather than a zero that never sampled.
//
// It lives here — not in a widget — because it is served-display contract:
// mci names it from its view docs and garnish evaluates it through the
// value-function registry, so both sides must resolve the same text without
// importing each other's GUI. The compiled ObjectiveCard delegates to it
// too, keeping served and compiled cards letter-identical.
func ValueText(current, target string) string {
	if strings.TrimSpace(current) == "" {
		return fmt.Sprintf("— / %s", target)
	}
	return fmt.Sprintf("%s / %s", current, target)
}

func init() {
	// objectiveValueText is the served twin of the card's value label.
	// String args keep a missing current honest — nil coerces to "" and
	// reads as an em dash rather than a zero that never sampled.
	datasetio.RegisterFunc(datasetio.FuncDef{
		Name:    "objectiveValueText",
		Args:    []string{"string", "string"},
		Returns: "string",
		GoName:  "ObjectiveValueText",
		Call: func(args []any) (any, error) {
			current, _ := args[0].(string)
			target, _ := args[1].(string)
			return ValueText(current, target), nil
		},
	})
}

// validDurationExpr reports whether s is a span/bucket expression: Go
// durations plus the day suffix the series grammar uses, which
// time.ParseDuration does not.
func validDurationExpr(s string) bool {
	_, ok := ParseSpan(s)
	return ok
}

// ParseSpan parses a span/bucket expression ("7d", "6h", "5m") into a
// duration. It accepts the day suffix the series grammar uses, which
// time.ParseDuration does not. Zero/negative and unparsable input read as
// absent — the caller falls back to its own default.
func ParseSpan(s string) (time.Duration, bool) {
	if s == "" {
		return 0, false
	}
	if n := len(s); n > 1 && s[n-1] == 'd' {
		d, err := time.ParseDuration(s[:n-1] + "h")
		if err != nil {
			return 0, false
		}
		if d = d * 24; d > 0 {
			return d, true
		}
		return 0, false
	}
	d, err := time.ParseDuration(s)
	if err != nil || d <= 0 {
		return 0, false
	}
	return d, true
}
