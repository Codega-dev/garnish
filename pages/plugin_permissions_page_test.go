package pages

import (
	"strings"
	"testing"
	"time"

	"example.com/garnish/cards"
	"example.com/garnish/internal/testwait"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/inputs"
)

// permissionRows reads the rows a permissions card draws, as "write files:
// Waiting [Approve Deny]".
func permissionRows(card *cards.PluginPermissionsCard) []string {
	tree := core.FindByID(card, "pp-tree").(*inputs.Tree)
	var out []string
	for _, n := range tree.VisibleNodes() {
		var buttons []string
		for _, col := range []int{3, 4} {
			for _, b := range findButtons(tree.CellFor(n, col)) {
				buttons = append(buttons, b.Text)
			}
		}
		out = append(out, n.Texts[1]+" "+n.Texts[0]+": "+n.Texts[2]+" ["+strings.Join(buttons, " ")+"]")
	}
	return out
}

func pressPermission(t *testing.T, card *cards.PluginPermissionsCard, permission, button string) {
	t.Helper()
	tree := core.FindByID(card, "pp-tree").(*inputs.Tree)
	for _, n := range tree.VisibleNodes() {
		if n.Texts[1]+" "+n.Texts[0] != permission {
			continue
		}
		for _, col := range []int{3, 4} {
			for _, b := range findButtons(tree.CellFor(n, col)) {
				if b.Text == button {
					b.TriggerClick()
					return
				}
			}
		}
	}
	t.Fatalf("no %s on %q in %v", button, permission, permissionRows(card))
}

func wantRows(t *testing.T, card *cards.PluginPermissionsCard, frame func(), want ...string) {
	t.Helper()
	testwait.UntilDo(t, 5*time.Second, "the rows "+strings.Join(want, ", "), frame, func() bool {
		return strings.Join(permissionRows(card), "|") == strings.Join(want, "|")
	})
}

// A plugin's Permissions button opens that plugin's permissions and nothing
// of any other's, and each one is decided on its own.
func TestPluginPermissionsAreItsOwnAndDecidedOneByOne(t *testing.T) {
	s := newRequestServer(t)
	plugins := unmountAtEnd(t, NewPlugins())
	mw := newTestWindow(t, plugins)
	frame := func() {
		mw.LayoutIfChanged(1200, 800)
		mw.UpdateRoot()
	}
	plugins.OnAppear()
	requests := core.FindByID(plugins, "accessRequestsBtn").(*inputs.Button)
	testwait.UntilDo(t, 5*time.Second, "the open requests' count", frame, func() bool { return requests.Text == "Access requests (2)" })

	tree := core.FindByID(plugins, "Tree1").(*inputs.Tree)
	pick := func(name string) {
		tree.SetSource(&inputs.SliceSource[string]{Items: []string{name}, Key: func(s string) inputs.RowKey { return inputs.RowKey(s) },
			Row: func(s string) inputs.Row {
				return inputs.Row{Key: inputs.RowKey(s), Label: s, Texts: []string{"", s}, Record: map[string]any{"name": s}}
			}})
		testwait.UntilDo(t, 5*time.Second, name+"'s row", frame, func() bool {
			nodes := tree.VisibleNodes()
			return len(nodes) == 1 && nodes[0].Label == name
		})
		tree.Select(tree.VisibleNodes()[0])
	}
	dlg := core.FindByID(plugins, "plugin-permissions-dialog").(*dialogs.Dialog)
	card := core.FindByID(dlg, "plugin-permissions-card").(*cards.PluginPermissionsCard)
	button := core.FindByID(plugins, "permissionsBtn").(*inputs.Button)
	line := core.FindByID(plugins, "accessManifest").(*inputs.Label)

	pick("mci")
	testwait.UntilDo(t, 5*time.Second, "mci's button", frame, button.IsVisible)
	button.TriggerClick()
	wantRows(t, card, frame, "read tickets: Granted []")
	if !dlg.IsOpen() || dlg.Title != "Permissions for mci" {
		t.Errorf("dialog open %v, title %q", dlg.IsOpen(), dlg.Title)
	}
	dlg.Close()

	pick("git")
	testwait.UntilDo(t, 5*time.Second, "git's counts", frame, func() bool { return line.Text == "Permissions: 2 waiting, 1 granted" })
	if got := core.FindByID(plugins, "accessStatus").(*inputs.Label).Text; got != "Waiting for permissions" {
		t.Errorf("status line = %q", got)
	}
	button.TriggerClick()
	wantRows(t, card, frame, "read files: Waiting [Approve Deny]", "write files: Waiting [Approve Deny]", "write channel:git.changed: Granted []")
	if len(s.posted()) != 0 {
		t.Fatal("opening the permissions decided something")
	}
	pressPermission(t, card, "read files", "Approve")
	pressPermission(t, card, "write files", "Deny")
	rows := core.FindByID(card, "pp-tree").(*inputs.Tree)
	testwait.UntilDo(t, 5*time.Second, "the list's layout", frame, func() bool { return rows.Bounds().H > 0 })
	height := rows.Bounds().H
	wantRows(t, card, frame, "read files: Granted []", "write files: Denied [Approve]", "write channel:git.changed: Granted []")
	if got := rows.Bounds().H; got != height {
		t.Errorf("the list went from %dpx to %dpx as rows were decided: the rows below moved", height, got)
	}
	posts := s.posted()
	if len(posts) != 2 {
		t.Fatalf("posts = %v, want two decisions", posts)
	}
	for _, p := range posts {
		grants, _ := p["grants"].([]any)
		if p["path"] != "/plugins/permissions/decide" || p["plugin"] != "git" || len(grants) != 1 {
			t.Errorf("post = %v, want one permission of git", p)
		}
	}
	// The tab and the page's count follow the decisions.
	testwait.UntilDo(t, 5*time.Second, "the counts to follow", frame, func() bool {
		return line.Text == "Permissions: 2 granted, 1 denied" && requests.Text == "Access requests (1)"
	})
	core.FindByID(card, "pp-close").(*inputs.Button).TriggerClick()
	if dlg.IsOpen() {
		t.Error("Close left the dialog open")
	}
}

// Approve all sends every waiting permission at once and leaves the decided
// ones alone.
func TestPluginPermissionsApproveAll(t *testing.T) {
	s := newRequestServer(t)
	p := openRequestsPage(t)
	p.press("git", "Review")
	if !p.page.permissions.IsOpen() || p.page.permissions.Title != "Permissions for git" || p.page.decision.IsOpen() {
		t.Fatalf("permissions open %v (%q), approval card open %v", p.page.permissions.IsOpen(), p.page.permissions.Title, p.page.decision.IsOpen())
	}
	all := core.FindByID(p.page.plugin, "pp-approve-all").(*inputs.Button)
	p.until("Approve all", all.IsVisible)
	if all.Text != "Approve all 2" {
		t.Errorf("button = %q", all.Text)
	}
	all.TriggerClick()
	wantRows(t, p.page.plugin, p.frame, "read files: Granted []", "write files: Granted []", "write channel:git.changed: Granted []")
	posts := s.posted()
	if len(posts) != 1 || posts[0]["decision"] != "approve" || len(posts[0]["grants"].([]any)) != 2 {
		t.Errorf("posts = %v, want one approval of the two waiting", posts)
	}
	if all.IsVisible() {
		t.Error("Approve all stays with nothing waiting")
	}
	p.until("the row to leave the open requests", func() bool { return len(p.page.tree.VisibleNodes()) == 1 })
	if !p.page.permissions.IsOpen() {
		t.Error("the dialog closed before the person closed it")
	}
}

// A refusal says why and puts the row back, buttons included.
func TestPluginPermissionsRefusalPutsTheRowBack(t *testing.T) {
	s := newRequestServer(t)
	p := openRequestsPage(t)
	p.press("git", "Review")
	before := []string{"read files: Waiting [Approve Deny]", "write files: Waiting [Approve Deny]", "write channel:git.changed: Granted []"}
	wantRows(t, p.page.plugin, p.frame, before...)
	s.mu.Lock()
	s.refuse = "not authorized to decide plugin permissions"
	s.mu.Unlock()
	pressPermission(t, p.page.plugin, "read files", "Approve")
	failure := core.FindByID(p.page.plugin, "pp-error").(*inputs.Notice)
	p.until("the refusal", failure.IsVisible)
	if failure.Body != "Not approved: not authorized to decide plugin permissions" {
		t.Errorf("notice = %q", failure.Body)
	}
	wantRows(t, p.page.plugin, p.frame, before...)
}

// Clicking a row opens what it stands for: a plugin's permissions, a
// person's request.
func TestAccessRequestsRowOpensItsRequest(t *testing.T) {
	newRequestServer(t)
	p := openRequestsPage(t)
	p.page.openRow("req-git")
	if !p.page.permissions.IsOpen() || p.page.decision.IsOpen() {
		t.Error("git's row did not open its permissions alone")
	}
	p.page.permissions.Close()
	p.page.openRow("req-ada")
	if p.page.permissions.IsOpen() || !p.page.decision.IsOpen() {
		t.Error("Ada's row did not open the approval card alone")
	}
}

// The filter narrows the list; the bulk button then covers only the rows it
// shows, and a row decided under a State filter keeps its place.
func TestPluginPermissionsFilter(t *testing.T) {
	s := newRequestServer(t)
	p := openRequestsPage(t)
	p.press("git", "Review")
	card := p.page.plugin
	wantRows(t, card, p.frame, "read files: Waiting [Approve Deny]", "write files: Waiting [Approve Deny]", "write channel:git.changed: Granted []")
	tree := core.FindByID(card, "pp-tree").(*inputs.Tree)
	all := core.FindByID(card, "pp-approve-all").(*inputs.Button)
	if got := tree.FilterableColumns(); !tree.FilterEnabled() || len(got) != 3 {
		t.Fatalf("filter on %v over %v, want Resource, Action and State", tree.FilterEnabled(), got)
	}
	if got := tree.ColumnFilterOptions(2); len(got) != 2 {
		t.Errorf("State offers %v, want Granted and Waiting to pick from", got)
	}

	tree.SetColumnFilter(1, inputs.ColumnFilter{Op: inputs.FilterIsOneOf, Values: []string{"write"}})
	wantRows(t, card, p.frame, "write files: Waiting [Approve Deny]", "write channel:git.changed: Granted []")
	if all.IsVisible() {
		t.Errorf("%q shows with one waiting row in the list", all.Text)
	}
	tree.ClearColumnFilter(1)
	p.until("Approve all", func() bool { return all.IsVisible() && all.Text == "Approve all 2" })

	tree.SetColumnFilter(2, inputs.ColumnFilter{Op: inputs.FilterIsOneOf, Values: []string{"Waiting"}})
	p.until("the shown count", func() bool { return all.IsVisible() && all.Text == "Approve 2 shown" })
	pressPermission(t, card, "read files", "Approve")
	if got := len(tree.VisibleNodes()); got != 2 {
		t.Errorf("%d rows while one is decided, want both to stay", got)
	}
	wantRows(t, card, p.frame, "read files: Waiting []", "write files: Waiting [Approve Deny]")
	p.until("the decision", func() bool {
		chip, _ := tree.CellFor(tree.VisibleNodes()[0], 2).(*inputs.Chip)
		return chip != nil && chip.Text == "Granted"
	})
	tree.SetColumnFilter(2, inputs.ColumnFilter{Op: inputs.FilterIsOneOf, Values: []string{"Granted"}})
	wantRows(t, card, p.frame, "read files: Granted []", "write channel:git.changed: Granted []")
	if posts := s.posted(); len(posts) != 1 {
		t.Errorf("posts = %v, want the one decision", posts)
	}

	// The next plugin opens on all of its permissions.
	card.SetPlugin("mci")
	wantRows(t, card, p.frame, "read tickets: Granted []")
	card.SetPlugin("git")
	wantRows(t, card, p.frame, "write files: Waiting [Approve Deny]", "write channel:git.changed: Granted []", "read files: Granted []")
	if len(tree.RuleColumns()) != 0 {
		t.Error("the last plugin's filter stayed on")
	}
}

// Approve n shown never decides a permission the filter hides.
func TestPluginPermissionsApproveShownLeavesHiddenRows(t *testing.T) {
	old := gitManifest
	gitManifest = append(grantList("read folders"), old...)
	t.Cleanup(func() { gitManifest = old })
	s := newRequestServer(t)
	p := openRequestsPage(t)
	p.press("git", "Review")
	tree := core.FindByID(p.page.plugin, "pp-tree").(*inputs.Tree)
	all := core.FindByID(p.page.plugin, "pp-approve-all").(*inputs.Button)
	p.until("Approve all", func() bool { return all.IsVisible() && all.Text == "Approve all 3" })
	tree.SetColumnFilter(0, inputs.ColumnFilter{Op: inputs.FilterIsOneOf, Values: []string{"files"}})
	p.until("the shown count", func() bool { return all.Text == "Approve 2 shown" })
	all.TriggerClick()
	p.until("the decision", func() bool { return len(s.posted()) == 1 })
	for _, g := range s.posted()[0]["grants"].([]any) {
		if g.(map[string]any)["resource"] != "files" {
			t.Errorf("approved %v, which the filter hides", g)
		}
	}
}
