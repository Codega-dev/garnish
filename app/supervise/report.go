package supervise

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// ReportFlag prefixes the one child argument that carries a compact JSON
// build report from the supervisor into the child GUI, so launch-time
// problems surface in the main-page alert instead of living only in the
// terminal the window quickly covers. runGUI passes it as the single
// argument ReportFlag + Encode() — an argument, not an environment
// variable. Absent when the GUI runs directly (plain build, debugger) —
// and then there is nothing to report unless the in-process report below
// says otherwise.
const ReportFlag = "--garnish-build-report="

// BuildReport says what the running GUI was built from, in one screen of
// alert text or less. From names the roots: "checkout" (the developer's
// own tree, uncommitted work included) or "graft" (the checkout with
// fixes grafted on — uncommitted work included).
// Downgrade carries the review-build error for the terminal and says the
// window is a fresh checkout build from disk: the grafted build (fixes
// plus instant previews) failed, so the fixes are not in this window but
// the developer's uncommitted work is. The alert renders fixed text for
// it — the compiler output stays in the terminal, not the window.
type BuildReport struct {
	From      string   `json:"from"`
	Fixes     int      `json:"fixes"`
	Notices   []string `json:"notices,omitempty"`
	Downgrade string   `json:"downgrade,omitempty"`
}

// downgradeBody is the whole downgrade story in the user's words. It is
// fixed text by design: the actionable error (file, line, reason) lives in
// the terminal where the fix happens, and the window only says what is
// wrong, that it is being worked on, and when the banner goes away. It is
// shown only with a fresh checkout build behind it, so every clause holds:
// the review build (which carries the widget previews) failed, the window
// is the working tree without the fixes, the fixes stay queued, and the
// next clean build encodes nothing and stays silent.
const downgradeBody = "Some widget previews have build errors so some things may not show correctly. It is being worked on. This warning will disappear when it is fixed."

// maxAlertNotices caps the alert body: the terminal keeps the full list,
// the window carries the shape of it.
const maxAlertNotices = 2

// Encode marshals the report for the child's ReportFlag argument. Empty
// string when there is nothing worth saying (a plain checkout build), so
// runGUI skips the argument entirely.
func (r BuildReport) Encode() string {
	r.Notices = truncateNotices(r.Notices)
	if r.From == "" || r.From == "checkout" {
		if r.Downgrade == "" && len(r.Notices) == 0 {
			return ""
		}
	}
	raw, err := json.Marshal(r)
	if err != nil {
		return ""
	}
	return string(raw)
}

// DecodeReport reads the child-side report. False when absent or malformed
// — a GUI launched any other way reports nothing and shows no alert.
func DecodeReport() (BuildReport, bool) {
	if currentReport != nil {
		return *currentReport, true
	}
	return ReportFromArgs(os.Args[1:])
}

// ReportFromArgs finds the build report in argv: the first argument with
// the ReportFlag prefix, scanning stops at a literal "--". False when no
// such argument exists, or its value is empty or malformed.
func ReportFromArgs(args []string) (BuildReport, bool) {
	var r BuildReport
	for _, a := range args {
		if a == "--" {
			return r, false
		}
		if !strings.HasPrefix(a, ReportFlag) {
			continue
		}
		raw := strings.TrimPrefix(a, ReportFlag)
		if raw == "" {
			return r, false
		}
		if err := json.Unmarshal([]byte(raw), &r); err != nil {
			return BuildReport{}, false
		}
		return r, true
	}
	return r, false
}

// currentReport carries the build report inside one process: the
// supervisor sets it when it decides to run the GUI in-process (plain
// checkout build — the binary already embodies the tree, so no child is
// built). DecodeReport prefers it over the command-line argument, which
// only ever arrives from a parent process.
var currentReport *BuildReport

// AlertContent renders the report for the main-page alert, returning the
// severity ("error", "warning", "info", or "" for silent) and the body.
// Silent unless something about the build could mislead — a plain checkout
// build says nothing, which is the common case by design. A downgrade says
// the review build failed and this window is the working tree without the
// fixes; the error itself stays in the terminal.
func (r BuildReport) AlertContent() (level, body string) {
	if r.Downgrade != "" {
		return "warning", withNotices(downgradeBody, r.Notices)
	}
	switch r.From {
	case "graft":
		if len(r.Notices) == 0 {
			return "", ""
		}
		return "info", withNotices(fmt.Sprintf("Built with %d fix%s grafted onto your checkout.", r.Fixes, plural(r.Fixes)), r.Notices)
	case "checkout":
		if len(r.Notices) == 0 {
			return "", ""
		}
		return "info", withNotices("Built from your checkout.", r.Notices)
	default:
		return "", ""
	}
}

func withNotices(body string, notices []string) string {
	notices = truncateNotices(notices)
	if len(notices) == 0 {
		return body
	}
	return body + "\n" + strings.Join(notices, "\n")
}

func truncateNotices(notices []string) []string {
	if len(notices) > maxAlertNotices {
		kept := append([]string(nil), notices[:maxAlertNotices]...)
		return append(kept, fmt.Sprintf("…and %d more (see terminal).", len(notices)-maxAlertNotices))
	}
	return notices
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "es"
}
