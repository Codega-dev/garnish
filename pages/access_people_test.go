package pages

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/garnish/internal/testwait"

	"example.com/garnish/app/access"
	"example.com/garnish/app/appsettings"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

func accessPeopleFixture() *AccessPeople {
	groups := []access.Group{
		{ID: "sys", Name: "System", Path: "system", Kind: "system"},
		{ID: "acme", Name: "Acme", Path: "system.acme", Kind: "user"},
		{ID: "sales", Name: "Sales", Path: "system.acme.sales", Kind: "user"},
		{ID: "support", Name: "Support", Path: "system.acme.support", Kind: "user"},
	}
	members := []access.Member{
		{MembershipID: "here-hand", UserID: "u1", Name: "Alice", Email: "alice@acme.test", Kind: "human", GroupID: "sales", GroupName: "Sales", RoleName: "editor"},
		{MembershipID: "here-managed", UserID: "u2", Name: "Rob", Email: "rob@acme.test", Kind: "human", GroupID: "sales", GroupName: "Sales", RoleID: "r2", RoleName: "admin", RoleException: true, RoleDenies: true, Origin: "connection:entra"},
		{MembershipID: "above", UserID: "u3", Name: "Cara", Email: "cara@acme.test", Kind: "human", GroupID: "acme", GroupName: "Acme", RoleName: "owner"},
		{MembershipID: "sibling", UserID: "u4", Name: "Sam", Email: "sam@acme.test", Kind: "human", GroupID: "support", GroupName: "Support", RoleName: "viewer"},
	}
	p := NewAccessPeople()
	p.setData(groups, members)
	return p
}

func treeChildLabels(p *AccessPeople) []string {
	nodes := p.tree.VisibleNodes()
	out := make([]string, 0, len(nodes))
	for _, n := range nodes {
		out = append(out, n.Label)
	}
	return out
}

func rowNode(p *AccessPeople, label string) *inputs.TreeNode {
	for _, n := range p.tree.VisibleNodes() {
		if n.Label == label {
			return n
		}
	}
	return nil
}

func TestAccessPeopleTwoSectionsAndEmptyGroup(t *testing.T) {
	p := accessPeopleFixture()
	p.ShowGroup("sales")
	labels := treeChildLabels(p)
	has := func(want string) bool {
		for _, got := range labels {
			if got == want {
				return true
			}
		}
		return false
	}
	if !has("Direct members (2)") {
		t.Errorf("labels = %v, want section \"Direct members (2)\"", labels)
	}
	if !has("Indirect members (1)") {
		t.Errorf("labels = %v, want section \"Indirect members (1)\"", labels)
	}
	if has("Sam") {
		t.Errorf("labels = %v, sibling-group member leaked in", labels)
	}

	p.ShowGroup("sys")
	labels = treeChildLabels(p)
	if len(labels) != 2 || labels[0] != "Direct members (0)" || labels[1] != "Nobody holds a role here yet." {
		t.Fatalf("empty group labels = %v, want section title and empty message", labels)
	}
	for _, got := range labels {
		if got == "Indirect members (0)" {
			t.Fatalf("empty group rendered an above section: %v", labels)
		}
	}
}

func TestAccessPeopleManagedAndAboveOfferNoRemove(t *testing.T) {
	p := accessPeopleFixture()
	p.ShowGroup("sales")

	alice := rowNode(p, "Alice")
	if alice == nil {
		t.Fatal("Alice row missing")
	}
	aliceActions := findButtons(p.cellFor(alice, 3))
	if !hasButtonText(aliceActions, "Open") || !hasButtonText(aliceActions, "Remove") {
		t.Fatalf("hand-added member actions = %v, want Open and Remove", aliceActions)
	}

	rob := rowNode(p, "Rob")
	if rob == nil {
		t.Fatal("Rob row missing")
	}
	if got := findButtons(p.cellFor(rob, 3)); len(got) != 1 || got[0].Text != "Open" {
		t.Errorf("managed member actions = %v, want Open only", got)
	}
	box, ok := p.cellFor(rob, 2).(*cellBox)
	if !ok {
		t.Fatalf("managed source cell = %#v, want composed source with lock", p.cellFor(rob, 2))
	}
	var lock *inputs.Button
	for _, k := range box.Children() {
		if b, ok := k.(*inputs.Button); ok {
			lock = b
		}
	}
	if lock == nil || lock.Tooltip != "Managed by the entra sync. Remove it in the identity provider." {
		t.Errorf("managed lock = %#v, want tooltip naming the entra sync", lock)
	}

	cara := rowNode(p, "Cara")
	if cara == nil {
		t.Fatal("Cara row missing")
	}
	if got := findButtons(p.cellFor(cara, 3)); len(got) != 1 || got[0].Text != "Open" {
		t.Errorf("above member actions = %v, want Open only", got)
	}
}

func findButtons(w core.Widget) []*inputs.Button {
	if b, ok := w.(*inputs.Button); ok {
		return []*inputs.Button{b}
	}
	if box, ok := w.(*cellBox); ok {
		var out []*inputs.Button
		for _, k := range box.Children() {
			if b, ok := k.(*inputs.Button); ok {
				out = append(out, b)
			}
		}
		return out
	}
	return nil
}

func hasButtonText(bs []*inputs.Button, text string) bool {
	for _, b := range bs {
		if b.Text == text {
			return true
		}
	}
	return false
}

func TestAccessPeopleDisabledMarker(t *testing.T) {
	p := NewAccessPeople()
	p.setData(
		[]access.Group{{ID: "sales", Name: "Sales", Path: "system.acme.sales"}},
		[]access.Member{
			{MembershipID: "dis", UserID: "u1", Name: "Dee", Email: "dee@acme.test", Kind: "human", GroupID: "sales", GroupName: "Sales", RoleName: "editor", Disabled: true},
			{MembershipID: "en", UserID: "u2", Name: "Eve", Email: "eve@acme.test", Kind: "human", GroupID: "sales", GroupName: "Sales", RoleName: "editor"},
		},
	)
	p.ShowGroup("sales")
	var disabledChip, enabledChip *inputs.Chip
	for _, n := range p.tree.VisibleNodes() {
		if n.Label == "Dee" {
			box, ok := p.cellFor(n, 0).(*cellBox)
			if !ok {
				t.Fatalf("disabled member person cell = %#v, want composed cell", p.cellFor(n, 0))
			}
			for _, k := range box.Children() {
				if c, ok := k.(*inputs.Chip); ok && c.ID() == "people-dis-disabled" {
					disabledChip = c
				}
			}
		}
		if n.Label == "Eve" {
			box, ok := p.cellFor(n, 0).(*cellBox)
			if !ok {
				t.Fatalf("enabled member person cell = %#v, want composed cell", p.cellFor(n, 0))
			}
			for _, k := range box.Children() {
				if c, ok := k.(*inputs.Chip); ok && c.ID() == "people-en-disabled" {
					enabledChip = c
				}
			}
		}
	}
	if disabledChip == nil || disabledChip.Text != "Disabled" {
		t.Fatalf("disabled member chip = %#v, want chip with text Disabled", disabledChip)
	}
	if enabledChip != nil {
		t.Errorf("enabled member has a Disabled chip: %#v", enabledChip)
	}
}

func TestAccessPeoplePreAttachedRowsCarryNoCellWidgets(t *testing.T) {
	// The row nodes are data only: cells come from the declared CellFor
	// renderer, not from node.Cells assigned in Go.
	p := accessPeopleFixture()
	p.ShowGroup("sales")
	for _, n := range p.tree.VisibleNodes() {
		if len(n.Cells) != 0 {
			t.Fatalf("row %q carries hand-built Cells: %v", n.Label, n.Cells)
		}
	}
}

func TestAccessPeopleRowsStampThroughSource(t *testing.T) {
	p := accessPeopleFixture()
	p.ShowGroup("sales")
	if p.tree.Source() == nil {
		t.Fatal("people tree source is nil, want a bound SliceSource")
	}
	if p.tree.Root() != nil {
		t.Fatal("people tree Root() is non-nil, want rows stamped through the source")
	}
	wantSales := []string{"Direct members (2)", "Alice", "Rob", "Indirect members (1)", "Cara"}
	if got := treeChildLabels(p); len(got) != len(wantSales) {
		t.Fatalf("sales labels = %v, want %v", got, wantSales)
	} else {
		for i, want := range wantSales {
			if got[i] != want {
				t.Fatalf("sales labels = %v, want %v", got, wantSales)
			}
		}
	}

	p.ShowGroup("sys")
	wantSys := []string{"Direct members (0)", "Nobody holds a role here yet."}
	if got := treeChildLabels(p); len(got) != len(wantSys) {
		t.Fatalf("sys labels = %v, want %v", got, wantSys)
	} else {
		for i, want := range wantSys {
			if got[i] != want {
				t.Fatalf("sys labels = %v, want %v", got, wantSys)
			}
		}
	}

	p.ShowGroup("sales")
	if got := treeChildLabels(p); len(got) != len(wantSales) {
		t.Fatalf("sales again labels = %v, want %v", got, wantSales)
	} else {
		for i, want := range wantSales {
			if got[i] != want {
				t.Fatalf("sales again labels = %v, want %v", got, wantSales)
			}
		}
	}
}

func TestAccessPeopleAddPeopleButtonAndEmptyConfirmWritesNothing(t *testing.T) {
	p := accessPeopleFixture()
	p.ShowGroup("sales")

	// The page itself carries exactly one button labelled "Add people", and
	// it is the primary (Filled) action.
	var addButtons []*inputs.Button
	for _, w := range p.Children() {
		if b, ok := w.(*inputs.Button); ok && b.Text == "Add people" {
			addButtons = append(addButtons, b)
		}
	}
	if len(addButtons) != 1 {
		t.Fatalf("page Add people buttons = %d, want exactly 1", len(addButtons))
	}
	if addButtons[0].Variant != theme.ButtonFilled {
		t.Errorf("Add people button variant = %v, want Filled (the page's single primary button)", addButtons[0].Variant)
	}

	p.openAdd()
	if p.addDialog.Title != "Add people to Acme / Sales" {
		t.Errorf("dialog title = %q, want %q", p.addDialog.Title, "Add people to Acme / Sales")
	}
	if !p.addDialog.IsOpen() {
		t.Fatal("Add people dialog did not open")
	}

	before := append([]access.Member(nil), p.fixedMem...)
	p.confirmAdd()
	if p.addBody.status.Text == "" {
		t.Error("confirming with no entry left the status empty, want a reason")
	}
	if !p.addDialog.IsOpen() {
		t.Error("dialog closed on a refused confirm")
	}
	if len(p.fixedMem) != len(before) {
		t.Errorf("members changed = %d, want unchanged %d", len(p.fixedMem), len(before))
	}
	p.cancelAdd()
	if p.addDialog.IsOpen() {
		t.Error("cancel did not close the dialog")
	}
}

type addPeopleServer struct {
	*httptest.Server
	mu        sync.Mutex
	queries   []string
	addCalls  []map[string]any
	refuse    int
	refuseMsg string
}

func newAddPeopleServer(t *testing.T, refuse int, refuseMsg string) *addPeopleServer {
	t.Helper()
	s := &addPeopleServer{refuse: refuse, refuseMsg: refuseMsg}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/access/add-people" {
			var m map[string]any
			_ = json.Unmarshal(body, &m)
			s.mu.Lock()
			s.addCalls = append(s.addCalls, m)
			s.mu.Unlock()
			if refuse != 0 && m["dry_run"] == false {
				w.WriteHeader(refuse)
				_ = json.NewEncoder(w).Encode(map[string]any{"error": refuseMsg})
				return
			}
			entries, _ := m["entries"].([]any)
			steps := make([]map[string]any, 0, len(entries))
			for i, e := range entries {
				kind := "invite"
				if i == 0 {
					kind = "membership"
				}
				steps = append(steps, map[string]any{"entry": e, "kind": kind})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"written": m["dry_run"] != true, "steps": steps})
			return
		}
		var req struct {
			Query string `json:"query"`
		}
		_ = json.Unmarshal(body, &req)
		s.mu.Lock()
		s.queries = append(s.queries, req.Query)
		s.mu.Unlock()
		q := req.Query
		switch {
		case strings.Contains(q, "groupRoles"):
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"groupRoles": []map[string]any{
				{"id": "r-view", "groupId": "sales", "name": "viewer"},
				{"id": "r-ed", "groupId": "sales", "name": "editor"},
			}}})
		case strings.Contains(q, "rolePermissions"):
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"rolePermissions": []map[string]any{
				{"groupRoleId": "r-ed", "resource": "tickets", "action": "delete"},
			}}})
		case strings.Contains(q, "memberships"):
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"memberships": []map[string]any{}}})
		case strings.Contains(q, "groups"):
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"groups": []map[string]any{
				{"id": "sys", "name": "System", "path": "system", "kind": "system"},
				{"id": "acme", "name": "Acme", "path": "system.acme", "kind": "user"},
				{"id": "sales", "name": "Sales", "path": "system.acme.sales", "kind": "user"},
			}}})
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{}})
		}
	}))
	t.Cleanup(s.Server.Close)
	return s
}

func waitForAddPeople(t *testing.T, cond func() bool, what string) {
	t.Helper()
	testwait.Until(t, 5*time.Second, what, cond)
}

func openAddPeopleDialog(t *testing.T, srv *addPeopleServer) *AccessPeople {
	t.Helper()
	if err := appsettings.Save(appsettings.Settings{ServerURL: srv.URL + "/query", APIKey: "token-1"}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = appsettings.Save(appsettings.Settings{}) })
	p := NewAccessPeople()
	p.setGroups([]access.Group{
		{ID: "sys", Name: "System", Path: "system", Kind: "system"},
		{ID: "acme", Name: "Acme", Path: "system.acme", Kind: "user"},
		{ID: "sales", Name: "Sales", Path: "system.acme.sales", Kind: "user"},
	})
	p.ShowGroup("sales")
	waitForAddPeople(t, func() bool { return len(p.tree.VisibleNodes()) > 0 }, "people tree")
	p.openAdd()
	if !p.addDialog.IsOpen() {
		t.Fatal("dialog did not open")
	}
	waitForAddPeople(t, func() bool {
		return len(p.addBody.roles.Options) == 2 && p.addBody.roles.Options[0] == "editor"
	}, "role list")
	return p
}

func TestAccessPeopleAddPeopleServerDrivenConfirm(t *testing.T) {
	srv := newAddPeopleServer(t, 0, "")
	p := openAddPeopleDialog(t, srv)
	p.addBody.entries.SetValues([]string{"lee@acme.example", "bea@acme.example"})
	p.addBody.onEntriesChanged()
	p.addBody.roles.SetValue("editor")
	p.addBody.onRoleChanged(inputs.RadioChangeEvent{Index: 0, Value: "editor"})
	waitForAddPeople(t, func() bool {
		return strings.Contains(p.addBody.what.Text, "lee@acme.example has an account and gets editor now") &&
			strings.Contains(p.addBody.what.Text, "bea@acme.example has not signed in yet and gets editor at first sign-in")
	}, "preview lines")
	// One line per server step, followed by the reach sentence.
	lines := strings.Split(p.addBody.what.Text, "\n")
	if len(lines) < 3 || !strings.Contains(lines[2], "A role held here reaches Sales only") {
		t.Fatalf("what lines = %v, want two step lines then the reach sentence", lines)
	}
	p.confirmAdd()
	waitForAddPeople(t, func() bool { return !p.addDialog.IsOpen() }, "dialog close on written")
	srv.mu.Lock()
	defer srv.mu.Unlock()
	if len(srv.addCalls) != 2 {
		t.Fatalf("add-people calls = %v, want one dry run and one real call", srv.addCalls)
	}
	if srv.addCalls[0]["dry_run"] != true || srv.addCalls[1]["dry_run"] != false {
		t.Fatalf("dry_run flags = %v, want true then false", srv.addCalls)
	}
	if srv.addCalls[1]["group_id"] != "sales" || srv.addCalls[1]["role_id"] != "r-ed" {
		t.Fatalf("real call = %v, want sales r-ed", srv.addCalls[1])
	}
	for _, q := range srv.queries {
		if strings.Contains(q, "users") || strings.Contains(q, "createMemberships") || strings.Contains(q, "createSignupRules") {
			t.Errorf("forbidden GraphQL request in add flow: %s", q)
		}
	}
}

func TestAccessPeopleAddPeopleRefusalsKeepDialogOpen(t *testing.T) {
	for _, tc := range []struct {
		status int
		msg    string
	}{
		{http.StatusBadRequest, "invalid entry \"x\""},
		{http.StatusForbidden, "you cannot add people here"},
	} {
		t.Run(tc.msg, func(t *testing.T) {
			srv := newAddPeopleServer(t, tc.status, tc.msg)
			p := openAddPeopleDialog(t, srv)
			p.addBody.entries.SetValues([]string{"lee@acme.example"})
			p.addBody.onEntriesChanged()
			p.addBody.roles.SetValue("editor")
			p.addBody.onRoleChanged(inputs.RadioChangeEvent{Index: 0, Value: "editor"})
			waitForAddPeople(t, func() bool {
				return strings.Contains(p.addBody.what.Text, "lee@acme.example has an account")
			}, "preview line")
			p.confirmAdd()
			waitForAddPeople(t, func() bool { return p.addBody.status.Text == tc.msg }, "refusal status")
			if !p.addDialog.IsOpen() {
				t.Error("dialog closed on refusal")
			}
		})
	}
}

func TestAccessPeopleListScrolls(t *testing.T) {
	groups := []access.Group{
		{ID: "sys", Name: "System", Path: "system", Kind: "system"},
		{ID: "acme", Name: "Acme", Path: "system.acme", Kind: "user"},
	}
	members := make([]access.Member, 0, 40)
	for i := 0; i < 40; i++ {
		members = append(members, access.Member{
			MembershipID: fmt.Sprintf("m%d", i), UserID: fmt.Sprintf("u%d", i),
			Name: fmt.Sprintf("Person %d", i), Kind: "human",
			GroupID: "acme", GroupName: "Acme", RoleName: "editor",
		})
	}
	p := NewAccessPeople()
	p.setData(groups, members)
	p.ShowGroup("acme")
	p.Measure(render.Constraints{MaxW: 900, MaxH: 400})
	p.Layout(render.Rect{X: 0, Y: 0, W: 900, H: 400})
	if !p.tree.ScrollsY() {
		t.Fatal("people-tree does not scroll vertically")
	}
	if p.tree.TotalRowsHeight() <= p.tree.Bounds().H {
		t.Fatalf("rows (%dpx) do not overflow the tree (%dpx)", p.tree.TotalRowsHeight(), p.tree.Bounds().H)
	}
	b := p.tree.Bounds()
	if !p.tree.CanScroll(render.Point{X: b.X + 10, Y: b.Y + 10}, 0, 1) {
		t.Fatal("people-tree reports it cannot scroll down")
	}
	p.tree.ScrollBy(0, 1<<30)
	if _, y := p.tree.ScrollOffset(); y <= 0 {
		t.Fatalf("scroll offset y = %d, want > 0 after scrolling to the end", y)
	}
}
