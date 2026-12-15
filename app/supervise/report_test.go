package supervise

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"example.com/garnish/app/fixset"
)

func TestBuildReport_RoundTrip(t *testing.T) {
	in := BuildReport{From: "graft", Fixes: 3, Notices: []string{"a", "b"}}
	enc := in.Encode()
	if enc == "" {
		t.Fatal("report should encode")
	}
	got, ok := ReportFromArgs([]string{ReportFlag + enc})
	if !ok {
		t.Fatal("report should decode")
	}
	if got.From != "graft" || got.Fixes != 3 || len(got.Notices) != 2 {
		t.Errorf("round trip = %+v", got)
	}
}

func TestBuildReport_QuietCheckout(t *testing.T) {
	if enc := (BuildReport{From: "checkout"}).Encode(); enc != "" {
		t.Errorf("plain checkout should encode empty, got %q", enc)
	}
	if _, ok := ReportFromArgs([]string{ReportFlag + "not-json{{{"}); ok {
		t.Error("malformed report should not decode")
	}
}

func TestBuildReport_AlertContent(t *testing.T) {
	// A graft build with skipped fixes informs: the window is the
	// checkout plus whatever grafted, and something did not make it.
	level, body := BuildReport{From: "graft", Fixes: 3,
		Notices: []string{"1 fix skipped (no commit recorded)."}}.AlertContent()
	if level != "info" {
		t.Errorf("graft level = %q, want info", level)
	}
	if !strings.Contains(body, "3 fixes") || !strings.Contains(body, "grafted onto your checkout") {
		t.Errorf("graft body = %q", body)
	}
	// A downgrade renders fixed text: the compiler output stays in the
	// terminal, and the window says previews are degraded, worked on, and
	// temporary. It must never leak the raw error into the alert.
	level, body = BuildReport{From: "checkout", Downgrade: "boom"}.AlertContent()
	if level != "warning" || body != downgradeBody {
		t.Errorf("downgrade = %q / %q, want warning / %q", level, body, downgradeBody)
	}
	if strings.Contains(body, "boom") {
		t.Errorf("downgrade leaks the build error into the alert: %q", body)
	}
	// A downgraded checkout still encodes: the banner must reach the child.
	if enc := (BuildReport{From: "checkout", Downgrade: "boom"}).Encode(); enc == "" {
		t.Error("downgraded checkout should encode non-empty, so the alert fires")
	}
	// Notices cap at two plus a tail line; the terminal keeps the rest.
	_, body = BuildReport{From: "graft", Fixes: 1,
		Notices: []string{"one", "two", "three"}}.AlertContent()
	if !strings.Contains(body, "…and 1 more (see terminal).") {
		t.Errorf("truncation missing: %q", body)
	}
	// Plain checkout and graft-without-notes stay silent.
	if _, level := (BuildReport{From: "checkout"}).AlertContent(); level != "" {
		t.Errorf("checkout level = %q, want silent", level)
	}
	if _, level := (BuildReport{From: "graft", Fixes: 2}).AlertContent(); level != "" {
		t.Errorf("graft level = %q, want silent", level)
	}
}

func TestSummarizeSkips_GroupsByKind(t *testing.T) {
	got := summarizeSkips([]fixset.Skip{
		{Reason: "a.go changed since this fix was drafted, so it no longer applies — it will be redrafted against your copy"},
		{Reason: "rename old.go -> new.go, which content grafts don't model — stays queued for a content redraft"},
		{Reason: "no commit recorded for this fix, so it cannot be built for comparison"},
	})
	if len(got) != 2 {
		t.Fatalf("skips summary = %q, want two grouped lines", got)
	}
	if !strings.Contains(got[0], "2 fixes need a content redraft.") {
		t.Errorf("redraft line = %q", got[0])
	}
	if !strings.Contains(got[1], "1 fix skipped (no commit recorded).") {
		t.Errorf("nocommit line = %q", got[1])
	}
	if len(summarizeSkips(nil)) != 0 {
		t.Error("no skips should summarize to nothing")
	}
}

func TestShouldRunSelf_PlainCheckoutPlansStayInProcess(t *testing.T) {
	if !shouldRunSelf(plan{From: "checkout"}) {
		t.Error("plain checkout plan should run in-process — the binary already embodies it")
	}
	if shouldRunSelf(plan{From: "graft", Fixes: []fixset.Fix{{BugID: "b"}}}) {
		t.Error("graft plan must build a child — it differs from this process by construction")
	}
	if shouldRunSelf(plan{}) {
		t.Error("empty plan must not run in-process — nothing established what it is")
	}
}

// DecodeReport prefers the in-process report over the argument: the
// variable is set when supervision decides to run in-process, the
// argument only ever arrives from a parent.
func TestDecodeReport_PrefersInProcess(t *testing.T) {
	old := currentReport
	oldArgs := os.Args
	t.Cleanup(func() { currentReport = old; os.Args = oldArgs })
	currentReport = &BuildReport{From: "checkout", Notices: []string{"in-process note"}}
	os.Args = []string{"garnish", ReportFlag + BuildReport{From: "graft", Fixes: 9}.Encode()}
	got, ok := DecodeReport()
	if !ok {
		t.Fatal("report should decode")
	}
	if got.From != "checkout" || len(got.Notices) != 1 {
		t.Errorf("in-process report should win, got %+v", got)
	}
	currentReport = nil
	got, ok = DecodeReport()
	if !ok || got.From != "graft" || got.Fixes != 9 {
		t.Errorf("argument report should decode when no in-process one is set, got %+v", got)
	}
}

func TestReportFromArgs_Absent(t *testing.T) {
	enc := BuildReport{From: "graft", Fixes: 1, Notices: []string{"n"}}.Encode()
	if enc == "" {
		t.Fatal("report should encode")
	}
	for _, args := range [][]string{nil, {"--perf", "proj"}, {"--", ReportFlag + enc}} {
		if _, ok := ReportFromArgs(args); ok {
			t.Errorf("ReportFromArgs(%q) = true, want false", args)
		}
	}
	if _, ok := ReportFromArgs([]string{ReportFlag}); ok {
		t.Error("empty report value should not decode")
	}
}

func TestGuiArgs(t *testing.T) {
	enc := BuildReport{From: "graft", Fixes: 1, Notices: []string{"n"}}.Encode()
	in := []string{"--project", "p"}
	got := guiArgs(in, enc)
	want := []string{ReportFlag + enc, "--project", "p"}
	if !slices.Equal(got, want) {
		t.Errorf("guiArgs = %q, want %q", got, want)
	}
	if !slices.Equal(in, []string{"--project", "p"}) {
		t.Errorf("guiArgs modified the caller's slice: %q", in)
	}
	if got := guiArgs([]string{"x"}, ""); !slices.Equal(got, []string{"x"}) {
		t.Errorf("guiArgs with no report = %q, want [x]", got)
	}
}

func TestSummarizeSkips_StageFailureSurfaces(t *testing.T) {
	got := summarizeSkips([]fixset.Skip{
		{Reason: "could not stage the fixes, so this build has none: boom"},
	})
	if len(got) != 1 || !strings.Contains(got[0], "running your checkout") {
		t.Errorf("stage failure summary = %q", got)
	}
}

func TestShortErr_Condenses(t *testing.T) {
	if got := shortErr(errTest("first\nsecond")); got != "first" {
		t.Errorf("shortErr = %q, want first line", got)
	}
	long := strings.Repeat("x", 200)
	if got := shortErr(errTest(long)); len(got) > 163 || !strings.HasSuffix(got, "...") {
		t.Errorf("long error not capped: len %d", len(got))
	}
}

type errTest string

func (e errTest) Error() string { return string(e) }

// firstGoError pulls the file:line out of compiler output, skipping the
// package header — the difference between an alert that names the fix and
// one that names a build step.
func TestFirstGoError_NamesFileAndLine(t *testing.T) {
	out := "# example.com/garnish/pages\npages/plugins.go:123:21: undefined: Frobnicate\npages/other.go:9:2: too many errors"
	if got := firstGoError(out); got != "pages/plugins.go:123:21: undefined: Frobnicate" {
		t.Errorf("firstGoError = %q", got)
	}
	if got := firstGoError("linker exploded\nsecond line"); got != "linker exploded" {
		t.Errorf("non-compiler fallback = %q", got)
	}
	if got := firstGoError("# only-a-header\n\n"); got != "" {
		t.Errorf("header-only output = %q, want empty", got)
	}
}

func TestCapLines_TruncatesWithCount(t *testing.T) {
	if got := capLines("a\nb", 25); got != "a\nb" {
		t.Errorf("short output should pass through: %q", got)
	}
	var b strings.Builder
	for i := 0; i < 30; i++ {
		fmt.Fprintf(&b, "line %d\n", i)
	}
	got := capLines(strings.TrimSuffix(b.String(), "\n"), 25)
	if strings.Count(got, "\n") != 25 || !strings.Contains(got, "…(5 more lines)") {
		t.Errorf("truncation wrong:\n%s", got)
	}
}
