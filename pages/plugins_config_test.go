package pages

import (
	"encoding/json"
	"testing"
	"time"

	"example.com/garnish/app/models"
	"example.com/garnish/app/models/datasetio"
	"example.com/garnish/app/ops"
	"example.com/garnish/app/server/pluginadmin"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// The designer-owned Tree1 replaces the registrations list: the roster
// dataset query still declares what it shows.
func TestPluginsRosterSectionExists(t *testing.T) {
	p := NewPlugins()
	if _, ok := core.FindByID(p, "Tree1").(*inputs.Tree); !ok {
		t.Error("the plugins page has no roster tree")
	}
	op, ok := PluginsRosterDataset.Op.(ops.TableQuery)
	if !ok || op.Field != "plugins" {
		t.Errorf("roster dataset queries %v, want plugins", PluginsRosterDataset.Op)
	}
}

// deliverRow stamps one roster row the way the bound container would: a
// fresh template instance plus one delivery. Tests drive selection
// explicitly afterwards.
func deliverRow(p *Plugins, record map[string]any) {
	rr := p.newRosterRow()
	p.applyRosterRow(rr, data.Row{Record: record})
}

// TestApplyRosterRow_PinsRowContent pins selection and detail seeding: the
// first delivery auto-selects into the detail, the cached schema seeds the
// Configure form read-only with a counted tab, and the activity line names
// the plugin. Title, banner and lifecycle buttons live in the designer
// tree now, not in code.
func TestApplyRosterRow_PinsRowContent(t *testing.T) {
	p := NewPlugins()
	deliverRow(p, map[string]any{
		"name": "ears", "version": "0.1.0", "connected": true,
		"status": "needs-configuration", "statusMessage": "EARS_MODEL_DIR is not set",
		"configSchema": `[{"name":"EARS_MODEL_DIR","label":"Model directory","type":"string","required":true,"restartRequired":true}]`,
		"config":       map[string]any{"EARS_MODEL_DIR": ""},
	})

	if p.selected != "ears" {
		t.Fatalf("selected = %q, want the first delivery auto-selected", p.selected)
	}
	theme.SetTheme(themes.Light())
	p.detForm.Measure(render.Constraints{MaxW: 900, MaxH: 900})
	p.detForm.Layout(render.Rect{W: 900, H: 900})
	if _, ok := core.FindByID(p.detForm, p.detForm.ID()+"-grid-EARS_MODEL_DIR-val").(*inputs.Label); !ok {
		t.Error("cached form should render read-only values")
	}
	if p.detTabs.TabHidden(configureTab) {
		t.Error("one-field schema should keep the Configure tab")
	}
	if want := "Activity for ears is not served by this plugin version."; p.activityMsg.Text != want {
		t.Errorf("activity line = %q, want %q", p.activityMsg.Text, want)
	}

	// An offline plugin keeps the cached form read-only; a schema-less one
	// drops the Configure tab instead of showing it empty.
	deliverRow(p, map[string]any{
		"name": "wiki", "version": "0.1.0", "connected": false, "status": "ready",
	})
	p.selectPlugin("wiki")
	if p.selected != "wiki" {
		t.Fatalf("selected = %q, want wiki", p.selected)
	}
	if !p.detTabs.TabHidden(configureTab) {
		t.Error("schemaless plugin should lose the Configure tab, not show it empty")
	}
	if want := "Activity for wiki is not served by this plugin version."; p.activityMsg.Text != want {
		t.Errorf("activity line = %q, want %q", p.activityMsg.Text, want)
	}

	// A disabled plugin still selects and narrates.
	deliverRow(p, map[string]any{
		"name": "git", "version": "1.2.3", "connected": true, "enabled": false, "status": "ready",
	})
	p.selectPlugin("git")
	if p.selected != "git" {
		t.Fatalf("selected = %q, want git", p.selected)
	}

	// A nameless row carries no routable identity and changes nothing.
	n := len(p.order)
	sel := p.selected
	deliverRow(p, map[string]any{"version": "9.9.9"})
	if p.selected != sel {
		t.Errorf("nameless row moved selection to %q", p.selected)
	}
	if len(p.order) != n {
		t.Errorf("nameless row grew the roster to %d rows", len(p.order))
	}
}

// TestCardStatusLine_StaleBanner pins the relay About board's staleness
// rule: a stopped-but-wanted plugin banners how long it has been down with
// cached values, keeping the server's message behind it; live and
// disabled plugins show the message (or nothing) with no banner. The line
// itself is a pure helper; the designer tree decides where it shows.
func TestCardStatusLine_StaleBanner(t *testing.T) {
	now := time.Now()
	stale := pluginConfigRow{
		Name: "relay", Version: "0.5.1", Connected: false,
		Status: "ready", StatusMessage: "exited cleanly",
		LastSeenAt: now.Add(-(2*time.Hour + 14*time.Minute)).UTC().Format(time.RFC3339),
	}
	if want := "Stopped 2 h 14 m ago — showing cached values. exited cleanly"; cardStatusLine(stale, now) != want {
		t.Errorf("stale banner = %q, want %q", cardStatusLine(stale, now), want)
	}

	// No parseable heartbeat still banners, without an age.
	ageless := pluginConfigRow{Name: "relay", Version: "0.5.1", Connected: false, Status: "ready"}
	if want := "Stopped — showing cached values."; cardStatusLine(ageless, now) != want {
		t.Errorf("ageless banner = %q, want %q", cardStatusLine(ageless, now), want)
	}

	// Disabled still wins over the stale banner, now with its own line.
	off := pluginConfigRow{
		Name: "relay", Version: "0.5.1", Connected: false, Enabled: ptrBool(false),
		Status: "ready", StatusMessage: "switched off",
		LastSeenAt: now.Add(-time.Hour).UTC().Format(time.RFC3339),
	}
	want := "Disabled by the operator — approved, but receiving no work until enabled. switched off"
	if got := cardStatusLine(off, now); got != want {
		t.Errorf("disabled message = %q, want %q", got, want)
	}
}

// TestCardRowFromRecord_DecodesDeliveredRows: the Record carries the decoded
// GraphQL node, so every projected column lands on its tag — text columns
// as strings, jsonb columns as objects.
func TestCardRowFromRecord_DecodesDeliveredRows(t *testing.T) {
	row := cardRowFromRecord(map[string]any{
		"name": "ears", "connected": true,
		"configSchema": `[{"name":"A"}]`,
		"config":       map[string]any{"A": "b"},
	})
	if row.Name != "ears" || !row.Connected {
		t.Errorf("row = %+v, want ears/connected", row)
	}
	fields, values, _ := parseCachedConfig(row)
	if len(fields) != 1 || fields[0].Name != "A" {
		t.Errorf("quoted schema did not decode: %s", string(row.ConfigSchema))
	}
	if values["A"] != "b" {
		t.Errorf("object config did not decode: %v", values)
	}
	if got := cardRowFromRecord(nil); got.Name != "" {
		t.Errorf("nil record decoded to %+v, want empty", got)
	}
}

// TestPluginCardTitle_Registered: the title helper is published to the
// value-function registry (columns in, string out) so both Configure
// dialogs offer it for Accordion titles — the explicit-seeding half of
// function discovery, alongside the designer's AST scan.
func TestPluginCardTitle_Registered(t *testing.T) {
	def := datasetio.LookupFunc("pluginCardTitle")
	if def == nil {
		t.Fatal("pluginCardTitle not registered")
	}
	if def.Returns != "string" || len(def.Args) != 6 {
		t.Errorf("definition = %+v, want (string,string,bool,string,string,bool) → string", def)
	}
	got, err := datasetio.InvokeCall(
		&models.FuncCall{Func: "pluginCardTitle", Args: []string{"name", "version", "connected", "status", "lastSeenAt", "enabled"}},
		map[string]any{"name": "mci", "version": "1.0", "connected": true, "status": "ready", "lastSeenAt": "", "enabled": true},
	)
	if err != nil {
		t.Fatalf("InvokeCall: %v", err)
	}
	if got != "mci 1.0 — connected" {
		t.Errorf("invoked title = %q", got)
	}
	off, err := datasetio.InvokeCall(
		&models.FuncCall{Func: "pluginCardTitle", Args: []string{"name", "version", "connected", "status", "lastSeenAt", "enabled"}},
		map[string]any{"name": "mci", "version": "1.0", "connected": true, "status": "ready", "lastSeenAt": "", "enabled": false},
	)
	if err != nil {
		t.Fatalf("InvokeCall disabled: %v", err)
	}
	if off != "mci 1.0 — disabled" {
		t.Errorf("disabled title = %q", off)
	}
}

// TestPluginLive_HeartbeatOverridesStaleFlag: a fresh heartbeat reads live
// despite connected=false (the server's socket flag observably lags
// exclusive handlers still routing); a stale one stays offline; garbage
// timestamps fall back to the flag.
func TestPluginLive_HeartbeatOverridesStaleFlag(t *testing.T) {
	now := time.Now()
	fresh := pluginConfigRow{Connected: false, LastSeenAt: now.Add(-10 * time.Second).UTC().Format(time.RFC3339)}
	if !pluginLive(fresh, now) {
		t.Error("fresh heartbeat with a closed socket should read live")
	}
	stale := pluginConfigRow{Connected: false, LastSeenAt: now.Add(-time.Hour).UTC().Format(time.RFC3339)}
	if pluginLive(stale, now) {
		t.Error("hour-old heartbeat should read offline")
	}
	if !pluginLive(pluginConfigRow{Connected: true}, now) {
		t.Error("connected flag should read live with no timestamp")
	}
	if pluginLive(pluginConfigRow{Connected: false, LastSeenAt: "not-a-time"}, now) {
		t.Error("garbage timestamp should fall back to the flag")
	}
	if pluginLive(pluginConfigRow{}, now) {
		t.Error("empty row should read offline")
	}
}

// TestCardRowFromRecord_NormalizesLiveness: decode folds heartbeat
// freshness into Connected, so titles, Restart, and live describe downstream
// share one effective state.
func TestCardRowFromRecord_NormalizesLiveness(t *testing.T) {
	now := time.Now().UTC().Format(time.RFC3339)
	row := cardRowFromRecord(map[string]any{
		"name": "mci", "connected": false, "status": "ready", "lastSeenAt": now,
	})
	if !row.Connected {
		t.Error("fresh row should decode connected")
	}
	if got := configCardTitle(row); got != "mci — connected" {
		t.Errorf("title = %q", got)
	}
	old := cardRowFromRecord(map[string]any{
		"name": "wiki", "connected": false, "lastSeenAt": "2026-08-13T00:29:09Z",
	})
	if old.Connected {
		t.Error("stale row should stay offline")
	}
}

func TestConfigCardTitle_States(t *testing.T) {
	ready := pluginConfigRow{Name: "git", Version: "1.2.3", Connected: true, Status: "ready"}
	if got := configCardTitle(ready); got != "git 1.2.3 — connected" {
		t.Errorf("ready title = %q", got)
	}
	needs := pluginConfigRow{Name: "ears", Connected: true, Status: "needs-configuration"}
	if got := configCardTitle(needs); got != "ears — needs-configuration" {
		t.Errorf("unconfigured title = %q", got)
	}
	down := pluginConfigRow{Name: "wiki", Version: "0.1.0", Connected: false, Status: "ready"}
	if got := configCardTitle(down); got != "wiki 0.1.0 — offline" {
		t.Errorf("offline title = %q", got)
	}
	// Rows without the column (old servers) read enabled; the switch only
	// headlines when the server actually said disabled.
	if !rowEnabled(pluginConfigRow{}) || !rowEnabled(boolRow(true)) {
		t.Error("nil or true Enabled should read enabled")
	}
	if rowEnabled(boolRow(false)) {
		t.Error("false Enabled should read disabled")
	}
	off := pluginConfigRow{Name: "git", Version: "1.2.3", Connected: true, Status: "ready", Enabled: ptrBool(false)}
	if got := configCardTitle(off); got != "git 1.2.3 — disabled" {
		t.Errorf("disabled title = %q, want the switch to win over liveness", got)
	}
}

// boolRow builds the Enabled pointer a decoded row carries.
func boolRow(v bool) pluginConfigRow {
	return pluginConfigRow{Enabled: ptrBool(v)}
}

func ptrBool(v bool) *bool { return &v }

// TestCardRowFromRecord_EnabledSwitch: the switch decodes from the gated
// column when projected and stays nil (reads enabled) when it is not.
func TestCardRowFromRecord_EnabledSwitch(t *testing.T) {
	off := cardRowFromRecord(map[string]any{"name": "git", "enabled": false})
	if off.Enabled == nil || *off.Enabled {
		t.Errorf("enabled decoded as %v, want false", off.Enabled)
	}
	if got := configCardTitle(off); got != "git — disabled" {
		t.Errorf("title = %q", got)
	}
	legacy := cardRowFromRecord(map[string]any{"name": "git"})
	if legacy.Enabled != nil {
		t.Errorf("unprojected column decoded as %v, want nil (reads enabled)", legacy.Enabled)
	}
}

// TestNormalizeJSON_ToleratesBothShapes: text columns surface quoted, jsonb
// surfaces raw — the form must read either.
func TestNormalizeJSON_ToleratesBothShapes(t *testing.T) {
	quoted := normalizeJSON(json.RawMessage(`"[{\"name\":\"A\"}]"`))
	var fields []pluginadmin.PluginConfigField
	if err := json.Unmarshal(quoted, &fields); err != nil || len(fields) != 1 || fields[0].Name != "A" {
		t.Errorf("quoted schema did not decode: %q / %v", quoted, err)
	}
	raw := normalizeJSON(json.RawMessage(`{"A":"b"}`))
	var values map[string]any
	if err := json.Unmarshal(raw, &values); err != nil || values["A"] != "b" {
		t.Errorf("raw object did not decode: %q / %v", raw, err)
	}
	if normalizeJSON(nil) != nil || normalizeJSON(json.RawMessage(`null`)) != nil {
		t.Error("empty columns should read as absent")
	}
}

// TestUnconfiguredStatus_NamesReason pins the connected-but-handlerless
// banner: a live plugin with no config handler is needs-configuration,
// not offline, and the row's own reason names the missing value.
func TestUnconfiguredStatus_NamesReason(t *testing.T) {
	for _, tc := range []struct {
		name string
		row  pluginConfigRow
		want string
	}{
		{"reason quoted", pluginConfigRow{Status: "needs-configuration", StatusMessage: "GIT_REPO_URL is required"},
			"Needs configuration — cached values. GIT_REPO_URL is required"},
		{"status only", pluginConfigRow{Status: "needs-configuration"},
			"Needs configuration (needs-configuration) — cached values."},
		{"ready is generic", pluginConfigRow{Status: "ready"},
			"Plugin has no live configuration — cached values."},
		{"empty is generic", pluginConfigRow{},
			"Plugin has no live configuration — cached values."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := unconfiguredStatus(tc.row); got != tc.want {
				t.Errorf("unconfiguredStatus = %q, want %q", got, tc.want)
			}
		})
	}
}
