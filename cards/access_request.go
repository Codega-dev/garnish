package cards

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"example.com/garnish/app/accessrequests"
	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/databinding"
	"example.com/garnish/app/server/gqlsource"
	"example.com/garnish/app/tickets"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

func init() {
	tickets.Register(tickets.Spec{
		Kind:         "accessrequests",
		View:         "accessRequests",
		ExtraColumns: []string{"principalId", "groupRoleId", "grants", "origin"},
		New:          func() tickets.View { return NewAccessRequestCard() },
	})
}

// AccessRequestCard is the approval card for AccessRequests tickets: one
// list, both origins, scoped by what the caller can see. It shows who,
// which group, what is asked (the role, or the grants list), the
// request's comments, and the mode choice. Wiring hides the modes that do
// not apply to the request's shape and origin — the card never offers a
// mode the server would reject — and the blast-radius line appears before
// confirmation on every extend-role action.
//
// It is push-first for rows and fetch-on-id for typed selections: SetRow
// renders a pushed row (a grants card degrades to the anchor title when
// the row carries no typed columns), SetRecordID loads the full request
// through the accessrequests client. Either tolerates absence by clearing.
//
// **invariant:** SetRow(nil) and SetRecordID("") both clear, and every
// approval/deny round trip runs off the UI thread with the result
// re-rendered on completion.
type AccessRequestCard struct {
	*core.BaseWidget

	title    *inputs.Label
	who      *inputs.Label
	group    *inputs.Label
	what     *inputs.Label
	warn     *inputs.NotificationList
	grants   *inputs.Tree
	current  *inputs.Label
	picker   *inputs.ComboBox
	blast    *inputs.Label
	modes    *inputs.Container
	approve  *inputs.Button
	extend   *inputs.Button
	newRole  *inputs.Button
	deny     *inputs.Button
	reason   *inputs.TextInput
	confirm  *inputs.Button
	comments *inputs.Tree
	status   *inputs.Label

	req     accessrequests.Request
	targets []accessrequests.Role
	picked  string

	// Hooks the page and tests override: client builds the live client
	// from app settings, blastHook renders the confirmation line (live:
	// the target role's member count read just before confirm).
	client    func() (*accessrequests.Client, error)
	blastHook func(grants []accessrequests.Grant, roleID, roleName string) (string, error)
	notify    func(string)
}

var _ tickets.View = (*AccessRequestCard)(nil)

// NewAccessRequestCard constructs the card: Build lays out the designer
// tree, then the controls resolve and the card clears to the empty state
// (every mode hidden until a request arrives — no dead controls).
func NewAccessRequestCard() *AccessRequestCard {
	card := &AccessRequestCard{BaseWidget: core.NewBaseWidget("access-request-card")}
	card.Build()
	card.title, _ = core.FindByID(card, "cardTitle").(*inputs.Label)
	card.who, _ = core.FindByID(card, "cardWho").(*inputs.Label)
	card.group, _ = core.FindByID(card, "cardGroup").(*inputs.Label)
	card.what, _ = core.FindByID(card, "cardWhat").(*inputs.Label)
	card.warn, _ = core.FindByID(card, "cardWarn").(*inputs.NotificationList)
	card.grants, _ = core.FindByID(card, "cardGrantsTree").(*inputs.Tree)
	card.current, _ = core.FindByID(card, "cardCurrent").(*inputs.Label)
	card.picker, _ = core.FindByID(card, "cardRolePicker").(*inputs.ComboBox)
	card.blast, _ = core.FindByID(card, "cardBlast").(*inputs.Label)
	card.modes, _ = core.FindByID(card, "cardModes").(*inputs.Container)
	card.approve, _ = core.FindByID(card, "btnApproveMembership").(*inputs.Button)
	card.extend, _ = core.FindByID(card, "btnExtend").(*inputs.Button)
	card.newRole, _ = core.FindByID(card, "btnNewRole").(*inputs.Button)
	card.deny, _ = core.FindByID(card, "btnDeny").(*inputs.Button)
	card.reason, _ = core.FindByID(card, "cardReason").(*inputs.TextInput)
	card.confirm, _ = core.FindByID(card, "btnDenyConfirm").(*inputs.Button)
	card.comments, _ = core.FindByID(card, "cardComments").(*inputs.Tree)
	card.status, _ = core.FindByID(card, "cardStatus").(*inputs.Label)
	databinding.AttachRecord(card, databinding.BindRecord(databinding.RecordConfig{
		Apply: func(row map[string]any) { card.applyRow(row) },
	}))
	card.SetRequest(accessrequests.Request{}, nil)
	return card
}

// SetRow renders a pushed row with no query. Nil clears.
func (card *AccessRequestCard) SetRow(row map[string]any) {
	databinding.SetRecordRow(card, row)
}

// SetRecordID loads the full request on a non-empty id; empty clears.
// The fetch runs off the UI thread; a selection that moved on discards
// the late result.
func (card *AccessRequestCard) SetRecordID(id string) {
	if strings.TrimSpace(id) == "" {
		databinding.SetRecordRow(card, nil)
		return
	}
	client, err := card.liveClient()
	if err != nil {
		card.say("not connected: " + err.Error())
		return
	}
	want := id
	go func() {
		req, err := client.GetRequest(context.Background(), want)
		if err != nil {
			card.say("load failed: " + err.Error())
			return
		}
		targets, err := client.ExtendTargets(context.Background(), *req)
		card.SetRequest(*req, targets)
		if err != nil {
			card.say("roles not loaded: " + err.Error())
		}
	}()
}

func (card *AccessRequestCard) applyRow(row map[string]any) {
	if row == nil {
		card.SetRequest(accessrequests.Request{}, nil)
		return
	}
	req := accessrequests.Request{
		ID:        databinding.AsString(gqlsource.RecordValue(row, "id")),
		GroupID:   databinding.AsString(gqlsource.RecordValue(row, "groupId")),
		Title:     databinding.AsString(gqlsource.RecordValue(row, "title")),
		State:     databinding.AsString(gqlsource.RecordValue(row, "state")),
		RoleID:    databinding.AsString(gqlsource.RecordValue(row, "groupRoleId")),
		GrantsRaw: databinding.AsString(gqlsource.RecordValue(row, "grants")),
		Origin:    databinding.AsString(gqlsource.RecordValue(row, "origin")),
	}
	req.Grants = parseGrants(req.GrantsRaw)
	card.SetRequest(req, nil)
}

func parseGrants(raw string) []accessrequests.Grant {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var out []accessrequests.Grant
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil
	}
	return out
}

// SetRequest renders a request with its candidate target roles (for the
// extend picker) and the plugin's current grants (for the beside column).
// A nil request clears. Only the modes in ModesFor stay visible.
func (card *AccessRequestCard) SetRequest(req accessrequests.Request, targets []accessrequests.Role) {
	card.req = req
	card.targets = targets
	card.picked = ""
	empty := strings.TrimSpace(req.ID) == ""
	if card.title != nil {
		title := strings.TrimSpace(req.Title)
		if title == "" {
			title = "Access request"
		}
		card.title.SetText(title)
	}
	if card.who != nil {
		card.who.SetText("From: " + displayName(req.Principal, req.PrincipalID))
		card.who.Base().SetVisible(!empty)
	}
	if card.group != nil {
		card.group.SetText("Group: " + displayName(req.GroupName, req.GroupID))
		card.group.Base().SetVisible(!empty)
	}
	if card.what != nil {
		card.what.SetText(card.whatText())
		card.what.Base().SetVisible(!empty)
	}
	if card.warn != nil {
		warning := req.Warning()
		card.warn.SetBody(warning)
		card.warn.Open = strings.TrimSpace(warning) != ""
		card.warn.Base().SetVisible(strings.TrimSpace(warning) != "")
	}
	card.renderGrants()
	card.renderModes(targets)
	card.renderComments()
	if card.reason != nil {
		card.reason.SetText("")
		card.reason.Base().SetVisible(false)
	}
	if card.confirm != nil {
		card.confirm.Base().SetVisible(false)
	}
	if card.blast != nil {
		card.blast.SetText("")
		card.blast.Base().SetVisible(false)
	}
	if empty && card.status != nil {
		card.status.SetText("")
	}
}

func displayName(name, id string) string {
	if strings.TrimSpace(name) != "" {
		return name
	}
	return id
}

func (card *AccessRequestCard) whatText() string {
	req := card.req
	switch {
	case req.Shape() == "role":
		return "Asks: join " + displayName(req.RoleName, req.RoleID)
	case req.Plugin():
		return fmt.Sprintf("Asks: %d grant(s) for plugin use", len(req.Grants))
	case len(req.Grants) > 0:
		return fmt.Sprintf("Asks: %d grant(s), no fitting role", len(req.Grants))
	default:
		return "Asks: access"
	}
}

func (card *AccessRequestCard) renderGrants() {
	if card.grants == nil {
		return
	}
	req := card.req
	if req.Shape() != "grants" || len(req.Grants) == 0 {
		card.grants.Base().SetVisible(false)
		return
	}
	card.grants.Base().SetVisible(true)
	root := &inputs.TreeNode{Expanded: true}
	for _, g := range req.Grants {
		root.Children = append(root.Children, &inputs.TreeNode{
			Label: g.Resource,
			Texts: []string{g.Action},
			Record: map[string]any{
				"resource": g.Resource,
				"action":   g.Action,
			},
		})
	}
	card.grants.SetRoot(root)
	if card.current != nil {
		if req.Plugin() {
			card.current.SetText("Plugin holds: see current grants beside the ask")
			card.current.Base().SetVisible(true)
		} else {
			card.current.SetText("")
			card.current.Base().SetVisible(false)
		}
	}
}

// renderModes shows exactly the actions ModesFor allows. The extend
// picker appears only when extend is offered; with no target roles it
// stays hidden rather than disabled — a Fold button with no target roles
// is hidden, not disabled.
func (card *AccessRequestCard) renderModes(targets []accessrequests.Role) {
	modes := map[string]bool{}
	if strings.TrimSpace(card.req.ID) != "" {
		for _, m := range accessrequests.ModesFor(card.req) {
			modes[m] = true
		}
	}
	setVisible(card.approve, modes[accessrequests.ModeMembership])
	extend := modes[accessrequests.ModeExtendRole] && len(targets) > 0
	setVisible(card.extend, extend)
	if card.picker != nil {
		card.picker.Base().SetVisible(extend)
		if extend {
			opts := make([]inputs.ComboOption, 0, len(targets))
			for _, r := range targets {
				opts = append(opts, inputs.ComboOption{Value: r.ID, Label: r.Name})
			}
			card.picker.SetOptionPairs(opts)
			card.picker.ClearSelection()
		}
	}
	setVisible(card.newRole, modes[accessrequests.ModeNewRole])
	setVisible(card.deny, len(modes) > 0)
	setVisible(card.modes, len(modes) > 0)
}

func (card *AccessRequestCard) renderComments() {
	if card.comments == nil {
		return
	}
	if len(card.req.Comments) == 0 {
		card.comments.Base().SetVisible(false)
		return
	}
	card.comments.Base().SetVisible(true)
	root := &inputs.TreeNode{Expanded: true}
	for _, m := range card.req.Comments {
		root.Children = append(root.Children, &inputs.TreeNode{
			Label: m.Body,
			Texts: []string{m.Author},
			Record: map[string]any{
				"author": m.Author,
				"body":   m.Body,
			},
		})
	}
	card.comments.SetRoot(root)
}

// onRolePicked shows the blast-radius line after a role pick and before
// the admin confirms the extend: "adds <rules> to <role>, held by <n>
// users" with the count read live.
func (card *AccessRequestCard) onRolePicked(ev inputs.ComboChangeEvent) {
	if card.picker == nil {
		return
	}
	sel := card.picker.Selection()
	if len(sel) == 0 {
		card.picked = ""
		if card.blast != nil {
			card.blast.SetText("")
			card.blast.Base().SetVisible(false)
		}
		return
	}
	idx := sel[0]
	if idx < 0 || idx >= len(card.targets) {
		return
	}
	target := card.targets[idx]
	card.picked = target.ID
	line, err := card.blastLine(card.req.Grants, target.ID, target.Name)
	if err != nil {
		card.say("count failed: " + err.Error())
		return
	}
	if card.blast != nil {
		card.blast.SetText(line)
		card.blast.Base().SetVisible(true)
	}
}

func (card *AccessRequestCard) blastLine(grants []accessrequests.Grant, roleID, roleName string) (string, error) {
	if card.blast != nil && card.blastFn() != nil {
		return card.blastFn()(grants, roleID, roleName)
	}
	client, err := card.liveClient()
	if err != nil {
		return "", err
	}
	return client.BlastRadiusLine(context.Background(), grants, roleID, roleName)
}

func (card *AccessRequestCard) blastFn() func([]accessrequests.Grant, string, string) (string, error) {
	return card.blastHook
}

// approveMembership approves a role request (the only mode valid for it).
func (card *AccessRequestCard) approveMembership() {
	card.runApprove(accessrequests.ModeMembership, "")
}

// approveExtend approves a grants request onto the picked role: without a
// pick there is no confirmation, so the click re-states the need.
func (card *AccessRequestCard) approveExtend() {
	if strings.TrimSpace(card.picked) == "" {
		card.say("pick a role first — the blast radius shows before confirmation")
		return
	}
	card.runApprove(accessrequests.ModeExtendRole, card.picked)
}

// approveNewRole answers a grants request with an exception role.
func (card *AccessRequestCard) approveNewRole() {
	card.runApprove(accessrequests.ModeNewRole, "")
}

func (card *AccessRequestCard) runApprove(mode, roleID string) {
	client, err := card.liveClient()
	if err != nil {
		card.say("not connected: " + err.Error())
		return
	}
	req := card.req
	go func() {
		res, err := client.Approve(context.Background(), req, mode, roleID)
		if err != nil {
			card.say("approve failed: " + err.Error())
			return
		}
		card.say("approved (" + res.Mode + ")")
	}()
}

// beginDeny reveals the reason field: deny always asks for a reason,
// written as a ticket comment.
func (card *AccessRequestCard) beginDeny() {
	if card.reason != nil {
		card.reason.Base().SetVisible(true)
	}
	if card.confirm != nil {
		card.confirm.Base().SetVisible(true)
	}
}

// confirmDeny moves the request to denied with the reason.
func (card *AccessRequestCard) confirmDeny() {
	reason := ""
	if card.reason != nil {
		reason = card.reason.Text()
	}
	if strings.TrimSpace(reason) == "" {
		card.say("deny needs a reason")
		return
	}
	client, err := card.liveClient()
	if err != nil {
		card.say("not connected: " + err.Error())
		return
	}
	id := card.req.ID
	go func() {
		if err := client.Deny(context.Background(), id, reason); err != nil {
			card.say("deny failed: " + err.Error())
			return
		}
		card.say("denied")
	}()
}

func (card *AccessRequestCard) liveClient() (*accessrequests.Client, error) {
	if card.client != nil {
		return card.client()
	}
	cfg := appsettings.Load()
	return accessrequests.New(cfg.ServerURL, cfg.DataToken())
}

func (card *AccessRequestCard) say(msg string) {
	if card.notify != nil {
		card.notify(msg)
		return
	}
	if card.status != nil {
		card.status.SetText(msg)
	}
}
