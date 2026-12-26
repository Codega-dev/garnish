package pages

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"example.com/garnish/app/access"
	"example.com/garnish/app/appsettings"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/mainwindow"
)

const (
	accessDialogViewportW = 1400
	accessDialogViewportH = 900
)

// accessDialogFrame runs one app frame the way cmd/garnish does:
// LayoutIfChanged first, then UpdateRoot.
func accessDialogFrame(mw *mainwindow.MainWindow) {
	mw.LayoutIfChanged(accessDialogViewportW, accessDialogViewportH)
	mw.UpdateRoot()
}

func accessDialogFrames(mw *mainwindow.MainWindow, n int) {
	for i := 0; i < n; i++ {
		accessDialogFrame(mw)
	}
}

// openAccessForDialogTests builds a signed-in shell on a stub server, stages
// the Access page with fixed groups, a hand-held member in the sales group
// and an unheld role in the sales group, then selects the Access rail entry
// and the sales group. It returns the page, its window, the member and the
// role, and the test server for pointing dialog bodies at.
func openAccessForDialogTests(t *testing.T) (*Access, *mainwindow.MainWindow, access.Member, access.RoleSummary, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{}}`))
	}))
	t.Cleanup(srv.Close)
	if err := appsettings.Save(appsettings.Settings{ServerURL: srv.URL + "/query", APIKey: "token-1"}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = appsettings.Save(appsettings.Settings{}) })

	shell := newTestShell(t)
	mw := newTestWindow(t, shell)
	accessDialogFrame(mw)

	page, ok := core.FindByID(shell, "access").(*Access)
	if !ok || page == nil {
		t.Fatal("access page not found in shell")
	}
	// Keep OnAppear from loading groups from the server.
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
	role := access.RoleSummary{ID: "r-sales", GroupID: "sales", Name: "viewer", MemberCount: 0}
	page.roles.setData([]access.RoleSummary{role})
	page.showGroups(groups)

	rail := mainShellOf(t, shell)
	if idx := railIndexOf(rail, "access"); idx < 0 {
		t.Fatal("access page not in rail")
	} else {
		rail.Select(idx)
	}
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
	accessDialogFrames(mw, 5)
	return page, mw, member, role, srv
}

// assertDialogCentred runs five app frames after a dialog has been opened
// through the page and asserts the dialog kept the bounds it opened with:
// unchanged, non-zero height, centred horizontally, inside the viewport.
func assertDialogCentred(t *testing.T, mw *mainwindow.MainWindow, id string, dlg core.Widget) {
	t.Helper()
	before := dlg.Bounds()
	accessDialogFrames(mw, 5)
	after := dlg.Bounds()
	if after != before {
		t.Errorf("%s: bounds moved from %+v to %+v over five frames", id, before, after)
	}
	if after.H <= 0 {
		t.Errorf("%s: height %d, want above zero (bounds %+v)", id, after.H, after)
	}
	if wantX := (accessDialogViewportW - after.W) / 2; after.X != wantX {
		t.Errorf("%s: X = %d, want (1400 - W) / 2 = %d (bounds %+v)", id, after.X, wantX, after)
	}
	if after.X < 0 || after.Y < 0 || after.X+after.W > accessDialogViewportW || after.Y+after.H > accessDialogViewportH {
		t.Errorf("%s: bounds %+v escape viewport 0,0,%d,%d", id, after, accessDialogViewportW, accessDialogViewportH)
	}
}

func TestAccessDialogsStayCentred(t *testing.T) {
	page, mw, member, role, srv := openAccessForDialogTests(t)
	personBody := page.people.personBody
	if personBody == nil {
		t.Fatal("access-people has no person body")
	}
	// Point the person body (and its Check body) at the test server, as
	// openCheck reads groups through them.
	client := func() (*access.Client, error) {
		return access.New(srv.URL+"/query", "token-1")
	}
	personBody.client = client
	if personBody.checkBody != nil {
		personBody.checkBody.client = client
	}

	cases := []struct {
		id    string
		dlg   core.Widget
		open  func()
		close func()
	}{
		{
			id:  "people-add-dialog",
			dlg: page.people.addDialog,
			open: func() {
				page.people.openAdd()
			},
			close: page.people.cancelAdd,
		},
		{
			id:  "people-person-dialog",
			dlg: page.people.personDialog,
			open: func() {
				page.people.openPerson(member)
			},
			close: page.people.closePerson,
		},
		{
			id:  "people-remove-confirm",
			dlg: page.people.confirm,
			open: func() {
				page.people.askRemove(member)
			},
			close: page.people.cancelRemove,
		},
		{
			id:  "access-person-confirm",
			dlg: personBody.confirm,
			open: func() {
				page.people.openPerson(member)
				person := personFromMember(member)
				person.KeysAvailable = true
				personBody.setPerson(person)
				personBody.askToggleAccount()
			},
			close: func() {
				personBody.cancelConfirm()
				page.people.closePerson()
			},
		},
		{
			id:  "access-person-check-dialog",
			dlg: personBody.checkDialog,
			open: func() {
				page.people.openPerson(member)
				personBody.openCheck()
			},
			close: func() {
				personBody.closeCheck()
				page.people.closePerson()
			},
		},
		{
			id:  "roles-new-dialog",
			dlg: page.roles.newDialog,
			open: func() {
				page.roles.openNew()
			},
			close: page.roles.cancelNew,
		},
		{
			id:  "roles-delete-confirm",
			dlg: page.roles.delDialog,
			open: func() {
				page.roles.askDelete(role)
			},
			close: page.roles.cancelDelete,
		},
	}
	for _, tc := range cases {
		tc.open()
		assertDialogCentred(t, mw, tc.id, tc.dlg)
		tc.close()
	}
}

// TestAccessClosedDialogsTakeNoRoom lays a bare Access page out in its own
// window rather than a full shell: the invariant is about the composites'
// flow, not the rail, and a second full shell would bust the -short
// shell-build budget. Dialogs are never opened here, so they are closed.
func TestAccessClosedDialogsTakeNoRoom(t *testing.T) {
	page := NewAccess()
	page.loaded = true
	groups := []access.Group{
		{ID: "sys", Name: "System", Path: "system", Kind: "system"},
		{ID: "acme", Name: "Acme", Path: "system.acme", Kind: "user"},
		{ID: "sales", Name: "Sales", Path: "system.acme.sales", Kind: "user"},
	}
	page.people.setData(groups, []access.Member{
		{MembershipID: "here-hand", UserID: "u1", Name: "Alice", Email: "alice@acme.test",
			Kind: "human", GroupID: "sales", GroupName: "Sales", RoleName: "editor"},
	})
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

	addBtn, ok := core.FindByID(page, "people-add").(core.Widget)
	if !ok || addBtn == nil {
		t.Fatal("people-add button not found")
	}
	if page.people == nil {
		t.Fatal("access page has no people composite")
	}
	if addBtn.Bounds().Y+addBtn.Bounds().H != page.people.Bounds().Y+page.people.Bounds().H {
		t.Errorf("people-add bottom edge %d != access-people bottom edge %d (button %+v, people %+v)",
			addBtn.Bounds().Y+addBtn.Bounds().H, page.people.Bounds().Y+page.people.Bounds().H,
			addBtn.Bounds(), page.people.Bounds())
	}

	page.tabs.Select(1)
	accessDialogFrames(mw, 5)

	newBtn, ok := core.FindByID(page, "roles-new").(core.Widget)
	if !ok || newBtn == nil {
		t.Fatal("roles-new button not found")
	}
	if page.roles == nil {
		t.Fatal("access page has no roles composite")
	}
	if newBtn.Bounds().Y+newBtn.Bounds().H != page.roles.Bounds().Y+page.roles.Bounds().H {
		t.Errorf("roles-new bottom edge %d != access-roles bottom edge %d (button %+v, roles %+v)",
			newBtn.Bounds().Y+newBtn.Bounds().H, page.roles.Bounds().Y+page.roles.Bounds().H,
			newBtn.Bounds(), page.roles.Bounds())
	}
}
