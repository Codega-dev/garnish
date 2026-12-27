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

	"example.com/garnish/app/accessrequests"
	"example.com/garnish/app/appsettings"
	"example.com/garnish/cards"
	"example.com/garnish/internal/testwait"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// requestServer serves the approvals page: three requests, the plugins that
// filed two of them, and the decisions, which it applies to its rows.
type requestServer struct {
	mu      sync.Mutex
	rows    []map[string]any
	posts   []map[string]any
	rules   map[string]string // git's role: "action resource" to effect
	refuse  string            // a decision answers 400 with this text when set
	noRoles bool
}

func grantList(pairs ...string) []any {
	out := []any{}
	for _, p := range pairs {
		action, resource, _ := strings.Cut(p, " ")
		out = append(out, map[string]any{"action": action, "resource": resource})
	}
	return out
}

// gitManifest is what git declares; one of the three is granted from the start.
var gitManifest = grantList("write channel:git.changed", "read files", "write files")

func newRequestServer(t *testing.T) *requestServer {
	t.Helper()
	isolatePageEnv(t)
	system := map[string]any{"name": "system"}
	s := &requestServer{rules: map[string]string{"write channel:git.changed": "allow"}, rows: []map[string]any{
		{"id": "req-git", "groupId": "g0", "group": system, "title": "Plugin git needs permissions", "origin": "plugin",
			"state": map[string]any{"name": "requested"}, "principalId": "u-git", "principal": map[string]any{"name": nil, "email": "git-plugin@localhost"},
			"grants": grantList("read files", "write files")},
		{"id": "req-ada", "groupId": "g1", "group": map[string]any{"name": "acme"}, "title": "Request access: join editor", "origin": "human",
			"state": map[string]any{"name": "requested"}, "principalId": "u-ada", "principal": map[string]any{"name": "Ada", "email": "ada@acme.test"},
			"groupRoleId": "r-editor", "groupRole": map[string]any{"name": "editor"}},
		{"id": "req-mci", "groupId": "g0", "group": system, "title": "Plugin mci needs permissions", "origin": "plugin",
			"state": map[string]any{"name": "approved"}, "principalId": "u-mci", "principal": map[string]any{"name": "MCI Service"},
			"grants": grantList("read tickets")},
	}}
	srv := httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(srv.Close)
	if err := appsettings.Save(appsettings.Settings{ServerURL: srv.URL + "/query", APIKey: "token-1"}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = appsettings.Save(appsettings.Settings{}) })
	return s
}

func (s *requestServer) serve(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, _ := io.ReadAll(r.Body)
	var body map[string]any
	_ = json.Unmarshal(raw, &body)
	w.Header().Set("Content-Type", "application/json")
	reply := func(v any) { _ = json.NewEncoder(w).Encode(v) }
	if r.URL.Path == "/plugins/permissions/decide" {
		body["path"] = r.URL.Path
		s.posts = append(s.posts, body)
		if s.refuse != "" {
			w.WriteHeader(http.StatusForbidden)
			reply(map[string]any{"error": s.refuse})
			return
		}
		for _, g := range body["grants"].([]any) {
			g := g.(map[string]any)
			s.rules[g["action"].(string)+" "+g["resource"].(string)] = map[string]string{"approve": "allow", "deny": "deny"}[body["decision"].(string)]
		}
		if len(s.rules) == len(gitManifest) {
			s.rows[0]["state"] = map[string]any{"name": "approved"}
		}
		reply(map[string]any{"decided": 1})
		return
	}
	if strings.HasPrefix(r.URL.Path, "/accessrequests/") {
		body["path"] = r.URL.Path
		s.posts = append(s.posts, body)
		if s.refuse != "" {
			w.WriteHeader(http.StatusBadRequest)
			reply(map[string]any{"error": s.refuse})
			return
		}
		state := "approved"
		if strings.HasSuffix(r.URL.Path, "deny") {
			state = "denied"
		}
		for _, row := range s.rows {
			if row["id"] == body["id"] {
				row["state"] = map[string]any{"name": state}
			}
		}
		reply(map[string]any{"approved": state == "approved", "denied": state == "denied", "mode": body["mode"]})
		return
	}
	q, _ := body["query"].(string)
	data := map[string]any{}
	switch {
	case strings.Contains(q, "{ accessRequests"):
		rows := []map[string]any{}
		for _, row := range s.rows {
			if !strings.Contains(q, "filter") || strings.Contains(q, row["id"].(string)) {
				rows = append(rows, row)
			}
		}
		data["accessRequests"] = rows
	case strings.Contains(q, "declaredPermissions"):
		plugin := map[string]any{"name": "git", "status": "needs-permissions", "statusMessage": "access request req-git", "declaredPermissions": gitManifest}
		if strings.Contains(q, `"mci"`) {
			plugin = map[string]any{"name": "mci", "status": "ready", "declaredPermissions": grantList("read tickets")}
		}
		data["plugins"] = []any{plugin}
	case strings.Contains(q, "rolePermissions("):
		rules := []any{map[string]any{"action": "read", "resource": "tickets", "effect": "allow"}}
		if strings.Contains(q, "r-git") {
			rules = nil
			for name, effect := range s.rules {
				g := grantList(name)[0].(map[string]any)
				g["effect"] = effect
				rules = append(rules, g)
			}
		}
		data["rolePermissions"] = rules
	case strings.Contains(q, "groupRoles(filter: {name:"):
		id := "r-git"
		if strings.Contains(q, "plugin:mci") {
			id = "r-mci"
		}
		data["groupRoles"] = []any{map[string]any{"id": id}}
	case strings.Contains(q, "plugins("):
		data["plugins"] = []any{
			map[string]any{"name": "git", "identity": "u-git"}, map[string]any{"name": "mci", "identity": "u-mci"},
		}
	case strings.Contains(q, "groupRoles("):
		if !s.noRoles {
			data["groupRoles"] = []any{
				map[string]any{"id": "r-mci", "groupId": "g0", "name": "plugin:mci"},
				map[string]any{"id": "r-git", "groupId": "g0", "name": "plugin:git"},
			}
		}
	}
	reply(map[string]any{"data": data})
}

func (s *requestServer) posted() []map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]map[string]any(nil), s.posts...)
}

// requestsPage is the approvals page in a window, with frames pumped.
type requestsPage struct {
	*testing.T
	page  *AccessRequests
	frame func()
}

func openRequestsPage(t *testing.T) requestsPage {
	t.Helper()
	theme.SetTheme(themes.Light())
	page := unmountAtEnd(t, NewAccessRequests())
	mw := newTestWindow(t, page)
	page.refresh()
	p := requestsPage{T: t, page: page, frame: func() {
		mw.LayoutIfChanged(1000, 700)
		mw.UpdateRoot()
	}}
	p.until("the rows", func() bool { return len(page.tree.VisibleNodes()) == 2 })
	return p
}

func (p requestsPage) until(what string, ok func() bool) {
	p.Helper()
	testwait.Until(p.T, 5*time.Second, what, func() bool { p.frame(); return ok() })
}

func (p requestsPage) row(label string) *inputs.TreeNode {
	p.Helper()
	for _, n := range p.page.tree.VisibleNodes() {
		if n.Label == label {
			return n
		}
	}
	p.Fatalf("no row %q", label)
	return nil
}

func (p requestsPage) press(label, button string) {
	p.Helper()
	for _, b := range findButtons(p.page.cellFor(p.row(label), 3)) {
		if b.Text == button {
			b.TriggerClick()
			return
		}
		for _, it := range b.Menu {
			if it.Label == button {
				it.OnClick()
				return
			}
		}
	}
	p.Fatalf("row %q offers no %q", label, button)
}

// askGit opens the approval card on git's request, as the tickets detail does.
func (p requestsPage) askGit(ask cards.AccessAsk) {
	p.Helper()
	p.page.ask(p.row("git").Record["request"].(accessrequests.Request), ask)
}

func (p requestsPage) cardVisible(id string) bool {
	w := core.FindByID(p.page.card, id)
	return w != nil && w.Base().IsVisible()
}

func (p requestsPage) cardButton(id string) *inputs.Button {
	p.Helper()
	b, _ := core.FindByID(p.page.card, id).(*inputs.Button)
	if b == nil {
		p.Fatalf("no button %s", id)
	}
	return b
}

// TestAccessRequestsColumnsHoldTheirValues pins each value under its own
// header, in the cells the table draws and in the texts behind them. The
// texts are indexed by column with the label's column included, and leaving
// that one out put the state under Origin.
func TestAccessRequestsColumnsHoldTheirValues(t *testing.T) {
	newRequestServer(t)
	p := openRequestsPage(t)
	want := map[string][]string{
		"git": {"git", "2 permissions", "Open"},
		"Ada": {"Ada", "Join editor", "Open"},
	}
	for label, texts := range want {
		if got := p.row(label).Texts; strings.Join(got, "|") != strings.Join(texts, "|") {
			t.Errorf("row %s texts = %v, want %v", label, got, texts)
		}
		for col, want := range texts[:2] {
			if l, _ := p.page.cellFor(p.row(label), col).(*inputs.Label); l == nil || l.Text != want {
				t.Errorf("row %s column %d draws %v, want %q", label, col, l, want)
			}
		}
		if chip, _ := p.page.cellFor(p.row(label), 2).(*inputs.Chip); chip == nil || chip.Text != texts[2] {
			t.Errorf("row %s draws no %q chip", label, texts[2])
		}
	}
	if got := p.page.count.Text; got != "2 open requests" {
		t.Errorf("count = %q", got)
	}
}

// The approval card, which the tickets detail shows too, approves a whole
// plugin request with no role to pick: it goes to plugin:<name>.
func TestAccessRequestsApprovePluginNeedsNoRole(t *testing.T) {
	s := newRequestServer(t)
	p := openRequestsPage(t)
	p.askGit(cards.AskApprove)
	if !p.page.decision.IsOpen() || p.page.decision.Title != "Approve access for git?" {
		t.Fatalf("dialog open = %v, title %q", p.page.decision.IsOpen(), p.page.decision.Title)
	}
	if len(s.posted()) != 0 {
		t.Fatal("the row's Approve decided before the permissions were shown")
	}
	p.until("the approve button", func() bool { return p.cardVisible("btnApproveMembership") })
	for _, id := range []string{"cardRolePicker", "btnExtend", "btnNewRole", "btnDeny"} {
		if p.cardVisible(id) {
			t.Errorf("%s shows while approving a plugin", id)
		}
	}
	p.cardButton("btnApproveMembership").TriggerClick()
	p.until("the row to leave", func() bool { return len(p.page.tree.VisibleNodes()) == 1 })
	posts := s.posted()
	if len(posts) != 1 || posts[0]["id"] != "req-git" || posts[0]["mode"] != "extend_role" || posts[0]["role_id"] != "r-git" {
		t.Errorf("posts = %v, want one extend_role of req-git onto r-git", posts)
	}
	if p.page.decision.IsOpen() {
		t.Error("the dialog stayed open after the decision")
	}
}

func TestAccessRequestsApproveMembership(t *testing.T) {
	s := newRequestServer(t)
	p := openRequestsPage(t)
	p.press("Ada", "Approve")
	p.until("the approve button", func() bool { return p.cardVisible("btnApproveMembership") })
	p.cardButton("btnApproveMembership").TriggerClick()
	p.until("the row to leave", func() bool { return len(p.page.tree.VisibleNodes()) == 1 })
	if posts := s.posted(); len(posts) != 1 || posts[0]["mode"] != "membership" {
		t.Errorf("posts = %v, want one membership", posts)
	}
}

func TestAccessRequestsDenyWantsAReason(t *testing.T) {
	s := newRequestServer(t)
	p := openRequestsPage(t)
	p.press("Ada", "Deny…")
	p.until("the reason field", func() bool { return p.cardVisible("cardReason") })
	if p.cardVisible("btnApproveMembership") {
		t.Error("Approve shows while denying")
	}
	p.cardButton("btnDenyConfirm").TriggerClick()
	p.frame()
	if !p.cardVisible("cardError") || len(s.posted()) != 0 {
		t.Fatalf("denied without a reason: posts %v", s.posted())
	}
	core.FindByID(p.page.card, "cardReason").(*inputs.TextInput).SetText("not yet")
	p.cardButton("btnDenyConfirm").TriggerClick()
	p.until("the row to leave", func() bool { return len(p.page.tree.VisibleNodes()) == 1 })
	if posts := s.posted(); len(posts) != 1 || posts[0]["reason"] != "not yet" {
		t.Errorf("posts = %v, want one denial with its reason", posts)
	}
}

// A refusal stays on screen with the button, so it can be tried again.
func TestAccessRequestsRefusalShows(t *testing.T) {
	s := newRequestServer(t)
	s.refuse = "only signed-in people decide"
	p := openRequestsPage(t)
	p.askGit(cards.AskApprove)
	p.until("the approve button", func() bool { return p.cardVisible("btnApproveMembership") })
	p.cardButton("btnApproveMembership").TriggerClick()
	p.until("the refusal", func() bool { return p.cardVisible("cardError") })
	if got := core.FindByID(p.page.card, "cardError").(*inputs.Notice).Body; !strings.Contains(got, s.refuse) {
		t.Errorf("notice = %q, want the server's reason", got)
	}
	if !p.page.decision.IsOpen() || !p.cardVisible("btnApproveMembership") {
		t.Error("the dialog or its button went after a refusal")
	}
}

func TestAccessRequestsMissingPluginRoleIsNamed(t *testing.T) {
	s := newRequestServer(t)
	s.noRoles = true
	p := openRequestsPage(t)
	p.askGit(cards.AskApprove)
	p.until("the approve button", func() bool { return p.cardVisible("btnApproveMembership") })
	p.cardButton("btnApproveMembership").TriggerClick()
	p.until("the error", func() bool { return p.cardVisible("cardError") })
	if got := core.FindByID(p.page.card, "cardError").(*inputs.Notice).Body; !strings.Contains(got, "plugin:git") {
		t.Errorf("notice = %q, want the missing role named", got)
	}
	if len(s.posted()) != 0 {
		t.Error("an approval was sent without a role")
	}
}

// A finished request lists only under its own state and offers no decision.
func TestAccessRequestsFinishedOfferNoDecision(t *testing.T) {
	s := newRequestServer(t)
	s.rows[1]["state"] = map[string]any{"name": "approved"}
	theme.SetTheme(themes.Light())
	page := unmountAtEnd(t, NewAccessRequests())
	mw := newTestWindow(t, page)
	p := requestsPage{T: t, page: page, frame: func() {
		mw.LayoutIfChanged(1000, 700)
		mw.UpdateRoot()
	}}
	page.refresh()
	p.until("the rows", func() bool { return len(page.tree.VisibleNodes()) == 1 })
	p.page.state.SetSelected(1, true)
	p.page.renderList()
	p.frame()
	buttons := findButtons(p.page.cellFor(p.row("Ada"), 3))
	if len(buttons) != 1 || buttons[0].Text != "Details" {
		t.Fatalf("finished row buttons = %v, want Details only", buttons)
	}
	buttons[0].TriggerClick()
	p.until("the request", func() bool { return p.cardVisible("cardWhat") })
	for i := 0; i < 5; i++ {
		p.frame()
	}
	for _, id := range []string{"cardModes", "btnApproveMembership", "btnDeny"} {
		if p.cardVisible(id) {
			t.Errorf("%s shows on an approved request", id)
		}
	}
}

// The plugins page holds the requests in a dialog it declares: opening it
// reads them, building the page does not.
func TestPluginsOpensAccessRequests(t *testing.T) {
	newRequestServer(t)
	plugins := unmountAtEnd(t, NewPlugins())
	mw := newTestWindow(t, plugins)
	page, _ := core.FindByID(plugins, "access-requests").(*AccessRequests)
	dlg, _ := core.FindByID(plugins, "access-requests-dialog").(*dialogs.Dialog)
	if page == nil || dlg == nil || dlg.IsOpen() {
		t.Fatalf("page %v, dialog %v: want both declared and the dialog closed", page, dlg)
	}
	frame := func() {
		mw.LayoutIfChanged(1200, 800)
		mw.UpdateRoot()
	}
	frame()
	plugins.openAccessRequests()
	testwait.UntilDo(t, 5*time.Second, "the rows", frame, func() bool { return len(page.tree.VisibleNodes()) == 2 })
	if !dlg.IsOpen() {
		t.Error("the dialog is not open")
	}
}

func TestPluginTrustWord(t *testing.T) {
	for verdict, want := range map[string]string{"approved": "trusted", "pending": "pending", "rejected": "rejected", "": ""} {
		if got := pluginTrustWord(verdict); got != want {
			t.Errorf("pluginTrustWord(%q) = %q, want %q", verdict, got, want)
		}
	}
}
