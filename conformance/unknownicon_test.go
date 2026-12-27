package conformance

import (
	"strings"
	"testing"
)

// TestCheckUnknownIcon_Forms is the catch / don't-catch table for icon names.
// Every "catch" case is a spelling of an icon the material set does not have;
// every "skip" case must stay legal, because flagging it would push widget
// code away from the variable and empty forms that are correct.
func TestCheckUnknownIcon_Forms(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		body string
		want int
	}{
		// ── must catch ──────────────────────────────────────────────────
		{"field assignment", `func f(b any) { b.IconName = "nope" }`, 1},
		{"SetStartIcon", `func f(b any) { b.SetStartIcon("nope") }`, 1},
		{"SetEndIcon", `func f(b any) { b.SetEndIcon("nope") }`, 1},
		{"SetLeadingIcon", `func f(t any) { t.SetLeadingIcon("nope") }`, 1},
		{"SetTrailingIcon", `func f(t any) { t.SetTrailingIcon("nope") }`, 1},
		{"SetIconName", `func f(b any) { b.SetIconName("nope") }`, 1},
		{"SetTabIcon", `func f(tv any) { tv.SetTabIcon(1, "nope") }`, 1},
		{"SetTabIconByName", `func f(tv any) { tv.SetTabIconByName(0, "nope") }`, 1},
		{"SetStepIcon", `func f(s any) { s.SetStepIcon(2, "nope") }`, 1},
		{"Row literal", `func f() { _ = inputs.Row{Icon: "nope"} }`, 1},
		{"ValueIcon literal", `func f() { _ = inputs.ValueIcon{Icon: "nope"} }`, 1},
		{"TreeNode literal", `func f() { _ = inputs.TreeNode{Icon: "nope"} }`, 1},
		{"elided ValueIcon element", `func f() { _ = []inputs.ValueIcon{{Icon: "nope"}} }`, 1},

		// ── must NOT catch ──────────────────────────────────────────────
		{"valid icon", `func f(b any) { b.IconName = "add" }`, 0},
		{"empty icon", `func f(b any) { b.IconName = "" }`, 0},
		{"variable icon", `func f(b any, name string) { b.IconName = name }`, 0},
		{"variable setter arg", `func f(b any, name string) { b.SetStartIcon(name) }`, 0},
		{"variable composite value", `func f(name string) { _ = inputs.Row{Icon: name} }`, 0},
		{"unrelated string field", `func f(x any) { x.Title = "nope" }`, 0},
		{"unrelated composite key", `func f() { _ = inputs.Row{Label: "nope"} }`, 0},
		{"comment mentioning an icon", "// b.IconName = \"nope\" in prose\nvar x = 1", 0},
		{"string containing an icon", `var s = "b.IconName = \"nope\""`, 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := fixtureRoot(t, Consumer, map[string]string{"x.go": "package w\n\n" + tc.body + "\n"})
			got := findingsIn(CheckUnknownIcon(cfg), "x.go")
			if len(got) != tc.want {
				t.Errorf("findings = %d, want %d\nsrc:\n%s\ngot: %+v", len(got), tc.want, tc.body, got)
			}
			for _, f := range got {
				if f.Severity != Blocking {
					t.Errorf("unknown-icon must be Blocking, got %v", f.Severity)
				}
				if f.Rule != ruleUnknownIcon {
					t.Errorf("finding carries rule %q, want %q", f.Rule, ruleUnknownIcon)
				}
			}
		})
	}
}

// TestCheckUnknownIcon_GeneratedFilesTiersAndIgnore pins the scope the plan
// calls out: the rule covers every Consumer file including *.glimmer.go, skips
// *_test.go (the shared walk never reads them) and every Framework-tier file
// (glimmer's own sources are TestIconNameConformance's), and honours the
// conformance:ignore escape hatch with the reason travelling with the code.
func TestCheckUnknownIcon_GeneratedFilesTiersAndIgnore(t *testing.T) {
	t.Parallel()
	const bad = "package w\n\nfunc f(b any) { b.IconName = \"nope\" }\n"

	cfg := fixtureRoot(t, Consumer, map[string]string{
		"bad.glimmer.go": bad,
		"bad_test.go":    bad,
	})
	if n := len(findingsIn(CheckUnknownIcon(cfg), "bad.glimmer.go")); n != 1 {
		t.Errorf("an unknown icon in a generated page must flag, got %d", n)
	}
	if n := len(findingsIn(CheckUnknownIcon(cfg), "bad_test.go")); n != 0 {
		t.Errorf("a _test.go file is out of scope, must not flag, got %d", n)
	}

	fw := fixtureRoot(t, Framework, map[string]string{"x.go": bad})
	if got := CheckUnknownIcon(fw); len(got) != 0 {
		t.Errorf("a Framework-tier file is glimmer's gate's, must not flag, got %+v", got)
	}

	ignore := fixtureRoot(t, Consumer, map[string]string{
		"trailing.go": "package w\n\nfunc f(b any) { b.IconName = \"nope\" } // conformance:ignore unknown-icon -- run-time icon\n",
		"above.go":    "package w\n\nfunc f(b any) {\n// conformance:ignore unknown-icon -- run-time icon\nb.IconName = \"nope\"\n}\n",
		"other.go":    "package w\n\nfunc f(b any) { b.IconName = \"nope\" } // conformance:ignore unknown-variant -- wrong rule, must not excuse this\n",
	})
	if got := CheckUnknownIcon(ignore); len(got) != 1 {
		t.Fatalf("want exactly the wrong-rule finding, got %+v", got)
	} else if got[0].File != "" && !strings.HasSuffix(got[0].File, "other.go") {
		t.Errorf("the surviving finding must be other.go, got %s", got[0].File)
	}
}

// TestCheckUnknownIcon_MessageSuggestsNearNames pins the message contract:
// the unknown is quoted, the draw-nothing consequence is stated, and the
// nearest list names members of the real icon set, so the fix has somewhere
// to go without opening the set.
func TestCheckUnknownIcon_MessageSuggestsNearNames(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Consumer, map[string]string{
		"x.go": "package w\n\nfunc f(b any) { b.IconName = \"delet\" }\n",
	})
	got := findingsIn(CheckUnknownIcon(cfg), "x.go")
	if len(got) != 1 {
		t.Fatalf("want 1 finding, got %d: %+v", len(got), got)
	}
	msg := got[0].Message
	for _, want := range []string{`unknown icon "delet"`, "no such glyph in the icon set", "it shows the missing-icon glyph", "nearest: "} {
		if !strings.Contains(msg, want) {
			t.Errorf("message %q does not contain %q", msg, want)
		}
	}
	if !strings.Contains(msg, "delete") {
		t.Errorf("message for \"delet\" should suggest \"delete\", got %q", msg)
	}
	assertSuggestionsInSet(t, msg)

	// Whatever the unknown, the nearest list — when it names any — names real
	// glyphs. "(none)" is the only non-name the message may carry. Each name
	// must stay outside the set: glimmer's icon fetch (Plan 641) added "list",
	// "inbox" and "compress", so these are near misses of those glyphs.
	for _, unk := range []string{"nope", "listing", "inboxes", "compressed", "end_icon"} {
		cfg := fixtureRoot(t, Consumer, map[string]string{
			"x.go": "package w\n\nfunc f(b any) { b.IconName = \"" + unk + "\" }\n",
		})
		got := findingsIn(CheckUnknownIcon(cfg), "x.go")
		if len(got) != 1 {
			t.Fatalf("unknown %q: want 1 finding, got %d: %+v", unk, len(got), got)
		}
		assertSuggestionsInSet(t, got[0].Message)
	}
}

// assertSuggestionsInSet checks that every name the message lists after
// "nearest: " is a member of the rule's known set ("(none)" means the unknown
// shares no word or prefix with any glyph and carries no names).
func assertSuggestionsInSet(t *testing.T, msg string) {
	t.Helper()
	const marker = "nearest: "
	idx := strings.Index(msg, marker)
	if idx < 0 {
		t.Fatalf("message %q has no nearest list", msg)
	}
	rest := msg[idx+len(marker):]
	if rest == "(none)" {
		return
	}
	known, _ := unknownIconKnownSet()
	for _, s := range strings.Split(rest, ", ") {
		if !known[s] {
			t.Errorf("suggested name %q is not in the icon set (message %q)", s, msg)
		}
	}
}

// TestUnknownIconKnownSetCoversVocabulary pins that the two icon vocabularies
// the suite already owns cannot disagree with this rule: every name
// IconVocabulary or KnownGlyphs names is in the rule's known set, so a
// vocabulary edit that drops a glyph the set lacks fails here, not in a
// render.
func TestUnknownIconKnownSetCoversVocabulary(t *testing.T) {
	t.Parallel()
	known, list := unknownIconKnownSet()
	if len(list) == 0 {
		t.Fatal("the unknown-icon known set is empty")
	}
	if !known["add"] {
		t.Error("the known set must contain a core glyph like \"add\"")
	}
	for _, v := range IconVocabulary {
		if !known[v.Icon] {
			t.Errorf("vocabulary icon %q (label %q) is not in the unknown-icon known set", v.Icon, v.Label)
		}
	}
	for _, g := range KnownGlyphs {
		if !known[g] {
			t.Errorf("known glyph %q is not in the unknown-icon known set", g)
		}
	}
}
