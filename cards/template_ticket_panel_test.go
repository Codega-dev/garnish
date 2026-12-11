package cards

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/garnish/app/server/gql"
	"example.com/garnish/app/tickets"
	"github.com/ricochet2200/glimmer/core"
)

// The templatetickets kind resolves to the dedicated panel, not the
// BaseTicket fallback — this is the registration the bare "Ticket" view
// was missing.
func TestTemplateTicketPanel_Registered(t *testing.T) {
	spec, ok := tickets.Lookup("templatetickets")
	if !ok || spec.New == nil {
		t.Fatalf("templatetickets lookup ok=%v new=%v, want a registered panel", ok, spec.New != nil)
	}
	p, ok := spec.New().(*TemplateTicketPanel)
	if !ok || p == nil {
		t.Fatalf("templatetickets panel = %T, want *TemplateTicketPanel", spec.New())
	}
}

// A pushed anchor row renders title, template, description, and data
// fields with no query.
func TestTemplateTicketPanel_SetRowRendersFaces(t *testing.T) {
	p := NewTemplateTicketPanel()
	p.SetRow(map[string]any{
		"id":           "t-1",
		"title":        "SFT train_v4.jsonl on Qwen3.5-2B",
		"templateName": "SFT Training",
		"description":  "SFT run: dataset train_v4.jsonl.",
		"data":         map[string]any{"dataset": "train_v4.jsonl", "base": "Qwen3.5-2B"},
	})
	if got := p.title.Text; got != "SFT train_v4.jsonl on Qwen3.5-2B" {
		t.Errorf("title = %q", got)
	}
	if got := p.template.Text; got != "SFT Training" {
		t.Errorf("template = %q", got)
	}
	if got := p.body.Text; !strings.Contains(got, "SFT run:") {
		t.Errorf("body = %q, want the description", got)
	}
	if got := p.fields.Text; !strings.Contains(got, "dataset: train_v4.jsonl") || !strings.Contains(got, "base: Qwen3.5-2B") {
		t.Errorf("fields = %q, want key: value lines", got)
	}
}

// Nil clears every face (the host invariant); rows without a description
// read as nothing rather than a blank box.
func TestTemplateTicketPanel_ClearAndEmpty(t *testing.T) {
	p := NewTemplateTicketPanel()
	p.SetRow(map[string]any{"id": "t-1", "title": "T"})
	p.SetRow(nil)
	if got := p.title.Text; got != "" {
		t.Errorf("after clear, title = %q, want empty", got)
	}
	p.SetRecordID("")
	if got := p.title.Text; got != "" {
		t.Errorf("after SetRecordID(\"\"), title = %q, want empty", got)
	}
	if p.body.Base().IsVisible() {
		t.Errorf("empty body should hide, not blank")
	}
}

// dataFieldsSummary renders sorted key: value lines, or the honest empty
// note — never a blank.
func TestDataFieldsSummary(t *testing.T) {
	if got := dataFieldsSummary(nil); got != "no custom fields" {
		t.Errorf("empty = %q", got)
	}
	got := dataFieldsSummary(map[string]any{"base": "Qwen3.5-2B", "dataset": "train_v4.jsonl"})
	if got != "base: Qwen3.5-2B\ndataset: train_v4.jsonl" {
		t.Errorf("fields = %q", got)
	}
}

// fetchTemplateTicket resolves the full row plus the template display
// name; unknown ids resolve null without error.
func TestFetchTemplateTicket(t *testing.T) {
	var mux = http.NewServeMux()
	mux.HandleFunc("/query", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Query     string         `json:"query"`
			Variables map[string]any `json:"variables"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		var data any
		switch {
		case strings.Contains(req.Query, "templateTicketsByID"):
			id, _ := req.Variables["id"].(string)
			if id == "t-1" {
				data = map[string]any{"templateTicketsByID": map[string]any{
					"id": "t-1", "title": "SFT run", "description": "Desc.",
					"data": map[string]any{"dataset": "train_v4.jsonl"}, "templateId": "tmpl-1",
				}}
			} else {
				data = map[string]any{"templateTicketsByID": nil}
			}
		case strings.Contains(req.Query, "ticketTemplatesByID"):
			data = map[string]any{"ticketTemplatesByID": map[string]any{"id": "tmpl-1", "name": "SFT Training"}}
		default:
			t.Errorf("unexpected query: %.80s", req.Query)
		}
		raw, _ := json.Marshal(map[string]any{"data": data})
		w.Header().Set("Content-Type", "application/json")
		w.Write(raw)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	client := gql.New(srv.URL+"/query", "test-key")

	row, ok, err := fetchTemplateTicket(context.Background(), client, "t-1")
	if err != nil || !ok {
		t.Fatalf("fetch = %+v,%v,%v, want full row", row, ok, err)
	}
	if row.Title != "SFT run" || row.Template != "SFT Training" || row.Body != "Desc." {
		t.Errorf("row = %+v", row)
	}
	if row.Data["dataset"] != "train_v4.jsonl" {
		t.Errorf("data = %v", row.Data)
	}
	if _, ok, err := fetchTemplateTicket(context.Background(), client, "nope"); err != nil || ok {
		t.Errorf("unknown id = %v,%v, want silent null", ok, err)
	}
}

// The static tree is declared in template_ticket_panel.glimmer.go: title,
// template, body and fields labels resolve by id and stay mounted across
// rows (full, anchor-only, cleared).
func TestTemplateTicketPanel_ChildIDs(t *testing.T) {
	p := NewTemplateTicketPanel()
	for _, id := range []string{"template-title", "template-kind", "template-body", "template-fields"} {
		if core.FindByID(p, id) == nil {
			t.Fatalf("FindByID(%q) = nil, want the declared child", id)
		}
	}
	if p.title == nil || p.template == nil || p.body == nil || p.fields == nil {
		t.Fatal("wired fields are nil — Build ids did not rebind")
	}
	seen := map[string]bool{}
	for _, ch := range p.Children() {
		seen[ch.ID()] = true
	}
	for _, id := range []string{"template-title", "template-kind", "template-body", "template-fields"} {
		if !seen[id] {
			t.Errorf("child %q not among direct children", id)
		}
	}

	p.SetRow(map[string]any{
		"id": "t-1", "title": "T", "templateName": "N",
		"description": "D", "data": map[string]any{"k": "v"},
	})
	p.SetRow(map[string]any{"id": "t-2", "title": "T2"})
	p.SetRow(nil)
	for _, id := range []string{"template-title", "template-kind", "template-body", "template-fields"} {
		if core.FindByID(p, id) == nil {
			t.Errorf("after rows and clear, FindByID(%q) = nil", id)
		}
	}
}
