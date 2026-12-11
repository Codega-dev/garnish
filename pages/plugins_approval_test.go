package pages

import (
	"testing"
	"time"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// verdictRowRecord builds a plugins record carrying the
// trust verdict, for the headless feed.
func verdictRowRecord(id, name string, verdict string, attempts int) map[string]any {
	rec := pluginRowRecord(id, name, true)
	rec["approved"] = verdict
	rec["rejectedAttempts"] = attempts
	return rec
}

func strptr(s string) *string { return &s }

// TestRowApproved_NilReadsApproved pins the fail-open: rows from
// pre-gate servers carry no verdict and must never read unapproved.
func TestRowApproved_NilReadsApproved(t *testing.T) {
	if !rowApproved(pluginConfigRow{}) {
		t.Error("zero row must read approved")
	}
	if rowVerdict(pluginConfigRow{}) != "" {
		t.Error("zero row must carry no badge")
	}
	if !rowApproved(pluginConfigRow{Approved: strptr("approved")}) {
		t.Error("approved row must read approved")
	}
	if rowApproved(pluginConfigRow{Approved: strptr("pending")}) {
		t.Error("pending row must not read approved")
	}
	if rowApproved(pluginConfigRow{Approved: strptr("rejected")}) {
		t.Error("rejected row must not read approved")
	}
	if rowVerdict(pluginConfigRow{Approved: strptr("pending")}) != "pending" {
		t.Error("pending row must badge itself")
	}
}

// TestRowVisibleInList pins the rejected filter: rejected hides unless
// lifted, pending always shows (an unseen pending plugin can never be
// approved), and verdict-less rows always show.
func TestRowVisibleInList(t *testing.T) {
	rejected := pluginConfigRow{Approved: strptr("rejected")}
	if rowVisibleInList(rejected, false) {
		t.Error("rejected row visible with the filter down")
	}
	if !rowVisibleInList(rejected, true) {
		t.Error("rejected row hidden with the filter lifted")
	}
	pending := pluginConfigRow{Approved: strptr("pending")}
	if !rowVisibleInList(pending, false) {
		t.Error("pending row hidden — approval would be unreachable")
	}
	if !rowVisibleInList(pluginConfigRow{}, false) {
		t.Error("verdict-less row hidden — old servers would blank")
	}
}

// TestRosterIcon_VerdictMarks pins the per-state status icons: every state
// names an icon, with verdict winning over liveness.
func TestRosterIcon_VerdictMarks(t *testing.T) {
	cases := []struct {
		name string
		row  pluginConfigRow
		want string
	}{
		{"rejected", pluginConfigRow{Approved: strptr("rejected"), Connected: true}, "cancel"},
		{"pending", pluginConfigRow{Approved: strptr("pending"), Connected: true}, "pending"},
		{"disabled", pluginConfigRow{Enabled: ptrBool(false), Connected: false}, "do_not_disturb_on"},
		{"stopped", pluginConfigRow{Connected: false}, "radio_button_unchecked"},
		{"failing", pluginConfigRow{Connected: true, Status: "error"}, "warning"},
		{"running", pluginConfigRow{Connected: true}, "fiber_manual_record_fill"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := rosterIcon(tc.row); got != tc.want {
				t.Errorf("roster icon = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestRosterIconsShip pins that every name rosterIcon can return resolves in
// the default theme: a status mark that names an unknown icon would show the
// missing-icon glyph.
func TestRosterIconsShip(t *testing.T) {
	prev := theme.Active()
	t.Cleanup(func() { theme.SetTheme(prev) })
	theme.SetTheme(themes.Light())

	rows := []pluginConfigRow{
		{Approved: strptr("rejected"), Connected: true},
		{Approved: strptr("pending"), Connected: true},
		{Enabled: ptrBool(false), Connected: false},
		{Connected: false},
		{Connected: true, Status: "error"},
		{Connected: true},
	}
	seen := map[string]bool{}
	for _, row := range rows {
		seen[rosterIcon(row)] = true
	}
	if len(seen) != 6 {
		t.Fatalf("rosterIcon returns %d distinct names, want 6 (one per state): %v", len(seen), seen)
	}
	for n := range seen {
		if !theme.Active().KnownIcon(n) {
			t.Errorf("roster icon %q is not in the default theme's icon set", n)
		}
	}
}

// TestApplyRosterPage_HidesRejected pins the list/detail split: the
// rows map keeps everything (detail renders any selection), the order
// carries only what the list shows, and lifting the filter re-lists
// without a refetch.
func TestApplyRosterPage_HidesRejected(t *testing.T) {
	p := NewPlugins()
	p.applyRosterPage(data.Page[data.Row]{Items: pluginTestPage(
		data.Row{Record: verdictRowRecord("id-ok", "ok", "approved", 0)},
		data.Row{Record: verdictRowRecord("id-new", "new", "pending", 0)},
		data.Row{Record: verdictRowRecord("id-bad", "bad", "rejected", 3)},
	), Total: 3})
	if len(p.rows) != 3 {
		t.Fatalf("rows=%d, want all three kept for detail", len(p.rows))
	}
	if len(p.order) != 2 {
		t.Fatalf("order=%v, want the rejected row hidden", p.order)
	}
	if p.selected != "id-ok" {
		t.Errorf("selected = %q, want the first visible row", p.selected)
	}
	// The hidden selection still renders: rejecting the selected plugin
	// must not lose its detail (and its Approve button).
	p.selectPlugin("id-bad")
	if p.detRow.Name != "bad" {
		t.Errorf("detRow = %q, want the hidden selection's detail", p.detRow.Name)
	}
	p.SetShowRejected(true)
	if len(p.order) != 3 {
		t.Fatalf("order=%v after lifting, want all three without refetch", p.order)
	}
	p.SetShowRejected(false)
	if len(p.order) != 2 {
		t.Fatalf("order=%v after re-hiding, want two", p.order)
	}
}

// TestCardStatusLine_VerdictBanners pins the detail banners: rejected
// names the refusal plus the quiet-counter depth, pending names the
// wait. Approved rows keep the historical lines.
func TestCardStatusLine_VerdictBanners(t *testing.T) {
	now := time.Now()
	attempts := 3
	rejected := pluginConfigRow{Name: "bad", Approved: strptr("rejected"), RejectedAttempts: &attempts}
	line := cardStatusLine(rejected, now)
	if line == "" || !containsStr(line, "Rejected") || !containsStr(line, "3") {
		t.Errorf("rejected banner = %q, want verdict plus attempt count", line)
	}
	pending := pluginConfigRow{Name: "new", Approved: strptr("pending")}
	if line := cardStatusLine(pending, now); !containsStr(line, "Awaiting") {
		t.Errorf("pending banner = %q, want the wait named", line)
	}
	disabled := pluginConfigRow{Name: "off", Enabled: ptrBool(false)}
	if line := cardStatusLine(disabled, now); !containsStr(line, "Disabled") || !containsStr(line, "until enabled") || containsStr(line, "Awaiting") {
		t.Errorf("disabled banner = %q, want the switch named", line)
	}
	live := pluginConfigRow{Name: "ok", Connected: true, Enabled: ptrBool(true)}
	if line := cardStatusLine(live, now); line != "" {
		t.Errorf("approved+connected+enabled banner = %q, want empty", line)
	}
	if title := configCardTitle(rejected); !containsStr(title, "rejected") {
		t.Errorf("rejected title = %q, want the verdict in the headline", title)
	}
}

func containsStr(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

// TestTreeVerdictFilter_ActivatesWhenProjectable pins the Tree1 hook:
// the designer Tree1 dataset now always projects the verdict field, so
// the hide-rejected rule is active from the start and the toggle lifts
// it.
func TestTreeVerdictFilter_ActivatesWhenProjectable(t *testing.T) {
	p := NewPlugins()
	p.syncTreeVerdictFilter()
	if conds := treeVerdictConditionals(p); len(conds) != 1 {
		t.Fatalf("conditionals with the built-in projection = %v, want the hide-rejected rule", conds)
	}
	p.SetShowRejected(true)
	if conds := treeVerdictConditionals(p); len(conds) != 0 {
		t.Errorf("conditionals with the filter lifted = %v, want none", conds)
	}
	p.SetShowRejected(false)
	if conds := treeVerdictConditionals(p); len(conds) != 1 {
		t.Errorf("conditionals with the filter re-applied = %v, want the hide-rejected rule", conds)
	}
}

func treeVerdictConditionals(p *Plugins) []string {
	tree, ok := core.FindByID(p, "Tree1").(*inputs.Tree)
	if !ok || tree == nil {
		return nil
	}
	var out []string
	for _, c := range tree.RowConditionals("RowVisible") {
		out = append(out, c.When+"="+c.Value)
	}
	return out
}
