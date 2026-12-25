package pages

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/garnish/internal/testwait"

	"example.com/garnish/app/access"
)

func checkStubClient(t *testing.T) *access.Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/access/explain" {
			_, _ = io.Copy(io.Discard, r.Body)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"verdict": "yes", "reason": "allowed", "anchored_at": "system.acme.sales",
				"rows":  map[string]any{"scoped": true, "visible": true, "through_role": "editor", "through_group_path": "system.acme.sales"},
				"roles": []map[string]any{{"role_id": "r1", "role_name": "editor", "group_id": "sales", "group_path": "system.acme.sales", "origin": "", "reaches": true}},
				"rules": []map[string]any{{"role_id": "r1", "role_name": "editor", "group_path": "system.acme.sales", "effect": "allow", "conditional": false}},
			})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"rolePermissions": []map[string]any{{"resource": "invoices"}, {"resource": "invoices"}, {"resource": "settings"}}}})
	}))
	t.Cleanup(srv.Close)
	c, err := access.New(srv.URL+"/query", "token")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func drainCheck(t *testing.T, b *AccessCheck, what string, cond func() bool) {
	t.Helper()
	testwait.UntilDo(t, 5*time.Second, what, b.Update, cond)
	b.Update()
}

func TestAccessCheckShowsChooseWhatBeforeResource(t *testing.T) {
	b := NewAccessCheck()
	b.client = func() (*access.Client, error) { return checkStubClient(t), nil }
	b.open("u1", "Ada", []access.Group{{ID: "sales", Name: "Sales", Path: "system.acme.sales"}}, "sales")
	if b.verdict.Text != "Choose what to check." {
		t.Fatalf("verdict = %q, want Choose what to check.", b.verdict.Text)
	}
	if b.group.Value() != "system.acme.sales" {
		t.Fatalf("group = %q, want preselected Sales path", b.group.Value())
	}
	if b.action.Value() != "view" {
		t.Fatalf("action = %q, want view", b.action.Value())
	}
	drainCheck(t, b, "resource suggestions", func() bool { return len(b.whatSrc.All()) > 0 })
	if got := b.what.Options(); len(got) != 2 || got[0] != "invoices" || got[1] != "settings" {
		t.Fatalf("resource options = %v, want distinct sorted invoices, settings", got)
	}
}

func TestAccessCheckShowsVerdictAndStepsAfterAnswer(t *testing.T) {
	b := NewAccessCheck()
	b.client = func() (*access.Client, error) { return checkStubClient(t), nil }
	b.open("u1", "Ada", []access.Group{{ID: "sales", Name: "Sales", Path: "system.acme.sales"}}, "sales")
	drainCheck(t, b, "resource suggestions", func() bool { return len(b.whatSrc.All()) > 0 })
	b.what.SetValue("invoices")
	b.ask()
	drainCheck(t, b, "verdict", func() bool { return strings.HasPrefix(b.verdict.Text, "Yes.") })
	if b.verdict.Text != "Yes. Ada can view invoices in Sales." {
		t.Fatalf("verdict = %q", b.verdict.Text)
	}
	if b.step1T.Text != "1. Roles Ada holds" || !strings.Contains(b.step1.Text, "editor, held at Sales") {
		t.Fatalf("step 1 = %q / %q", b.step1T.Text, b.step1.Text)
	}
	if b.step2T.Text != "2. Rules about view invoices" || !strings.Contains(b.step2.Text, "Allow, from editor") {
		t.Fatalf("step 2 = %q / %q", b.step2T.Text, b.step2.Text)
	}
	if b.step3T.Text != "3. Rows in Sales" || !strings.Contains(b.step3.Text, "Sees rows in Sales through editor at Sales.") {
		t.Fatalf("step 3 = %q / %q", b.step3T.Text, b.step3.Text)
	}
}

func TestAccessCheckSuggestionsSurviveAsk(t *testing.T) {
	b := NewAccessCheck()
	b.client = func() (*access.Client, error) { return checkStubClient(t), nil }
	b.open("u1", "Ada", []access.Group{{ID: "sales", Name: "Sales", Path: "system.acme.sales"}}, "sales")
	// Changing an input (ask) must not drop suggestions still in flight:
	// ask bumps seq but not suggestSeq, so the load still applies.
	b.what.SetValue("invoices")
	b.ask()
	drainCheck(t, b, "resource suggestions after ask", func() bool { return len(b.whatSrc.All()) > 0 })
	if got := b.what.Options(); len(got) != 2 || got[0] != "invoices" || got[1] != "settings" {
		t.Fatalf("resource options = %v, want distinct sorted invoices, settings", got)
	}
	// A superseded load (older open) does not overwrite.
	b.applySuggestions(b.suggestSeq-1, []string{"stale"})
	if got := b.what.Options(); len(got) != 2 || got[0] != "invoices" {
		t.Fatalf("stale suggestions overwrote: %v", got)
	}
}

func TestAccessCheckRefusalClearsSteps(t *testing.T) {
	b := NewAccessCheck()
	b.open("u1", "Ada", []access.Group{{ID: "sales", Name: "Sales", Path: "system.acme.sales"}}, "sales")
	b.seq++
	seq := b.seq
	b.step1.SetText("stale")
	b.step2.SetText("stale")
	b.step3.SetText("stale")
	b.showRefusal(seq, "no access to this group")
	if b.verdict.Text != "no access to this group" {
		t.Fatalf("verdict = %q", b.verdict.Text)
	}
	if b.step1.Text != "" || b.step2.Text != "" || b.step3.Text != "" {
		t.Fatalf("steps not cleared: %q %q %q", b.step1.Text, b.step2.Text, b.step3.Text)
	}
}
