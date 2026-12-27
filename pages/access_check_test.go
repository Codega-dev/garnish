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
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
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

func TestAccessCheckCompactForm(t *testing.T) {
	var lastVars map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/access/explain" {
			body, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(body, &lastVars)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"verdict": "yes", "reason": "allowed", "anchored_at": "system.acme.sales",
				"rows":  map[string]any{"scoped": true, "visible": true, "through_role": "editor", "through_group_path": "system.acme.sales"},
				"roles": []map[string]any{{"role_id": "r1", "role_name": "editor", "group_id": "sales", "group_path": "system.acme.sales", "origin": "", "reaches": true}},
				"rules": []map[string]any{{"role_id": "r1", "role_name": "editor", "group_path": "system.acme.sales", "effect": "allow", "conditional": false}},
			})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"rolePermissions": []map[string]any{{"resource": "invoices"}}}})
	}))
	t.Cleanup(srv.Close)
	client, err := access.New(srv.URL+"/query", "token")
	if err != nil {
		t.Fatal(err)
	}
	b := NewAccessCheck()
	b.client = func() (*access.Client, error) { return client, nil }
	b.open("u1", "Ada", []access.Group{{ID: "sales", Name: "Sales", Path: "system.acme.sales"}}, "sales")
	if b.action == nil {
		t.Fatal("access-check-action is not a *inputs.ComboBox")
	}
	want := []string{"view", "edit", "delete", "get live updates for", "run", "move", "assign", "change the owner of"}
	got := b.action.Options()
	if len(got) != len(want) {
		t.Fatalf("action options = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("action options = %v, want %v", got, want)
		}
	}
	if b.action.Value() != "view" {
		t.Fatalf("action value = %q, want view", b.action.Value())
	}
	if b.verdict.Typography != theme.UITextStyleTitle {
		t.Errorf("verdict Typography = %v, want UITextStyleTitle", b.verdict.Typography)
	}
	b.action.SetValue("edit")
	b.what.SetValue("invoices")
	b.ask()
	drainCheck(t, b, "edit verdict", func() bool { return strings.HasPrefix(b.verdict.Text, "Yes.") })
	if lastVars["action"] != "write" {
		t.Fatalf("explain action = %v, want write", lastVars["action"])
	}
}

func TestAccessCheckGroupNames(t *testing.T) {
	b := NewAccessCheck()
	b.open("u1", "Ada", []access.Group{
		{ID: "sys", Name: "System", Path: "system"},
		{ID: "acme", Name: "Acme", Path: "system.acme"},
		{ID: "sales", Name: "Sales", Path: "system.acme.sales"},
		{ID: "other", Name: "Other", Path: "other"},
		{ID: "other-sales", Name: "Sales", Path: "other.sales"},
	}, "sales")
	opts := b.group.Options()
	for _, o := range opts {
		if strings.Count(o, ".") > 0 && !strings.Contains(o, "(") {
			t.Errorf("group option %q shows a bare dotted path", o)
		}
	}
	found := map[string]bool{}
	for _, o := range opts {
		found[o] = true
	}
	if !found["Acme / Sales"] {
		t.Errorf("group options = %v, want Acme / Sales", opts)
	}
	// Two groups whose display texts collide: one under the root
	// "system" (omitted) and one top-level, both reading "Sales".
	b.open("u1", "Ada", []access.Group{
		{ID: "a1", Name: "Sales", Path: "system.sales"},
		{ID: "a2", Name: "Sales", Path: "sales"},
	}, "a1")
	opts = b.group.Options()
	if len(opts) != 2 {
		t.Fatalf("ambiguous group options = %v, want 2", opts)
	}
	for _, o := range opts {
		if !strings.Contains(o, "(") || !strings.Contains(o, ")") {
			t.Errorf("ambiguous option %q lacks dotted path in parentheses", o)
		}
	}
	// Choosing one sends that group's id.
	b.group.SetValue(opts[1])
	if b.group.Value() != opts[1] {
		t.Fatalf("group value = %q, want %q", b.group.Value(), opts[1])
	}
	// Resolve through the same matching ask uses.
	var resolved string
	for _, g := range b.groups {
		if groupOptionText(g, b.groups) == b.group.Value() {
			resolved = g.ID
		}
	}
	if resolved == "" {
		t.Fatalf("no group resolves from option %q", opts[1])
	}
	// opts[1] is "Sales (system.sales)" in path order ("sales" < "system.sales"),
	// so it resolves to a1, not a2.
	wantID := "a1"
	if resolved != wantID {
		t.Fatalf("option %q resolved to %q, want %q", opts[1], resolved, wantID)
	}
}

func TestAccessCheckShowsChooseWhatBeforeResource(t *testing.T) {
	b := NewAccessCheck()
	b.client = func() (*access.Client, error) { return checkStubClient(t), nil }
	b.open("u1", "Ada", []access.Group{{ID: "sales", Name: "Sales", Path: "system.acme.sales"}}, "sales")
	if b.verdict.Text != "Choose what to check." {
		t.Fatalf("verdict = %q, want Choose what to check.", b.verdict.Text)
	}
	if b.group.Value() != "acme / Sales" {
		t.Fatalf("group = %q, want preselected Sales display text", b.group.Value())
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

func assertCheckStepsVisible(t *testing.T, b *AccessCheck, want bool) {
	t.Helper()
	for _, l := range []*inputs.Label{b.step1T, b.step1, b.step2T, b.step2, b.step3T, b.step3} {
		if l == nil {
			t.Fatal("step widget is nil")
		}
		if l.IsVisible() != want {
			t.Errorf("step %q visible = %v, want %v", l.Text, l.IsVisible(), want)
		}
	}
}

func TestAccessCheckStepsHiddenUntilAnswer(t *testing.T) {
	b := NewAccessCheck()
	b.client = func() (*access.Client, error) { return checkStubClient(t), nil }
	b.open("u1", "Ada", []access.Group{{ID: "sales", Name: "Sales", Path: "system.acme.sales"}}, "sales")
	assertCheckStepsVisible(t, b, false)
	drainCheck(t, b, "resource suggestions", func() bool { return len(b.whatSrc.All()) > 0 })
	b.what.SetValue("invoices")
	b.ask()
	drainCheck(t, b, "verdict", func() bool { return strings.HasPrefix(b.verdict.Text, "Yes.") })
	assertCheckStepsVisible(t, b, true)
	b.seq++
	seq := b.seq
	b.showRefusal(seq, "no access to this group")
	assertCheckStepsVisible(t, b, false)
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
