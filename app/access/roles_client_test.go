package access

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

type mutationRecorder struct {
	mu       sync.Mutex
	queries  []string
	vars     []map[string]any
	refuseOn string
}

func (r *mutationRecorder) handler(w http.ResponseWriter, req *http.Request) {
	body, _ := io.ReadAll(req.Body)
	var in struct {
		Query     string         `json:"query"`
		Variables map[string]any `json:"variables"`
	}
	_ = json.Unmarshal(body, &in)
	r.mu.Lock()
	r.queries = append(r.queries, in.Query)
	r.vars = append(r.vars, in.Variables)
	refuse := r.refuseOn != "" && strings.Contains(in.Query, r.refuseOn)
	r.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	if refuse {
		_ = json.NewEncoder(w).Encode(map[string]any{"errors": []map[string]any{{"message": "refused: " + r.refuseOn}}})
		return
	}
	switch {
	case strings.Contains(in.Query, "updateRolePermissions"):
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"updateRolePermissions": map[string]any{"id": "rp-1"}}})
	case strings.Contains(in.Query, "createRolePermissions"):
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"createRolePermissions": map[string]any{"id": "rp-2"}}})
	case strings.Contains(in.Query, "deleteRolePermissions"):
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"deleteRolePermissions": true}})
	case strings.Contains(in.Query, "createGroupRoles"):
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"createGroupRoles": map[string]any{"id": "r-new"}}})
	case strings.Contains(in.Query, "deleteGroupRoles"):
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"deleteGroupRoles": true}})
	default:
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{}})
	}
}

func TestApplyChangesOrderAndRefusal(t *testing.T) {
	rec := &mutationRecorder{}
	srv := httptest.NewServer(http.HandlerFunc(rec.handler))
	defer srv.Close()
	c := &Client{GQL: srv.URL, HTTP: srv.Client()}

	// DiffRules produces one update and one create for this edit.
	cat := BuildCatalog(CatalogInput{Tables: []SchemaTable{{Name: "Invoices", Fragment: "core"}}})
	before := GridFromRules(cat, []Rule{{ID: "rp-1", Resource: "invoices", Action: "read", Effect: "allow"}})
	after := cloneTestGrid(before)
	after.Resolved[CellKeyFor("invoices", "read")] = Cell{State: CellDeny}
	after.Resolved[CellKeyFor("invoices", "write")] = Cell{State: CellAllow}
	changes := DiffRules(before, after)
	if len(changes) != 2 || changes[0].Kind != ChangeUpdate || changes[1].Kind != ChangeCreate {
		t.Fatalf("changes = %+v, want update then create", changes)
	}
	applied, err := c.ApplyChanges(context.Background(), "r1", changes)
	if err != nil || len(applied) != 2 {
		t.Fatalf("applied = %v err = %v", applied, err)
	}
	if len(rec.queries) != 2 || !strings.Contains(rec.queries[0], "updateRolePermissions") || !strings.Contains(rec.queries[1], "createRolePermissions") {
		t.Fatalf("queries = %v, want updateRolePermissions then createRolePermissions", rec.queries)
	}

	// Refused first change: no second mutation.
	rec.mu.Lock()
	rec.queries, rec.vars = nil, nil
	rec.refuseOn = "updateRolePermissions"
	rec.mu.Unlock()
	applied, err = c.ApplyChanges(context.Background(), "r1", changes)
	if err == nil || len(applied) != 0 || len(rec.queries) != 1 {
		t.Fatalf("refusal: applied=%v err=%v queries=%v", applied, err, rec.queries)
	}
}

func cloneTestGrid(g Grid) Grid {
	cells := make(map[CellKey]Cell, len(g.Resolved))
	for k, v := range g.Resolved {
		cells[k] = v
	}
	return Grid{Catalog: g.Catalog, Resolved: cells, Rules: append([]Rule(nil), g.Rules...), Other: append([]Rule(nil), g.Other...)}
}
