package pages

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/garnish/app/server/schemaadmin"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/overlay"
)

// schemaProposalFixture is a proposal with everything a "tidy" step would
// change: leading and trailing whitespace, a trailing newline, tabs, CRLF and
// characters HTML escaping would rewrite.
const schemaProposalFixture = "  \n\ntable Chat {\r\n\tid  uuid pk\n\tbody text   \"a < b && c\"\n}\n\t \n"

// schemaFake is an omni stand-in: it serves the proposedSchema query and
// /schema/plan and /schema/apply, recording every request body.
type schemaFake struct {
	mu       sync.Mutex
	proposal *string
	plan     schemaadmin.Result
	planCode int
	queries  []string
	plans    []map[string]any
	applies  []map[string]any
}

func newSchemaFake(t *testing.T, proposal *string, plan schemaadmin.Result) *schemaFake {
	t.Helper()
	f := &schemaFake{proposal: proposal, plan: plan, planCode: http.StatusOK}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		f.mu.Lock()
		defer f.mu.Unlock()
		switch r.URL.Path {
		case "/schema/plan", "/schema/apply":
			var m map[string]any
			_ = json.Unmarshal(body, &m)
			if r.URL.Path == "/schema/apply" {
				f.applies = append(f.applies, m)
				_ = json.NewEncoder(w).Encode(schemaadmin.Result{Steps: f.plan.Steps, Reloaded: true})
				return
			}
			f.plans = append(f.plans, m)
			if f.planCode != http.StatusOK {
				w.WriteHeader(f.planCode)
				_, _ = w.Write([]byte(`{"error":"forbidden"}`))
				return
			}
			_ = json.NewEncoder(w).Encode(f.plan)
		default:
			var req struct {
				Query string `json:"query"`
			}
			_ = json.Unmarshal(body, &req)
			if strings.Contains(req.Query, "proposedSchema") {
				f.queries = append(f.queries, req.Query)
				_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"plugins": []any{map[string]any{
					"name": "chat", "status": "needs-schema", "proposedSchema": f.proposal,
				}}}})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"plugins": []any{}}})
		}
	}))
	t.Cleanup(srv.Close)
	pointSettingsAt(t, srv.URL)
	return f
}

func (f *schemaFake) snapshot() (plans, applies []map[string]any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]map[string]any(nil), f.plans...), append([]map[string]any(nil), f.applies...)
}

// needsSchemaPage builds a Plugins page with one selected "chat" row in the
// given status, and the overlay layer dialogs need.
func needsSchemaPage(t *testing.T, status string) *Plugins {
	t.Helper()
	withComboLayers(t)
	p := NewPlugins()
	rec := pluginRowRecord("id-chat", "chat", true)
	rec["status"] = status
	p.applyRosterPage(data.Page[data.Row]{Items: pluginTestPage(data.Row{Record: rec}), Total: 1})
	p.selectPlugin("id-chat")
	return p
}

// settleUntil drains the page until cond holds, failing at the deadline.
func settleUntil(t *testing.T, p *Plugins, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		p.drain()
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

// reviewWidget finds a widget of the open review dialog by id.
func reviewWidget(id string) core.Widget {
	for _, w := range overlay.Widgets() {
		if f := core.FindByID(w, id); f != nil {
			return f
		}
	}
	return nil
}

func alertShown(p *Plugins) bool { return p.alert != nil && p.alert.Open }

func destructivePlan() schemaadmin.Result {
	return schemaadmin.Result{
		Destructive: true,
		Steps: []schemaadmin.Step{
			{Description: "create table chat_rooms"},
			{Description: "drop column chat.legacy", Destructive: true},
		},
	}
}

func TestRowNeedsSchema(t *testing.T) {
	for status, want := range map[string]bool{
		"needs-schema": true, "ready": false, "needs-configuration": false,
		"needs-permissions": false, "": false, "Needs-Schema": false,
	} {
		if got := rowNeedsSchema(pluginConfigRow{Status: status}); got != want {
			t.Errorf("rowNeedsSchema(%q) = %v, want %v", status, got, want)
		}
	}
}

func TestReviewSchemaButtonFollowsRow(t *testing.T) {
	p := NewPlugins()
	if p.btnReviewSchema == nil {
		t.Fatal("btnReviewSchema not resolved from the tree")
	}
	for status, want := range map[string]bool{"needs-schema": true, "ready": false, "needs-configuration": false} {
		rec := pluginRowRecord("id-chat", "chat", true)
		rec["status"] = status
		p.applyRosterPage(data.Page[data.Row]{Items: pluginTestPage(data.Row{Record: rec}), Total: 1})
		p.selectPlugin("id-chat")
		if got := p.btnReviewSchema.Base().IsVisible(); got != want {
			t.Errorf("status %q: button visible = %v, want %v", status, got, want)
		}
	}
}

func TestReviewSchemaPlansProposalVerbatim(t *testing.T) {
	prop := schemaProposalFixture
	f := newSchemaFake(t, &prop, destructivePlan())
	p := needsSchemaPage(t, "needs-schema")
	p.reviewPluginSchema(p.selected)
	settleUntil(t, p, "the review dialog", func() bool { return reviewWidget("plugin-schema-review-steps") != nil })

	plans, applies := f.snapshot()
	if len(plans) != 1 || len(applies) != 0 {
		t.Fatalf("plans = %d, applies = %d, want 1 and 0", len(plans), len(applies))
	}
	if plans[0]["fragment"] != "chat" {
		t.Errorf("plan fragment = %v, want chat", plans[0]["fragment"])
	}
	if plans[0]["dsl"] != schemaProposalFixture {
		t.Errorf("plan dsl = %q, want the fixture %q byte for byte", plans[0]["dsl"], schemaProposalFixture)
	}
	label := reviewWidget("plugin-schema-review-steps").(*inputs.Label)
	for _, want := range []string{"Planned steps:", "create table chat_rooms", "drop column chat.legacy (destructive)"} {
		if !strings.Contains(label.Text, want) {
			t.Errorf("dialog text %q lacks %q", label.Text, want)
		}
	}
	if strings.Contains(label.Text, "create table chat_rooms (destructive)") {
		t.Errorf("a clean step is marked destructive: %q", label.Text)
	}
}

func TestReviewSchemaApplyAnywaySendsDestructive(t *testing.T) {
	prop := schemaProposalFixture
	f := newSchemaFake(t, &prop, destructivePlan())
	p := needsSchemaPage(t, "needs-schema")
	p.reviewPluginSchema(p.selected)
	settleUntil(t, p, "the review dialog", func() bool { return reviewWidget("plugin-schema-review-apply") != nil })
	btn := reviewWidget("plugin-schema-review-apply").(*inputs.Button)
	if btn.Text != "Apply anyway" {
		t.Fatalf("apply button = %q, want Apply anyway", btn.Text)
	}
	btn.TriggerClick()
	settleUntil(t, p, "the apply request", func() bool { _, a := f.snapshot(); return len(a) == 1 })
	_, applies := f.snapshot()
	if applies[0]["fragment"] != "chat" || applies[0]["dsl"] != schemaProposalFixture || applies[0]["allowDestructive"] != true {
		t.Errorf("apply body = %#v, want fragment chat, the fixture dsl and allowDestructive true", applies[0])
	}
}

func TestReviewSchemaCleanPlanAppliesWithoutDestructive(t *testing.T) {
	prop := schemaProposalFixture
	f := newSchemaFake(t, &prop, schemaadmin.Result{Steps: []schemaadmin.Step{{Description: "create table chat_rooms"}}})
	p := needsSchemaPage(t, "needs-schema")
	p.reviewPluginSchema(p.selected)
	settleUntil(t, p, "the review dialog", func() bool { return reviewWidget("plugin-schema-review-apply") != nil })
	btn := reviewWidget("plugin-schema-review-apply").(*inputs.Button)
	if btn.Text != "Apply" {
		t.Fatalf("apply button = %q, want Apply", btn.Text)
	}
	btn.TriggerClick()
	settleUntil(t, p, "the apply request", func() bool { _, a := f.snapshot(); return len(a) == 1 })
	_, applies := f.snapshot()
	if applies[0]["dsl"] != schemaProposalFixture || applies[0]["fragment"] != "chat" {
		t.Errorf("apply body = %#v, want fragment chat and the fixture dsl", applies[0])
	}
	if v, ok := applies[0]["allowDestructive"]; ok && v != false {
		t.Errorf("allowDestructive = %v on a clean plan, want absent or false", v)
	}
}

func TestReviewSchemaNoProposalAlerts(t *testing.T) {
	f := newSchemaFake(t, nil, schemaadmin.Result{})
	p := needsSchemaPage(t, "needs-schema")
	p.reviewPluginSchema(p.selected)
	settleUntil(t, p, "the alert", func() bool { return alertShown(p) })
	if got := p.alert.BodyText(); !strings.Contains(got, "no schema proposal") {
		t.Errorf("alert body = %q, want the no-proposal message", got)
	}
	if plans, applies := f.snapshot(); len(plans) != 0 || len(applies) != 0 {
		t.Errorf("plans = %d, applies = %d, want none", len(plans), len(applies))
	}
	if reviewWidget("plugin-schema-review-steps") != nil {
		t.Error("a review dialog opened without a proposal")
	}
}

func TestReviewSchemaPlanFailureAlerts(t *testing.T) {
	prop := schemaProposalFixture
	f := newSchemaFake(t, &prop, schemaadmin.Result{})
	f.planCode = http.StatusForbidden
	p := needsSchemaPage(t, "needs-schema")
	p.reviewPluginSchema(p.selected)
	settleUntil(t, p, "the alert", func() bool { return alertShown(p) })
	if got := p.alert.BodyText(); !strings.Contains(got, "Schema preview failed") || !strings.Contains(got, "403") {
		t.Errorf("alert body = %q, want the preview failure with the 403", got)
	}
	if reviewWidget("plugin-schema-review-steps") != nil {
		t.Error("a review dialog opened after a failed plan")
	}
	if _, applies := f.snapshot(); len(applies) != 0 {
		t.Errorf("applies = %d, want none", len(applies))
	}
}
