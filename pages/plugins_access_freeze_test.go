package pages

import (
	"encoding/json"
	"fmt"
	"image"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/garnish/app/server/pluginadmin"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// mciConfigFieldCount is how many settings mci's live describe declares
// (its Configure tab read "Configure 88" when the page froze).
const mciConfigFieldCount = 88

// mciTemplates is mci's declaredRoles the way omni serves the jsonb column:
// structured JSON, two templates with a few dozen grants each.
func mciTemplates() []map[string]any {
	mk := func(name string, n int) map[string]any {
		grants := make([]map[string]any, 0, n)
		for i := 0; i < n; i++ {
			grants = append(grants, map[string]any{"resource": fmt.Sprintf("mci_Table%02d", i), "action": "read"})
		}
		return map[string]any{"name": name, "grants": grants}
	}
	return []map[string]any{mk("mci_user", 63), mk("mci_executor", 50)}
}

// mciDescribe is mci's live config describe: every field documented with a
// sentence, which the Configure form shows as the field's helper text.
func mciDescribe() pluginadmin.PluginConfigDescribe {
	d := pluginadmin.PluginConfigDescribe{Values: map[string]any{}}
	for i := 0; i < mciConfigFieldCount; i++ {
		d.Fields = append(d.Fields, pluginadmin.PluginConfigField{
			Name:  fmt.Sprintf("setting_%02d", i),
			Label: fmt.Sprintf("Setting %d", i),
			Type:  "string",
			Doc: fmt.Sprintf("Setting %d: how long the executor waits for a plan run's gate "+
				"before it marks the run failed and frees its worktree for the next plan", i),
		})
	}
	return d
}

// accessFakeServer answers the roster, mci's live config describe, and the
// access summary queries with mci-like data.
func accessFakeServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/plugin/mci.config.describe" {
			_ = json.NewEncoder(w).Encode(mciDescribe())
			return
		}
		body, _ := io.ReadAll(r.Body)
		var req struct {
			Query string `json:"query"`
		}
		_ = json.Unmarshal(body, &req)
		q := req.Query
		var resp any
		switch {
		case strings.Contains(q, "declaredRoles"):
			resp = map[string]any{"data": map[string]any{"plugins": []any{map[string]any{
				"name": "mci", "status": "needs-schema", "statusMessage": "",
				"declaredPermissions": nil, "declaredRoles": mciTemplates(),
			}}}}
		case strings.Contains(q, "groupRoles"):
			resp = map[string]any{"data": map[string]any{"groupRoles": []any{map[string]any{"id": "role-1"}}}}
		case strings.Contains(q, "rolePermissions"):
			resp = map[string]any{"data": map[string]any{"rolePermissions": []any{}}}
		case strings.Contains(q, "plugins"):
			rows := []any{}
			for i, n := range []string{"ears", "mci", "training", "wiki"} {
				rows = append(rows, map[string]any{
					"id": fmt.Sprintf("id-%d", i), "name": n, "version": "0.2.0",
					"connected": true, "approved": "approved", "enabled": true,
					"status": "ready", "statusMessage": "",
					"lastSeenAt": time.Now().UTC().Format(time.RFC3339),
				})
			}
			resp = map[string]any{"data": map[string]any{"plugins": rows}}
		default:
			resp = map[string]any{"data": map[string]any{}}
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	t.Cleanup(srv.Close)
	return srv
}

// helperFields counts the config fields under w. The Configure form now uses a
// PropertyGrid (no per-field helper text); count grid source rows instead.
func helperFields(w core.Widget) int {
	if w == nil {
		return 0
	}
	if g, ok := w.(*inputs.PropertyGrid); ok {
		n := 0
		if src := g.Source(); src != nil {
			src.Page("", 0, 0, func(page data.Page[inputs.PropertyRow], err error) {
				if err == nil {
					n = len(page.Items)
				}
			})
		}
		return n
	}
	n := 0
	children := w.Children()
	if owner, ok := w.(core.AllChildrenOwner); ok {
		children = owner.AllChildren()
	}
	for _, c := range children {
		n += helperFields(c)
	}
	return n
}

// TestPluginsTabs_SwitchWithMciSelectedFinishes is the regression for the
// Plugins page freezing on a tab click (2026-11-21). With mci picked, its
// live describe mounts an 88-field Configure form with a sentence of helper
// text per field, and the Access tab fills through the real summary fetch.
// Every tab switch after that ran a layout pass that took minutes (glimmer's
// TextInput helper wrap shaped a fresh substring per rune). Each tab must
// open, updating, laying out and drawing a frame at a time, well inside the
// deadline — and the Access tab must show what the fetch returned.
//
// Two tiers. The full tier switches every tab. Under -short it is skipped and
// TestPluginsTabs_RepresentativeSwitchFinishes is the stand-in: the same
// journey with every other tab switched.
func TestPluginsTabs_SwitchWithMciSelectedFinishes(t *testing.T) {
	if testing.Short() {
		t.Skip("TestPluginsTabs_SwitchWithMciSelectedFinishes switches every plugin tab with mci selected and is full-tier only; " +
			"under -short TestPluginsTabs_RepresentativeSwitchFinishes keeps the promise: the same freeze context " +
			"(roster fetch, 88-field Configure form, Access fetch), every other tab switched — Access, Configure " +
			"and About at the current five — the same per-tab frames and the same Access assertions")
	}
	pluginsTabSwitchJourney(t, 1)
}

// TestPluginsTabs_RepresentativeSwitchFinishes is the -short stand-in of
// TestPluginsTabs_SwitchWithMciSelectedFinishes: the same mci-selected freeze
// journey with the tab loop stepping by two, so a representative few of the
// tabs still prove every switch after the selection lays out in time.
func TestPluginsTabs_RepresentativeSwitchFinishes(t *testing.T) {
	pluginsTabSwitchJourney(t, 2)
}

// pluginsTabSwitchJourney runs the freeze regression journey with the tab loop
// stepping by tabStep indices: pick mci in the roster, wait for its Configure
// form and the Access fetch, then switch tabs from Access back toward About,
// three frames per tab. tabStep 1 switches every tab; 2 switches every other.
func pluginsTabSwitchJourney(t *testing.T, tabStep int) {
	theme.SetTheme(themes.Light())
	srv := accessFakeServer(t)
	pointSettingsAt(t, srv.URL)
	p := NewPlugins()
	mw := newTestWindow(t, p)
	const w, h = 1400, 1010
	surf := canvas.NewCPUSurface(w, h)
	frame := func() {
		mw.UpdateRoot()
		mw.MeasureAndLayout(w, h)
		surf.FillRect(image.Rect(0, 0, w, h), theme.Active().Tokens.Surface)
		mw.DrawSurface(surf)
	}
	tree, _ := core.FindByID(p, "Tree1").(*inputs.Tree)
	tabs, _ := core.FindByID(p, "pluginTabs").(*inputs.TabView)
	if tree == nil || tabs == nil {
		t.Fatal("no Tree1 / pluginTabs")
	}
	// settle runs frames until cond holds, giving up at the deadline.
	settle := func(what string, cond func() bool) bool {
		deadline := time.Now().Add(20 * time.Second)
		for !cond() {
			if time.Now().After(deadline) {
				t.Errorf("%s: not reached in 20s", what)
				return false
			}
			frame()
			time.Sleep(10 * time.Millisecond)
		}
		return true
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		if tree.OnAppear != nil {
			tree.OnAppear() // what the window does when the roster first shows
		}
		var mci *inputs.TreeNode
		if !settle("mci in the roster", func() bool {
			for _, n := range tree.VisibleNodes() {
				if n.Record["name"] == "mci" {
					mci = n
				}
			}
			return mci != nil
		}) {
			return
		}
		// A row click: the Tree selects the row and RowClicked carries its
		// key to selectPlugin.
		tree.Select(mci)
		key := tree.SelectedRowKey()
		p.selectPlugin(key)
		status, _ := core.FindByID(p, "accessStatus").(*inputs.Label)
		templates, _ := core.FindByID(p, "accessTemplates").(*inputs.Label)
		enable, _ := core.FindByID(p, "enableGroupBtn").(*inputs.Button)
		if !settle("mci's Configure form and Access tab", func() bool {
			return helperFields(p.detForm) == mciConfigFieldCount &&
				templates != nil && strings.Contains(templates.Text, "mci_user")
		}) {
			return
		}
		for idx := tabs.RailLen() - 1; idx >= 0; idx -= tabStep { // Access first, stepping back toward About
			tabs.Select(idx)
			for i := 0; i < 3; i++ {
				frame()
			}
		}
		if status == nil || !strings.HasPrefix(status.Text, "needs-schema") || !status.Base().IsVisible() {
			t.Errorf("accessStatus = %+v, want mci's needs-schema line showing", status)
		}
		if enable == nil || !enable.Base().IsVisible() {
			t.Error("Enable for group is hidden for a plugin that ships role templates")
		}
	}()
	select {
	case <-done:
	case <-time.After(60 * time.Second):
		t.Fatal("switching the Plugins tabs with mci selected did not finish in 60s")
	}
}
