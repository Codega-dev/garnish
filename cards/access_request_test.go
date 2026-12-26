package cards

import (
	"strings"
	"testing"

	"example.com/garnish/app/accessrequests"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

func newAccessCardForTest(t *testing.T) *AccessRequestCard {
	t.Helper()
	prev := theme.Active()
	useLightTheme()
	t.Cleanup(func() { restoreTheme(prev) })
	return NewAccessRequestCard()
}

func cardLabel(t *testing.T, card core.Widget, id string) *inputs.Label {
	t.Helper()
	w, _ := core.FindByID(card, id).(*inputs.Label)
	if w == nil {
		t.Fatalf("label %q missing from the card tree", id)
	}
	return w
}

func cardButton(t *testing.T, card core.Widget, id string) *inputs.Button {
	t.Helper()
	w, _ := core.FindByID(card, id).(*inputs.Button)
	if w == nil {
		t.Fatalf("button %q missing from the card tree", id)
	}
	return w
}

func roleRequest() accessrequests.Request {
	return accessrequests.Request{
		ID: "req-1", GroupID: "g1", GroupName: "acme",
		Title: "Request access: join editor", State: "requested",
		PrincipalID: "u7", Principal: "ada", RoleID: "r1", RoleName: "editor",
		Origin: "human",
	}
}

func grantsRequest() accessrequests.Request {
	return accessrequests.Request{
		ID: "req-2", GroupID: "g1", GroupName: "acme",
		Title: "access to audit invoices", State: "requested",
		PrincipalID: "u7", Principal: "ada",
		GrantsRaw: `[{"resource":"invoices","action":"audit"}]`,
		Grants:    []accessrequests.Grant{{Resource: "invoices", Action: "audit"}},
		Origin:    "human",
	}
}

func pluginRequest() accessrequests.Request {
	r := grantsRequest()
	r.ID = "req-3"
	r.Origin = "plugin"
	r.Principal = "accounting"
	return r
}

func grantTargets() []accessrequests.Role {
	return []accessrequests.Role{
		{ID: "r1", GroupID: "g1", Name: "member"},
		{ID: "r2", GroupID: "g1", Name: "editor", Template: "accounting/editor"},
	}
}

// A role request card offers two actions (Approve membership, Deny) and
// hides every other mode: the card never offers a mode the server would
// reject for a role shape.
func TestRoleRequestCardTwoActions(t *testing.T) {
	card := newAccessCardForTest(t)
	card.SetRequest(roleRequest(), nil)

	if b := cardButton(t, card, "btnApproveMembership"); !b.Base().IsVisible() {
		t.Error("Approve membership hidden on a role request")
	}
	if b := cardButton(t, card, "btnDeny"); !b.Base().IsVisible() {
		t.Error("Deny hidden on a role request")
	}
	for _, id := range []string{"btnExtend", "btnNewRole", "cardRolePicker"} {
		w := core.FindByID(card, id)
		if w != nil && w.Base().IsVisible() {
			t.Errorf("%s visible on a role request, want hidden", id)
		}
	}
	if got := cardLabel(t, card, "cardTitle").Text; got != "Request access: join editor" {
		t.Errorf("title ink = %q, want the request title", got)
	}
	if got := cardLabel(t, card, "cardWhat").Text; !strings.Contains(got, "editor") {
		t.Errorf("what ink = %q, want the asked role", got)
	}
}

// The deny warning the server files on a deny-carrying role reads on the
// card, so the admin sees the blast radius of the membership.
func TestRoleRequestWarnBadge(t *testing.T) {
	card := newAccessCardForTest(t)
	req := roleRequest()
	req.Comments = []accessrequests.Comment{
		{Body: "Warning: this role carries deny rules (refund invoices) — approving puts the principal under them."},
	}
	card.SetRequest(req, nil)

	warn, _ := core.FindByID(card, "cardWarn").(*inputs.NotificationList)
	if warn == nil || !warn.Base().IsVisible() {
		t.Fatal("warning alert hidden on a deny-carrying role request")
	}
	if !strings.Contains(warn.BodyText(), "refund invoices") {
		t.Errorf("warning ink = %q, want the deny rules", warn.BodyText())
	}
}

// A grants request card offers three actions (extend, exception, deny):
// the picker lists the group's roles and the blast-radius line is blank
// until a pick.
func TestGrantsRequestCardThreeActions(t *testing.T) {
	card := newAccessCardForTest(t)
	card.SetRequest(grantsRequest(), grantTargets())

	for _, id := range []string{"btnExtend", "btnNewRole", "btnDeny", "cardRolePicker"} {
		w := core.FindByID(card, id)
		if w == nil || !w.Base().IsVisible() {
			t.Errorf("%s hidden on a grants request, want visible", id)
		}
	}
	if b := cardButton(t, card, "btnApproveMembership"); b.Base().IsVisible() {
		t.Error("membership approve visible on a grants request")
	}
	if got := cardLabel(t, card, "cardBlast").Text; got != "" {
		t.Errorf("blast ink = %q before any pick, want blank", got)
	}
	grants, _ := core.FindByID(card, "cardGrantsTree").(*inputs.Tree)
	if grants == nil || !grants.Base().IsVisible() {
		t.Fatal("grants list hidden on a grants request")
	}
}

// With no target roles the extend control hides rather than disabling:
// a Fold button with no targets is hidden, not disabled.
func TestGrantsRequestNoTargetsHidesExtend(t *testing.T) {
	card := newAccessCardForTest(t)
	card.SetRequest(grantsRequest(), nil)

	for _, id := range []string{"btnExtend", "cardRolePicker"} {
		if w := core.FindByID(card, id); w != nil && w.Base().IsVisible() {
			t.Errorf("%s visible with no targets, want hidden", id)
		}
	}
	if b := cardButton(t, card, "btnNewRole"); !b.Base().IsVisible() {
		t.Error("Create exception role hidden with no targets")
	}
}

// A plugin request card offers Approve and Deny and no role to pick: the
// permissions can only go to the plugin's own role, which the card says.
func TestPluginRequestCardNeedsNoRole(t *testing.T) {
	card := newAccessCardForTest(t)
	card.SetRequest(pluginRequest(), grantTargets())

	for _, id := range []string{"btnApproveMembership", "btnDeny", "cardCurrent"} {
		w := core.FindByID(card, id)
		if w == nil || !w.Base().IsVisible() {
			t.Errorf("%s hidden on a plugin request, want visible", id)
		}
	}
	for _, id := range []string{"btnExtend", "cardRolePicker", "btnNewRole"} {
		if w := core.FindByID(card, id); w != nil && w.Base().IsVisible() {
			t.Errorf("%s visible on a plugin request, want hidden", id)
		}
	}
	if got := cardLabel(t, card, "cardCurrent").Text; !strings.Contains(got, "own role") {
		t.Errorf("ink = %q, want the plugin's own role named", got)
	}
}

// A long permission list scrolls inside its table instead of pushing the
// decision out of the dialog.
func TestLongGrantListKeepsTheDecisionInView(t *testing.T) {
	card := newAccessCardForTest(t)
	req := pluginRequest()
	for len(req.Grants) < 30 {
		req.Grants = append(req.Grants, req.Grants[0])
	}
	card.SetRequest(req, nil)
	limit := theme.Active().Tokens.Space(80)
	sz := card.Measure(render.Constraints{MaxW: 552})
	card.Layout(render.Rect{W: 552, H: sz.H})
	if got := core.FindByID(card, "cardGrantsTree").Bounds().H; got > limit {
		t.Errorf("permission table is %d tall, want at most %d", got, limit)
	}
}

// A finished request offers no decision, whatever its shape.
func TestFinishedRequestOffersNoDecision(t *testing.T) {
	card := newAccessCardForTest(t)
	for _, req := range []accessrequests.Request{roleRequest(), grantsRequest(), pluginRequest()} {
		req.State = accessrequests.StateApproved
		card.SetRequest(req, grantTargets())
		if w := core.FindByID(card, "cardModes"); w.Base().IsVisible() {
			t.Errorf("%s: decisions show on an approved request", req.ID)
		}
	}
}

// The permission and comment tables put each value under its own header:
// Texts is indexed by column, the first column included.
func TestRequestTablesFillTheirColumns(t *testing.T) {
	card := newAccessCardForTest(t)
	req := grantsRequest()
	req.Comments = []accessrequests.Comment{{Author: "ada", Body: "for the audit"}}
	card.SetRequest(req, nil)
	for id, want := range map[string]string{"cardGrantsTree": "invoices|audit", "cardComments": "ada|for the audit"} {
		tree, _ := core.FindByID(card, id).(*inputs.Tree)
		nodes := tree.VisibleNodes()
		if len(nodes) != 1 || strings.Join(nodes[0].Texts, "|") != want {
			t.Errorf("%s rows = %v, want one row %q", id, nodes, want)
		}
	}
}

// Picking a target role shows the blast-radius line before the admin
// confirms the extend.
func TestBlastRadiusLineAfterRolePick(t *testing.T) {
	card := newAccessCardForTest(t)
	card.blastHook = func(grants []accessrequests.Grant, roleID, roleName string) (string, error) {
		if roleID != "r1" || roleName != "member" || len(grants) != 1 {
			t.Errorf("blast hook args = %v %q %q", grants, roleID, roleName)
		}
		return "adds 1 rule(s) to member, held by 12 user(s)", nil
	}
	card.SetRequest(grantsRequest(), grantTargets())

	card.picker.SetSelected(0, true)
	card.onRolePicked(inputs.ComboChangeEvent{})

	blast := cardLabel(t, card, "cardBlast")
	if !blast.Base().IsVisible() {
		t.Fatal("blast line hidden after a role pick")
	}
	if want := "adds 1 rule(s) to member, held by 12 user(s)"; blast.Text != want {
		t.Errorf("blast ink = %q, want %q", blast.Text, want)
	}
}

// Deny asks for a reason before confirming: the reason field and confirm
// appear only once denying starts.
func TestDenyAsksForReason(t *testing.T) {
	card := newAccessCardForTest(t)
	card.SetRequest(roleRequest(), nil)

	reason, _ := core.FindByID(card, "cardReason").(*inputs.TextInput)
	confirm := cardButton(t, card, "btnDenyConfirm")
	if reason == nil {
		t.Fatal("deny reason field missing from the card tree")
	}
	if reason.Base().IsVisible() || confirm.Base().IsVisible() {
		t.Fatal("deny reason/confirm visible before denying starts")
	}
	card.beginDeny()
	if !reason.Base().IsVisible() || !confirm.Base().IsVisible() {
		t.Fatal("deny reason/confirm hidden after Deny")
	}
}

// The plugins card renders needs-permissions like needs-schema: a
// title-grade state, not a silent badge — with the manifest split, the
// templates it ships, and the linked request.
func TestPluginCardNeedsPermissions(t *testing.T) {
	prev := theme.Active()
	useLightTheme()
	t.Cleanup(func() { restoreTheme(prev) })
	card := NewPluginCard()
	card.SetPlugin(
		map[string]any{
			"name": "accounting", "status": "needs-permissions",
			"statusMessage":       "access request req-7",
			"declaredPermissions": `[{"resource":"tickets","action":"read"},{"resource":"invoices","action":"audit"}]`,
		},
		PluginAccess{
			Granted:       []accessrequests.Grant{{Resource: "tickets", Action: "read"}},
			Pending:       []accessrequests.Grant{{Resource: "invoices", Action: "audit"}},
			Templates:     []string{"user", "admin"},
			OpenRequestID: "req-7",
			CanEnable:     true,
		},
	)

	status := cardLabel(t, card, "accessStatus")
	if !strings.Contains(status.Text, "needs-permissions") {
		t.Errorf("status ink = %q, want needs-permissions like needs-schema", status.Text)
	}
	manifest := cardLabel(t, card, "accessManifest")
	if !strings.Contains(manifest.Text, "2 declared, 1 granted") || !strings.Contains(manifest.Text, "audit invoices") {
		t.Errorf("manifest ink = %q, want counts plus the pending rule", manifest.Text)
	}
	templates := cardLabel(t, card, "accessTemplates")
	if !strings.Contains(templates.Text, "user, admin") {
		t.Errorf("templates ink = %q, want the shipped templates", templates.Text)
	}
	for _, id := range []string{"btnEnableGroup", "btnOpenRequest"} {
		w := core.FindByID(card, id)
		if w == nil || !w.Base().IsVisible() {
			t.Errorf("%s hidden, want visible with an open request and enable right", id)
		}
	}
	if row := core.FindByID(card, "accessActions"); row == nil || !row.Base().IsVisible() {
		t.Error("accessActions hidden, want visible while its buttons are")
	}
}

// A ready plugin with no open request and no enable right shows neither
// button: no dead controls.
func TestPluginCardCleanHidesActions(t *testing.T) {
	prev := theme.Active()
	useLightTheme()
	t.Cleanup(func() { restoreTheme(prev) })
	card := NewPluginCard()
	card.SetPlugin(map[string]any{"name": "wiki", "status": "ready"}, PluginAccess{})

	if got := cardLabel(t, card, "accessStatus").Text; got != "" {
		t.Errorf("status ink = %q on a ready plugin, want blank", got)
	}
	for _, id := range []string{"btnEnableGroup", "btnOpenRequest"} {
		if w := core.FindByID(card, id); w != nil && w.Base().IsVisible() {
			t.Errorf("%s visible with nothing to do, want hidden", id)
		}
	}
	row := core.FindByID(card, "accessActions")
	if row == nil {
		t.Fatal("accessActions row missing")
	}
	if row.Base().IsVisible() {
		t.Error("accessActions visible with nothing to do, want hidden")
	}
}

// The row shows when either button shows and hides only when both hide.
func TestPluginCardActionRowFollowsEitherButton(t *testing.T) {
	prev := theme.Active()
	useLightTheme()
	t.Cleanup(func() { restoreTheme(prev) })
	card := NewPluginCard()
	row := core.FindByID(card, "accessActions")
	if row == nil {
		t.Fatal("accessActions row missing")
	}
	plug := map[string]any{"name": "wiki", "status": "ready"}
	for _, tc := range []struct {
		name   string
		access PluginAccess
		want   bool
	}{
		{"enable only", PluginAccess{CanEnable: true}, true},
		{"open request only", PluginAccess{OpenRequestID: "req-1"}, true},
		{"neither", PluginAccess{}, false},
	} {
		card.SetPlugin(plug, tc.access)
		if got := row.Base().IsVisible(); got != tc.want {
			t.Errorf("%s: accessActions visible = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// A card that never saw SetPlugin is the state the headless page check
// materializes; its action row must already be hidden.
func TestPluginCardFreshConstructionHidesActionRow(t *testing.T) {
	prev := theme.Active()
	useLightTheme()
	t.Cleanup(func() { restoreTheme(prev) })
	card := NewPluginCard()
	row := core.FindByID(card, "accessActions")
	if row == nil {
		t.Fatal("accessActions row missing")
	}
	if row.Base().IsVisible() {
		t.Error("accessActions visible on a fresh card, want hidden")
	}
}

// The plugin card takes the height of its content and its chart has a
// declared height, so the chart is never crushed under a fixed card.
func TestPluginCardFitsItsContent(t *testing.T) {
	prev := theme.Active()
	useLightTheme()
	t.Cleanup(func() { restoreTheme(prev) })
	card := NewPluginCard()
	sz := card.Measure(render.Constraints{MaxW: 600, MaxH: 2000})
	card.Layout(render.Rect{W: 600, H: sz.H})
	chart := core.FindByID(card, "Chart1")
	if chart == nil {
		t.Fatal("Chart1 missing from the card tree")
	}
	if want := theme.Active().Tokens.Space(30); chart.Bounds().H != want {
		t.Errorf("chart height = %d, want Space(30) = %d", chart.Bounds().H, want)
	}
	cb := card.Bounds()
	bb := chart.Bounds()
	if bb.X < cb.X || bb.Y < cb.Y || bb.X+bb.W > cb.X+cb.W || bb.Y+bb.H > cb.Y+cb.H {
		t.Errorf("chart bounds %+v lie outside card bounds %+v", bb, cb)
	}
}
