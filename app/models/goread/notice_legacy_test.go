package goread

import (
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
)

// TestParseSource_AlertMigratesToNotificationList is the regression for
// Plan 90: a page saved before Alert/AlertGroup/Snackbar were folded into
// NotificationList/Notice must still open. The fixture is lifted from the
// real pages/designer.glimmer.go source (two Alerts: a bare default and
// one on the unified "Error" tone variant via catalog.ApplyVariant) — the
// "fixtures start from saved state" rule: user projects live outside this
// repo, so the reader must accept the shape they were saved in.
func TestParseSource_AlertMigratesToNotificationList(t *testing.T) {
	src := []byte(`package main

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
)

func (rt *Rt) Build() {
	rt.SetLayout(layout.NewVerticalLayout(0))
	Alert2 := inputs.NewAlert("Alert2", "")
	rt.AddChild(Alert2)
	Alert1 := inputs.NewAlert("Alert1", "")
	catalog.ApplyVariant(Alert1, "Alert", "Error")
	rt.AddChild(Alert1)
}
`)
	doc, drops, err := ParseSourceWithDrops("rt.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSourceWithDrops: %v", err)
	}
	for _, d := range drops {
		t.Errorf("unexpected drop %+v", d)
	}
	if len(doc.Root.Children) != 2 {
		t.Fatalf("expected 2 children, got %d", len(doc.Root.Children))
	}
	for i, want := range []struct {
		id       string
		severity string
	}{
		{"Alert2", "NoticeInfo"},
		{"Alert1", "NoticeError"},
	} {
		n := doc.Root.Children[i]
		if n.Type != "NotificationList" {
			t.Fatalf("child %d: Type = %q, want NotificationList", i, n.Type)
		}
		if n.ID != want.id {
			t.Errorf("child %d: ID = %q, want %q (ids must survive the migration)", i, n.ID, want.id)
		}
		if n.Props["ListLayout"] != "NotificationListLayoutStack" {
			t.Errorf("child %d: ListLayout = %v, want NotificationListLayoutStack", i, n.Props["ListLayout"])
		}
		if len(n.Children) != 1 {
			t.Fatalf("child %d: expected 1 synthesised Notice child, got %d", i, len(n.Children))
		}
		notice := n.Children[0]
		if notice.Type != "Notice" {
			t.Errorf("child %d: notice Type = %q, want Notice", i, notice.Type)
		}
		if notice.ID != want.id+"_notice" {
			t.Errorf("child %d: notice ID = %q, want %q", i, notice.ID, want.id+"_notice")
		}
		if notice.Props["Severity"] != want.severity {
			t.Errorf("child %d: Severity = %v, want %v", i, notice.Props["Severity"], want.severity)
		}
	}
	// Error is a bare tone (no surface suffix) so Surface stays the
	// NoticeStandard default and is omitted, not written to "NoticeStandard".
	if _, has := doc.Root.Children[1].Props["Surface"]; has {
		t.Errorf("Surface should be omitted for the Standard default, got %v", doc.Root.Children[1].Props["Surface"])
	}

	// Writing then reading again must reproduce the same shape — the "one
	// save upgrades the file" rule: gowrite only ever emits the new form.
	got := writeViaCatalog(t, doc)
	if strings.Contains(string(got), "NewAlert") {
		t.Errorf("re-emit still names the retired NewAlert:\n%s", got)
	}
	doc2, err := ParseSource("rt.glimmer.go", got, catalog.New())
	if err != nil {
		t.Fatalf("re-ParseSource: %v", err)
	}
	if len(doc2.Root.Children) != 2 {
		t.Fatalf("re-parse: expected 2 children, got %d", len(doc2.Root.Children))
	}
	for i, want := range []string{"Alert2", "Alert1"} {
		n := doc2.Root.Children[i]
		if n.Type != "NotificationList" || n.ID != want {
			t.Errorf("re-parse child %d: got %s/%s, want NotificationList/%s", i, n.Type, n.ID, want)
		}
	}
}

// TestParseSource_AlertCtorBody_RoundTrips pins the ctor-body capture
// (files-editor banner regression, now on the migrated Notice rather than
// the retired Alert): NewAlert(id, body) carries the message positionally.
func TestParseSource_AlertCtorBody_RoundTrips(t *testing.T) {
	src := []byte(`package main

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/layout"
)

func (rt *Rt) Build() {
	rt.SetLayout(layout.NewVerticalLayout(0))
	al := inputs.NewAlert("al", "Watch out")
	catalog.ApplyVariant(al, "Alert", "Warning Outlined")
	rt.AddChild(al)
}
`)
	doc, err := ParseSource("rt.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	if len(doc.Root.Children) != 1 {
		t.Fatalf("expected 1 child, got %d", len(doc.Root.Children))
	}
	nl := doc.Root.Children[0]
	if nl.Props["Surface"] != "NoticeOutlined" {
		t.Errorf("Surface: got %v want NoticeOutlined", nl.Props["Surface"])
	}
	if len(nl.Children) != 1 {
		t.Fatalf("expected 1 notice child, got %d", len(nl.Children))
	}
	notice := nl.Children[0]
	if notice.Props["Body"] != "Watch out" {
		t.Fatalf("Body: got %v want Watch out (ctor body must be modelled, not blanked)", notice.Props["Body"])
	}
	if notice.Props["Severity"] != "NoticeWarning" {
		t.Errorf("Severity: got %v want NoticeWarning", notice.Props["Severity"])
	}
	got := writeViaCatalog(t, doc)
	if !strings.Contains(string(got), `"Watch out"`) {
		t.Errorf("re-emit dropped the Alert body:\n%s", got)
	}
	doc2, err := ParseSource("rt.glimmer.go", got, catalog.New())
	if err != nil {
		t.Fatalf("re-ParseSource: %v", err)
	}
	if len(doc2.Root.Children) != 1 || len(doc2.Root.Children[0].Children) != 1 ||
		doc2.Root.Children[0].Children[0].Props["Body"] != "Watch out" {
		t.Errorf("re-parse lost the Alert body: %+v", doc2.Root.Children)
	}
}

// TestParseSource_AlertOpenFalse_RoundTrips pins the Open=false capture
// (now on the migrated NotificationList rather than the retired Alert):
// Open defaults true, so a dropped false must survive parse → emit.
func TestParseSource_AlertOpenFalse_RoundTrips(t *testing.T) {
	src := []byte(`package main

import (
	"github.com/ricochet2200/glimmer/layout"
)

func (rt *Rt) Build() {
	rt.SetLayout(layout.NewVerticalLayout(0))
	al := inputs.NewAlert("al", "")
	rt.AddChild(al)
	al.Open = false
}
`)
	doc, err := ParseSource("rt.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	if len(doc.Root.Children) == 0 {
		t.Fatalf("expected one child on root, got 0")
	}
	nl := doc.Root.Children[0]
	if nl.Type != "NotificationList" {
		t.Fatalf("expected NotificationList, got %s", nl.Type)
	}
	open, present := nl.Props["Open"].(bool)
	if !present {
		t.Fatalf("Props[Open] missing; reader dropped the explicit Open=false")
	}
	if open {
		t.Errorf("Props[Open] = true, want false")
	}
}

// TestParseSource_AlertSeverityMigrates covers the pre-tone-migration
// Severity forms the Alert precedent test used to cover (Severity const,
// legacy surface enum, retired VariantName, positional ctor tone) — now
// landing on the migrated Notice's Severity / NotificationList's Surface
// instead of Alert's old unified VariantName.
func TestParseSource_AlertSeverityMigrates(t *testing.T) {
	cases := []struct {
		name        string
		ctor        string
		extra       string
		wantSev     string
		wantSurface string // "" means omitted (Standard default)
	}{
		{
			name:    "severity only",
			ctor:    `al := inputs.NewAlert("al", "")`,
			extra:   "al.Severity = inputs.AlertWarning",
			wantSev: "NoticeWarning",
		},
		{
			name:        "severity plus surface enum",
			ctor:        `al := inputs.NewAlert("al", "")`,
			extra:       "al.Severity = inputs.AlertError\nal.Variant = inputs.AlertFilled",
			wantSev:     "NoticeError",
			wantSurface: "NoticeFilled",
		},
		{
			name:    "legacy variant name plus severity",
			ctor:    `al := inputs.NewAlert("al", "")`,
			extra:   "catalog.ApplyVariant(al, \"Alert\", \"Standard\")\nal.Severity = inputs.AlertInfo",
			wantSev: "NoticeInfo",
		},
		{
			name:    "positional ctor tone",
			ctor:    `al := inputs.NewAlert("al", inputs.AlertError, "")`,
			wantSev: "NoticeError",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			src := []byte("package main\n\nimport (\n\t\"github.com/ricochet2200/glimmer/catalog\"\n\t\"github.com/ricochet2200/glimmer/layout\"\n)\n\nfunc (rt *Rt) Build() {\n\trt.SetLayout(layout.NewVerticalLayout(0))\n\t" + tc.ctor + "\n\t" + tc.extra + "\n\tal.Body = \"x\"\n\trt.AddChild(al)\n}\n")
			doc, err := ParseSource("rt.glimmer.go", src, catalog.New())
			if err != nil {
				t.Fatalf("ParseSource: %v", err)
			}
			nl := doc.Root.Children[0]
			if len(nl.Children) != 1 {
				t.Fatalf("expected 1 notice child, got %d", len(nl.Children))
			}
			notice := nl.Children[0]
			if notice.Props["Severity"] != tc.wantSev {
				t.Errorf("Severity: got %v want %v", notice.Props["Severity"], tc.wantSev)
			}
			if tc.wantSurface == "" {
				if _, has := nl.Props["Surface"]; has {
					t.Errorf("Surface: got %v, want omitted", nl.Props["Surface"])
				}
			} else if nl.Props["Surface"] != tc.wantSurface {
				t.Errorf("Surface: got %v want %v", nl.Props["Surface"], tc.wantSurface)
			}
		})
	}
}

// TestParseSource_AlertGroupMigratesToNotificationListStack: AlertGroup's
// members become child Notices of the migrated NotificationList — a
// validation list is a Stack, per the KB. MaxVisible carries over
// unchanged; each member keeps its own id and severity.
func TestParseSource_AlertGroupMigratesToNotificationListStack(t *testing.T) {
	src := []byte(`package main

import (
	"github.com/ricochet2200/glimmer/layout"
)

func (rt *Rt) Build() {
	rt.SetLayout(layout.NewVerticalLayout(0))
	ag := inputs.NewAlertGroup("ag")
	al1 := inputs.NewAlert("al1", "First")
	al1.Severity = inputs.AlertWarning
	ag.AddAlert(al1)
	al2 := inputs.NewAlert("al2", "Second")
	al2.Severity = inputs.AlertError
	ag.AddAlert(al2)
	ag.MaxVisible = 2
	rt.AddChild(ag)
}
`)
	doc, drops, err := ParseSourceWithDrops("rt.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSourceWithDrops: %v", err)
	}
	for _, d := range drops {
		t.Errorf("unexpected drop %+v", d)
	}
	if len(doc.Root.Children) != 1 {
		t.Fatalf("expected 1 child, got %d", len(doc.Root.Children))
	}
	nl := doc.Root.Children[0]
	if nl.Type != "NotificationList" || nl.ID != "ag" {
		t.Fatalf("got %s/%s, want NotificationList/ag", nl.Type, nl.ID)
	}
	if nl.Props["ListLayout"] != "NotificationListLayoutStack" {
		t.Errorf("ListLayout: got %v want NotificationListLayoutStack", nl.Props["ListLayout"])
	}
	if nl.Props["MaxVisible"] != 2 {
		t.Errorf("MaxVisible: got %v want 2", nl.Props["MaxVisible"])
	}
	if len(nl.Children) != 2 {
		t.Fatalf("expected 2 Notice children, got %d", len(nl.Children))
	}
	for i, want := range []struct {
		id   string
		body string
		sev  string
	}{
		{"al1", "First", "NoticeWarning"},
		{"al2", "Second", "NoticeError"},
	} {
		c := nl.Children[i]
		if c.Type != "Notice" {
			t.Errorf("child %d: Type = %q, want Notice", i, c.Type)
		}
		if c.ID != want.id {
			t.Errorf("child %d: ID = %q, want %q (member ids must survive)", i, c.ID, want.id)
		}
		if c.Props["Body"] != want.body {
			t.Errorf("child %d: Body = %v, want %v", i, c.Props["Body"], want.body)
		}
		if c.Props["Severity"] != want.sev {
			t.Errorf("child %d: Severity = %v, want %v", i, c.Props["Severity"], want.sev)
		}
	}

	got := writeViaCatalog(t, doc)
	if strings.Contains(string(got), "NewAlertGroup") || strings.Contains(string(got), "NewAlert(") {
		t.Errorf("re-emit still names a retired constructor:\n%s", got)
	}
	doc2, err := ParseSource("rt.glimmer.go", got, catalog.New())
	if err != nil {
		t.Fatalf("re-ParseSource: %v", err)
	}
	if len(doc2.Root.Children) != 1 || len(doc2.Root.Children[0].Children) != 2 {
		t.Fatalf("re-parse lost the group's members: %+v", doc2.Root.Children)
	}
	if doc2.Root.Children[0].ID != "ag" ||
		doc2.Root.Children[0].Children[0].ID != "al1" ||
		doc2.Root.Children[0].Children[1].ID != "al2" {
		t.Errorf("re-parse ids drifted: %+v", doc2.Root.Children)
	}
}

// TestParseSource_SnackbarMigratesToNotificationListToasts: a floating
// confirmation is Toasts, per the KB. SnackbarLight maps to the Standard
// surface (SnackbarStandard/the default maps to Inverse, Snackbar's own
// dark bar).
func TestParseSource_SnackbarMigratesToNotificationListToasts(t *testing.T) {
	src := []byte(`package main

import (
	"github.com/ricochet2200/glimmer/layout"
)

func (rt *Rt) Build() {
	rt.SetLayout(layout.NewVerticalLayout(0))
	sb := inputs.NewSnackbar("sb", "Saved")
	sb.ActionLabel = "UNDO"
	sb.Anchor = inputs.SnackbarTopRight
	sb.Variant = inputs.SnackbarLight
	sb.AutoHideDuration = 180
	rt.AddChild(sb)
}
`)
	doc, drops, err := ParseSourceWithDrops("rt.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSourceWithDrops: %v", err)
	}
	for _, d := range drops {
		t.Errorf("unexpected drop %+v", d)
	}
	if len(doc.Root.Children) != 1 {
		t.Fatalf("expected 1 child, got %d", len(doc.Root.Children))
	}
	nl := doc.Root.Children[0]
	if nl.Type != "NotificationList" || nl.ID != "sb" {
		t.Fatalf("got %s/%s, want NotificationList/sb", nl.Type, nl.ID)
	}
	if nl.Props["ListLayout"] != "NotificationListLayoutToasts" {
		t.Errorf("ListLayout: got %v want NotificationListLayoutToasts", nl.Props["ListLayout"])
	}
	if nl.Props["Surface"] != "NoticeStandard" {
		t.Errorf("Surface: got %v want NoticeStandard (SnackbarLight)", nl.Props["Surface"])
	}
	if nl.Props["Anchor"] != "NoticeAnchorTopRight" {
		t.Errorf("Anchor: got %v want NoticeAnchorTopRight", nl.Props["Anchor"])
	}
	if nl.Props["AutoHideDuration"] != 180 {
		t.Errorf("AutoHideDuration: got %v want 180", nl.Props["AutoHideDuration"])
	}
	if len(nl.Children) != 1 {
		t.Fatalf("expected 1 notice child, got %d", len(nl.Children))
	}
	notice := nl.Children[0]
	if notice.ID != "sb_notice" {
		t.Errorf("notice ID: got %q want sb_notice", notice.ID)
	}
	if notice.Props["Body"] != "Saved" {
		t.Errorf("Body: got %v want Saved", notice.Props["Body"])
	}
	if notice.Props["ActionLabel"] != "UNDO" {
		t.Errorf("ActionLabel: got %v want UNDO", notice.Props["ActionLabel"])
	}

	got := writeViaCatalog(t, doc)
	if strings.Contains(string(got), "NewSnackbar") {
		t.Errorf("re-emit still names the retired NewSnackbar:\n%s", got)
	}
	doc2, err := ParseSource("rt.glimmer.go", got, catalog.New())
	if err != nil {
		t.Fatalf("re-ParseSource: %v", err)
	}
	if len(doc2.Root.Children) != 1 || doc2.Root.Children[0].ID != "sb" ||
		len(doc2.Root.Children[0].Children) != 1 || doc2.Root.Children[0].Children[0].ID != "sb_notice" {
		t.Errorf("re-parse drifted: %+v", doc2.Root.Children)
	}
}
