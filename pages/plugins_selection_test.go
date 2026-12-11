package pages

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/server/gqlsource"
	"github.com/ricochet2200/glimmer/data"
)

// pluginRowRecord builds a minimal plugins record for the
// headless feed: the fields cardRowFromRecord decodes, keyed by row id
// the way the query builder always projects it.
func pluginRowRecord(id, name string, enabled bool) map[string]any {
	return map[string]any{
		"id": id, "name": name, "version": "0.2.0",
		"connected": true, "enabled": enabled,
		"status": "ready", "statusMessage": "",
		"lastSeenAt": time.Now().UTC().Format(time.RFC3339),
	}
}

func pluginTestPage(rows ...data.Row) []data.Row { return rows }

// TestSelectPlugin_RecordsSelectionBeforeRowDelivery is the reported bug
// in miniature: a Tree click racing the first fetch must still count.
// selectPlugin used to drop any id missing from p.rows — and with the
// designer Tree1 replacing the stamped roster, rows is empty until the
// headless feed lands, so every click died here and no action (notably
// the Enabled toggle) ever reached the server.
func TestSelectPlugin_RecordsSelectionBeforeRowDelivery(t *testing.T) {
	p := NewPlugins()
	if p.selected != "" {
		t.Fatalf("selected = %q, want empty before any click", p.selected)
	}
	p.selectPlugin("id-ears")
	if p.selected != "id-ears" {
		t.Fatalf("selected = %q, want the clicked row id even with no rows yet", p.selected)
	}
}

// TestApplyRosterPage_FeedPopulatesRows pins the headless feed: one
// delivered page fills rows/order keyed by row id and auto-selects the
// first arrival, the shape reloadRosterRows drives on every change.
func TestApplyRosterPage_FeedPopulatesRows(t *testing.T) {
	p := NewPlugins()
	p.applyRosterPage(data.Page[data.Row]{Items: pluginTestPage(
		data.Row{Record: pluginRowRecord("id-ears", "ears", true)},
		data.Row{Record: pluginRowRecord("id-wiki", "wiki", true)},
	), Total: 2})
	if len(p.rows) != 2 || len(p.order) != 2 {
		t.Fatalf("rows=%d order=%v, want both deliveries recorded", len(p.rows), p.order)
	}
	if p.selected != "id-ears" {
		t.Errorf("selected = %q, want the first arrival auto-selected", p.selected)
	}
	if p.detRow.Name != "ears" {
		t.Errorf("detRow = %q, want the detail rendered for the selection", p.detRow.Name)
	}
}

// TestSelectPlugin_RendersWhenRowArrives pins the ordering race the
// other way: a click lands first, the row second, and the detail must
// render for the clicked row — not get hijacked by the auto-select-first
// rule.
func TestSelectPlugin_RendersWhenRowArrives(t *testing.T) {
	p := NewPlugins()
	p.selectPlugin("id-ears")
	p.applyRosterPage(data.Page[data.Row]{Items: pluginTestPage(
		data.Row{Record: pluginRowRecord("id-wiki", "wiki", true)},
		data.Row{Record: pluginRowRecord("id-ears", "ears", true)},
	), Total: 2})
	if p.selected != "id-ears" {
		t.Errorf("selected = %q, want the earlier click to stick", p.selected)
	}
	if p.detRow.Name != "ears" {
		t.Errorf("detRow = %q, want the detail for the clicked row", p.detRow.Name)
	}
}

// TestApplyRosterPage_DropsVanishedReselects pins removal: a plugin
// leaving the roster is pruned, and a selection pointing at it falls
// back to the first survivor instead of a ghost row.
func TestApplyRosterPage_DropsVanishedReselects(t *testing.T) {
	p := NewPlugins()
	p.applyRosterPage(data.Page[data.Row]{Items: pluginTestPage(
		data.Row{Record: pluginRowRecord("id-ears", "ears", true)},
		data.Row{Record: pluginRowRecord("id-wiki", "wiki", true)},
	), Total: 2})
	p.selectPlugin("id-ears")
	p.applyRosterPage(data.Page[data.Row]{Items: pluginTestPage(
		data.Row{Record: pluginRowRecord("id-wiki", "wiki", true)},
	), Total: 1})
	if _, ok := p.rows["id-ears"]; ok {
		t.Errorf("ears still recorded after leaving the roster")
	}
	if p.selected != "id-wiki" {
		t.Errorf("selected = %q, want the first survivor", p.selected)
	}
}

// TestEnabledBox_FollowsSelection pins the switch sync the repro ends
// on: selecting an enabled plugin checks the box, a disabled one clears
// it — so what the user sees is always the server's switch.
func TestEnabledBox_FollowsSelection(t *testing.T) {
	p := NewPlugins()
	if p.enabledBox == nil {
		t.Fatal("no Checkbox1 in the tree")
	}
	p.applyRosterPage(data.Page[data.Row]{Items: pluginTestPage(
		data.Row{Record: pluginRowRecord("id-ears", "ears", true)},
		data.Row{Record: pluginRowRecord("id-git", "git", false)},
	), Total: 2})
	p.selectPlugin("id-ears")
	if got := p.enabledBox.SelectedIndexes(); len(got) != 1 || got[0] != 0 {
		t.Errorf("box selection = %v after selecting enabled ears, want [0]", got)
	}
	p.selectPlugin("id-git")
	if got := p.enabledBox.SelectedIndexes(); len(got) != 0 {
		t.Errorf("box selection = %v after selecting disabled git, want []", got)
	}
}

// TestToggle_DisableReachesServerAndPersists is the reported repro
// end to end minus the live subscription: select ears, uncheck Enabled,
// and the page must POST the disable for the row id (not swallow it on
// an empty selection); reselecting after the updated row delivers must
// leave the box off. The server half runs here as a fake; the
// subscription half is pluginadmin's tested territory plus the live
// disable calls already made against real servers.
func TestToggle_DisableReachesServerAndPersists(t *testing.T) {
	var mu sync.Mutex
	var disabled []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/plugins/disable" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{}`))
			return
		}
		body, _ := io.ReadAll(r.Body)
		var req struct {
			ID string `json:"id"`
		}
		_ = json.Unmarshal(body, &req)
		mu.Lock()
		disabled = append(disabled, req.ID)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"enabled":false,"stopped":false}`))
	}))
	t.Cleanup(srv.Close)
	pointSettingsAt(t, srv.URL)

	p := NewPlugins()
	p.applyRosterPage(data.Page[data.Row]{Items: pluginTestPage(
		data.Row{Record: pluginRowRecord("id-ears", "ears", true)},
		data.Row{Record: pluginRowRecord("id-wiki", "wiki", true)},
	), Total: 2})
	p.selectPlugin("id-ears")

	// The user unchecks: replicate the post-click widget state (Changed
	// publishes after applyClick updates it), then invoke exactly what
	// the designer wire calls.
	p.enabledBox.SetChecked(false)
	p.toggleSelectedPluginEnabled()

	deadline := time.Now().Add(10 * time.Second)
	for {
		p.drain()
		mu.Lock()
		n := len(disabled)
		mu.Unlock()
		if n >= 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("disable never reached the server — the toggle died in page code (selected=%q)", p.selected)
		}
		time.Sleep(10 * time.Millisecond)
	}
	mu.Lock()
	got := append([]string(nil), disabled...)
	mu.Unlock()
	if len(got) != 1 || got[0] != "id-ears" {
		t.Fatalf("server disabled %v, want exactly [id-ears]", got)
	}
	if p.alert != nil && p.alert.Open {
		t.Errorf("alert strip is up after a successful disable: %q", p.alert.BodyText())
	}

	// Steps 4-6: away and back after the updated row delivers.
	p.applyRosterPage(data.Page[data.Row]{Items: pluginTestPage(
		data.Row{Record: pluginRowRecord("id-ears", "ears", false)},
		data.Row{Record: pluginRowRecord("id-wiki", "wiki", true)},
	), Total: 2})
	p.selectPlugin("id-wiki")
	p.selectPlugin("id-ears")
	if sel := p.enabledBox.SelectedIndexes(); len(sel) != 0 {
		t.Errorf("box = %v after reselecting disabled ears, want unchecked", sel)
	}
}

// pointSettingsAt aims appsettings at srv like useFakeOmni does, without
// needing the schema-mock server.
func pointSettingsAt(t *testing.T, url string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
	body, err := json.Marshal(map[string]string{
		"serverURL":       url + "/query",
		"apiKey":          "test-token",
	})
	if err != nil {
		t.Fatal(err)
	}
	cfgDir := filepath.Join(dir, "garnish")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "settings.json"), body, 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestTreeSelectionWire_ConfiguredInGlimmer pins the trigger side in the
// designer where it belongs: Tree1.RowClicked carries the row key — the
// registration uuid the query builder always projects — straight into
// selectPlugin. Code never subscribes to Tree1 (dual-wiring would flag
// it) — the wire is the selection's only owner.
func TestTreeSelectionWire_ConfiguredInGlimmer(t *testing.T) {
	doc, err := goread.ParseLenient("plugins.glimmer.go", catalog.New())
	if err != nil {
		t.Fatalf("parse plugins page: %v", err)
	}
	for _, w := range doc.Wires {
		if w.SenderID != "Tree1" || w.SignalName != "RowClicked" || w.Method != "selectPlugin" {
			continue
		}
		for _, a := range w.Args {
			if a.FromSignal && a.FromSignalField == "Key" {
				return
			}
		}
		t.Fatalf("selectPlugin wire carries no Key projection: %+v", w.Args)
	}
	t.Fatal("no Tree1.RowClicked -> selectPlugin wire in the designer doc")
}

// TestSelectPlugin_RefreshesHeadlessRow pins the click-to-fresh-detail
// path: selecting re-fetches the headless roster (which no container
// pumps on selection) so the detail never sits on a stale delivery while
// the separately-bound tree moved on. The fake fails every fetch, proving
// the fetch fires without disturbing the click: a failed refresh must
// never break selection.
func TestSelectPlugin_RefreshesHeadlessRow(t *testing.T) {
	var mu sync.Mutex
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		hits++
		mu.Unlock()
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)

	p := NewPlugins()
	p.applyRosterPage(data.Page[data.Row]{Items: pluginTestPage(
		data.Row{Record: pluginRowRecord("id-ears", "ears", true)},
	), Total: 1})
	p.rosterSrc = gqlsource.NewFromDataset(srv.URL, "test",
		PluginsRosterDataset, gqlsource.FieldsFromNames(PluginsRosterDataset.Fields()))
	p.rosterSrc.Activate()
	p.selectPlugin("id-ears")
	if p.selected != "id-ears" {
		t.Fatalf("selected = %q, want the click recorded", p.selected)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		mu.Lock()
		h := hits
		mu.Unlock()
		if h > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("selecting never re-fetched the headless roster")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if p.selected != "id-ears" {
		t.Errorf("selected = %q after a failed refresh, want the click kept", p.selected)
	}
}
