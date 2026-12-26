package pages

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/garnish/app/access"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/mainwindow"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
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

func TestAccessPersonSigninPartsAndDates(t *testing.T) {
	b := NewAccessPerson()
	b.setPerson(access.Person{
		ID: "u1", Name: "Ada", Email: "ada@acme.test", Kind: "human",
		IdentitiesAvailable: true,
		Identities:          []access.Identity{{Provider: "google", Created: "2026-01-02T00:00:00Z"}},
		KeysAvailable:       true,
		Keys: []access.APIKey{
			{ID: "k1", Name: "ci"},
			{ID: "k2", Name: "laptop", LastUsed: "2026-01-03T00:00:00Z", Expires: "2027-01-04T00:00:00Z"},
		},
		GrantsAvailable: true,
		Grants:          []access.OAuthGrant{{ClientName: "AI client", Created: "2026-01-04T00:00:00Z"}},
	})
	var labels []string
	for _, r := range b.signinSrc.Items {
		labels = append(labels, r.label)
	}
	wantHeads := []string{"Sign-in methods", "API keys", "AI clients"}
	for _, h := range wantHeads {
		found := false
		for _, l := range labels {
			if l == h {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("sign-in labels = %v, want subheader %q", labels, h)
		}
	}
	idx := func(s string) int {
		for i, l := range labels {
			if l == s {
				return i
			}
		}
		return -1
	}
	if !(idx("Sign-in methods") < idx("API keys") && idx("API keys") < idx("AI clients")) {
		t.Fatalf("subheader order = %v", labels)
	}
	var details []string
	for _, r := range b.signinSrc.Items {
		if r.detail != "" {
			details = append(details, r.detail)
		}
	}
	joined := strings.Join(details, " ")
	if !strings.Contains(joined, "Never used") {
		t.Errorf("details = %v, want Never used", details)
	}
	if !strings.Contains(joined, "Expires ") {
		t.Errorf("details = %v, want an Expires date", details)
	}
	for _, r := range b.signinSrc.Items {
		for _, s := range []string{r.label, r.detail} {
			if matched, _ := regexp.MatchString(`\d{4}-\d{2}-\d{2}T`, s); matched {
				t.Errorf("raw timestamp %q visible in sign-in row", s)
			}
		}
	}
	// A part read and empty shows its subheader and a "None" row.
	b.setPerson(access.Person{
		ID: "u2", Name: "Bea", Kind: "human",
		IdentitiesAvailable: true,
		Identities:          []access.Identity{{Provider: "google", Created: "2026-01-02T00:00:00Z"}},
		KeysAvailable:       true,
		GrantsAvailable:     true,
		Grants:              []access.OAuthGrant{{ClientName: "AI client", Created: "2026-01-04T00:00:00Z"}},
	})
	foundAPI, foundNone := false, false
	for _, r := range b.signinSrc.Items {
		if r.label == "API keys" {
			foundAPI = true
		}
		if r.label == "None" {
			foundNone = true
		}
	}
	if !foundAPI || !foundNone {
		t.Errorf("empty keys labels = %v, want API keys subheader and None row", b.signinSrc.Items)
	}
}

func TestAccessPersonGroupNames(t *testing.T) {
	b := NewAccessPerson()
	b.setGroups([]access.Group{
		{ID: "sys", Name: "System", Path: "system"},
		{ID: "acme", Name: "Acme", Path: "system.acme"},
		{ID: "sales", Name: "Sales", Path: "system.acme.sales"},
	})
	b.setPerson(access.Person{
		ID: "u1", Name: "Ada", Kind: "human",
		Memberships: []access.Member{
			{MembershipID: "m1", UserID: "u1", GroupID: "sales", GroupName: "Sales", GroupPath: "system.acme.sales", RoleName: "editor"},
			{MembershipID: "m2", UserID: "u1", GroupID: "unknown", GroupName: "", GroupPath: "system.acme.unknown.deep", RoleName: "viewer"},
		},
	})
	if len(b.accessSrc.Items) != 2 {
		t.Fatalf("access rows = %v", b.accessSrc.Items)
	}
	if got := b.accessSrc.Items[0].label; got != "Acme / Sales" {
		t.Errorf("known group label = %q, want Acme / Sales", got)
	}
	if got := b.accessSrc.Items[1].label; got != "deep" {
		t.Errorf("unknown group label = %q, want last path segment deep", got)
	}
}

func TestAccessPersonButtons(t *testing.T) {
	b := NewAccessPerson()
	checkIdx, accessIdx := -1, -1
	for i, w := range b.Children() {
		if w.ID() == "access-person-check" {
			checkIdx = i
		}
		if w.ID() == "access-person-access-title" {
			accessIdx = i
		}
	}
	if checkIdx < 0 || accessIdx < 0 || checkIdx >= accessIdx {
		t.Fatalf("child order: check at %d, access title at %d", checkIdx, accessIdx)
	}
	// Directly under the header: the header is the first child.
	if checkIdx != 1 {
		t.Fatalf("check button child index = %d, want 1 (directly under header)", checkIdx)
	}
	if b.checkButton.Variant == theme.ButtonFilled {
		t.Error("access-person-check uses Filled variant")
	}
	if b.accountButton.Variant == theme.ButtonFilled {
		t.Error("access-person-account-button uses Filled variant")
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
	if b.checkBody.group.Value() != "acme / Sales" {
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

// stableDialogBounds runs frames until the dialog bounds are the same for
// two consecutive frames and returns them.
func stableDialogBounds(t *testing.T, mw *mainwindow.MainWindow, dlg core.Widget) render.Rect {
	t.Helper()
	prev := dlg.Bounds()
	for i := 0; i < 40; i++ {
		accessDialogFrame(mw)
		cur := dlg.Bounds()
		if cur == prev {
			return cur
		}
		prev = cur
	}
	t.Fatalf("dialog bounds never stabilised, last %+v", prev)
	return prev
}

func TestAccessCheckDialogWidthSteady(t *testing.T) {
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
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{
			"groups": []map[string]any{
				{"id": "acme", "name": "Acme", "path": "system.acme", "kind": "user"},
				{"id": "sales", "name": "Sales", "path": "system.acme.sales", "kind": "user"},
			},
			"rolePermissions": []map[string]any{{"resource": "invoices"}},
		}})
	}))
	t.Cleanup(srv.Close)

	// Bare Access page in its own window at the dialog viewport, the
	// pattern TestAccessClosedDialogsTakeNoRoom uses: the invariant is
	// about the dialog's layout, and a second full shell would bust the
	// -short shell-build budget.
	page := NewAccess()
	page.loaded = true
	groups := []access.Group{
		{ID: "sys", Name: "System", Path: "system", Kind: "system"},
		{ID: "acme", Name: "Acme", Path: "system.acme", Kind: "user"},
		{ID: "sales", Name: "Sales", Path: "system.acme.sales", Kind: "user"},
	}
	member := access.Member{
		MembershipID: "here-hand", UserID: "u1", Name: "Alice", Email: "alice@acme.test",
		Kind: "human", GroupID: "sales", GroupName: "Sales", GroupPath: "system.acme.sales",
		RoleName: "editor",
	}
	page.people.setData(groups, []access.Member{member})
	page.roles.setData([]access.RoleSummary{{ID: "r-sales", GroupID: "sales", Name: "viewer", MemberCount: 0}})
	page.showGroups(groups)
	var salesNode *inputs.TreeNode
	for _, node := range page.tree.VisibleNodes() {
		if node.Record != nil && node.Record["id"] == "sales" {
			salesNode = node
			break
		}
	}
	if salesNode == nil {
		t.Fatal("sales group not visible in access tree")
	}
	page.tree.Select(salesNode)
	mw := newTestWindow(t, page)
	accessDialogFrames(mw, 5)

	personBody := page.people.personBody
	if personBody == nil {
		t.Fatal("access-people has no person body")
	}
	client := func() (*access.Client, error) { return access.New(srv.URL+"/query", "token-1") }
	personBody.client = client
	if personBody.checkBody != nil {
		personBody.checkBody.client = client
	}
	page.people.openPerson(member)
	personBody.openCheck()
	before := stableDialogBounds(t, mw, personBody.checkDialog)

	body := personBody.checkBody
	if body == nil {
		t.Fatal("check dialog has no body")
	}
	body.what.SetValue("invoices")
	body.ask()
	deadline := time.Now().Add(5 * time.Second)
	for {
		accessDialogFrame(mw)
		body.Update()
		if strings.HasPrefix(body.verdict.Text, "Yes.") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("verdict never showed, got %q", body.verdict.Text)
		}
	}
	after := stableDialogBounds(t, mw, personBody.checkDialog)
	if after.W != before.W || after.X != before.X {
		t.Errorf("dialog width/X moved from %+v to %+v after answer", before, after)
	}
	personBody.closeCheck()
	page.people.closePerson()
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
	if len(opts) != 3 || opts[0] != "Acme" || opts[1] != "Acme / Legal" || opts[2] != "Acme / Sales" {
		t.Fatalf("group options = %v, want all caller-visible groups by display text", opts)
	}
	if b.checkBody.group.Value() != "Acme / Sales" {
		t.Fatalf("preselected group = %q, want first membership", b.checkBody.group.Value())
	}
	b.closeCheck()
}
