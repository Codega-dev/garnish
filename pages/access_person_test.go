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

	"example.com/garnish/app/access"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

func personFixture(keysAvailable bool, disabled bool) *AccessPerson {
	b := NewAccessPerson()
	p := access.Person{
		ID: "u1", Name: "Ada", Email: "ada@acme.test", Kind: "human", Disabled: disabled,
		IdentitiesAvailable: true,
		Identities:          []access.Identity{{Provider: "google", Created: "2026-01-02T00:00:00Z"}},
		KeysAvailable:       keysAvailable,
		Keys:                []access.APIKey{{ID: "k1", Name: "ci", LastUsed: "2026-01-03T00:00:00Z"}},
		GrantsAvailable:     true,
		Grants:              []access.OAuthGrant{{ClientName: "AI client", Created: "2026-01-04T00:00:00Z"}},
	}
	if keysAvailable {
		p.Memberships = []access.Member{{MembershipID: "m1", UserID: "u1", GroupID: "sales", GroupName: "Sales", GroupPath: "system.acme.sales", RoleName: "editor"}}
	}
	b.setPerson(p)
	return b
}

func TestAccessPersonHidesKeysAndAccountWhenKeysUnavailable(t *testing.T) {
	b := personFixture(false, false)
	if b.accountButton == nil || b.accountButton.IsVisible() == false && b.account != nil && b.account.IsVisible() {
		// account container hidden
	}
	if b.account != nil && b.account.IsVisible() {
		t.Error("account container visible when keys unavailable")
	}
	if b.accountTitle != nil && b.accountTitle.IsVisible() {
		t.Error("account title visible when keys unavailable")
	}
	if b.signin == nil || !b.signin.IsVisible() {
		t.Error("sign-in section hidden, want shown (identities and grants available)")
	}
	// No key rows rendered.
	if b.signinSrc == nil {
		t.Fatal("no sign-in source")
	}
	for _, r := range b.signinSrc.Items {
		if r.kind == "key" {
			t.Error("key row in sign-in source when keys unavailable")
		}
	}
	for _, n := range b.signin.VisibleNodes() {
		if w := b.signinActionCell(n, 1, "action"); w != nil {
			if btn, ok := w.(*inputs.Button); ok && btn.Text == "Revoke" {
				t.Error("key row rendered when keys unavailable")
			}
		}
	}
}

func TestAccessPersonShowsKeysAndAccountWhenAvailable(t *testing.T) {
	b := personFixture(true, false)
	if b.account == nil || !b.account.IsVisible() {
		t.Error("account container hidden, want shown")
	}
	if b.accountButton.Text != "Disable account" {
		t.Errorf("account button = %q, want Disable account", b.accountButton.Text)
	}
	found := false
	for _, n := range b.signin.VisibleNodes() {
		if btn, ok := b.signinActionCell(n, 1, "action").(*inputs.Button); ok && btn.Text == "Revoke" {
			found = true
		}
	}
	if !found {
		t.Error("no Revoke row action when keys available")
	}
}

func TestAccessPersonButtonReadsEnableForDisabled(t *testing.T) {
	b := personFixture(true, true)
	if b.accountButton.Text != "Enable account" {
		t.Errorf("account button = %q, want Enable account", b.accountButton.Text)
	}
}

func TestAccessPersonNoMembership(t *testing.T) {
	b := NewAccessPerson()
	b.setPerson(access.Person{ID: "u2", Name: "No Role", Kind: "human", KeysAvailable: true})
	if b.noAccess == nil || !b.noAccess.IsVisible() || b.noAccess.Text != "Holds no role in any group." {
		t.Error("missing 'Holds no role in any group.'")
	}
}

func TestAccessPersonDisableSendsUpdateUsers(t *testing.T) {
	var mu sync.Mutex
	var lastVars map[string]any
	done := make(chan struct{})
	var once sync.Once
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req struct {
			Query     string         `json:"query"`
			Variables map[string]any `json:"variables"`
		}
		_ = json.Unmarshal(body, &req)
		mu.Lock()
		lastVars = req.Variables
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(req.Query, "updateUsers") {
			once.Do(func() { close(done) })
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"updateUsers": map[string]any{"id": "u1"}}})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"users": []map[string]any{{"id": "u1", "name": "Ada", "email": "ada@acme.test", "kind": "human", "disabled": false}}}})
	}))
	t.Cleanup(srv.Close)
	b := personFixture(true, false)
	b.userID = "u1"
	client, err := access.New(srv.URL+"/query", "token")
	if err != nil {
		t.Fatal(err)
	}
	b.client = func() (*access.Client, error) { return client, nil }
	b.askToggleAccount()
	if !strings.Contains(b.confirmMsg.Text, "Disable Ada?") {
		t.Errorf("confirm message = %q", b.confirmMsg.Text)
	}
	b.confirmPending()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("updateUsers not sent")
	}
	mu.Lock()
	defer mu.Unlock()
	if lastVars["id"] != "u1" || lastVars["disabled"] != true {
		t.Fatalf("vars = %v, want id u1 disabled true", lastVars)
	}
}

var _ = core.NewBaseWidget

func TestAccessPersonHasCheckAccessButton(t *testing.T) {
	b := personFixture(true, false)
	if b.checkButton == nil || b.checkButton.Text != "Check access" {
		t.Fatalf("check button = %v", b.checkButton)
	}
	if b.checkDialog == nil || b.checkBody == nil {
		t.Fatal("check dialog or body missing")
	}
	b.openCheck()
	if b.checkDialog.Title != "Check access for Ada" {
		t.Fatalf("dialog title = %q", b.checkDialog.Title)
	}
	if !b.checkDialog.IsOpen() {
		t.Fatal("check dialog not open")
	}
	if b.checkBody.group.Value() != "system.acme.sales" {
		t.Fatalf("preselected group = %q", b.checkBody.group.Value())
	}
	if b.checkBody.action.Value() != "view" {
		t.Fatalf("action = %q, want view", b.checkBody.action.Value())
	}
	if b.checkBody.verdict.Text != "Choose what to check." {
		t.Fatalf("verdict = %q", b.checkBody.verdict.Text)
	}
	b.closeCheck()
	if b.checkDialog.IsOpen() {
		t.Fatal("check dialog still open after Close")
	}
}

func TestAccessPersonCheckOffersAllCallerVisibleGroups(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"groups": []map[string]any{
			{"id": "acme", "name": "Acme", "path": "system.acme", "kind": "user"},
			{"id": "sales", "name": "Sales", "path": "system.acme.sales", "kind": "user"},
			{"id": "legal", "name": "Legal", "path": "system.acme.legal", "kind": "user"},
			{"id": "p1", "name": "Ada", "path": "system.acme.ada", "kind": "personal"},
		}}})
	}))
	t.Cleanup(srv.Close)
	client, err := access.New(srv.URL+"/query", "token")
	if err != nil {
		t.Fatal(err)
	}
	b := personFixture(true, false) // membership only in Sales
	b.client = func() (*access.Client, error) { return client, nil }
	b.openCheck()
	opts := b.checkBody.group.Options()
	if len(opts) != 3 || opts[0] != "system.acme" || opts[1] != "system.acme.legal" || opts[2] != "system.acme.sales" {
		t.Fatalf("group options = %v, want all caller-visible groups by path", opts)
	}
	if b.checkBody.group.Value() != "system.acme.sales" {
		t.Fatalf("preselected group = %q, want first membership", b.checkBody.group.Value())
	}
	b.closeCheck()
}
