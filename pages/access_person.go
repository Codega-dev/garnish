package pages

import (
	"context"
	"fmt"
	"strings"
	"time"

	"example.com/garnish/app/access"
	"example.com/garnish/app/appsettings"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/timefmt"
)

// AccessPerson is the dialog body for one account: header, memberships
// across all groups, sign-in methods / API keys / AI client grants, and
// the enable/disable account action. The name appears once, in the
// dialog title. A list that is not available is hidden; the Account
// button appears only when the keys list was available.
type AccessPerson struct {
	*core.BaseWidget

	email         *inputs.Label
	chips         *inputs.Container
	kindChip      *inputs.Chip
	stateChip     *inputs.Chip
	noAccess      *inputs.Label
	access        *inputs.Tree
	accessSrc     *inputs.SliceSource[accessMembershipRow]
	signin        *inputs.Tree
	signinSrc     *inputs.SliceSource[accessSigninRow]
	signinTitle   *inputs.Label
	account       *inputs.Container
	accountTitle  *inputs.Label
	accountButton *inputs.Button
	status        *inputs.Label
	confirm       *dialogs.Dialog
	confirmMsg    *inputs.Label
	checkButton   *inputs.Button
	checkDialog   *dialogs.Dialog
	checkBody     *AccessCheck

	client func() (*access.Client, error)

	userID string
	person access.Person
	loaded bool
	groups []access.Group

	// pending: "disable"/"enable" or a key id for revoke.
	pendingKind string
	pendingKey  access.APIKey
	// onRefusal reports a write refusal to the host page (status label).
	onRefusal func(string)
	// onChanged reports a successful change to the host page.
	onChanged func()
}

func NewAccessPerson() *AccessPerson {
	b := &AccessPerson{BaseWidget: core.NewBaseWidget("access-person")}
	b.Build()
	b.email, _ = core.FindByID(b, "access-person-email").(*inputs.Label)
	b.chips, _ = core.FindByID(b, "access-person-chips").(*inputs.Container)
	b.kindChip, _ = core.FindByID(b, "access-person-kind").(*inputs.Chip)
	b.stateChip, _ = core.FindByID(b, "access-person-state").(*inputs.Chip)
	b.noAccess, _ = core.FindByID(b, "access-person-no-access").(*inputs.Label)
	b.access, _ = core.FindByID(b, "access-person-access").(*inputs.Tree)
	b.signin, _ = core.FindByID(b, "access-person-signin").(*inputs.Tree)
	if b.access != nil {
		b.access.CellFor = b.accessCellFor
		b.accessSrc = &inputs.SliceSource[accessMembershipRow]{
			Key: func(r accessMembershipRow) inputs.RowKey { return inputs.RowKey(r.key) },
			Row: func(r accessMembershipRow) inputs.Row {
				return inputs.Row{Key: inputs.RowKey(r.key), Label: r.label, Record: map[string]any{"row": r}}
			},
		}
		b.access.SetSource(b.accessSrc)
	}
	if b.signin != nil {
		b.signin.CellFor = b.signinCellFor
		b.signin.Designer.CellFromType = b.signinActionCell
		b.signinSrc = &inputs.SliceSource[accessSigninRow]{
			Key: func(r accessSigninRow) inputs.RowKey { return inputs.RowKey(r.key) },
			Row: func(r accessSigninRow) inputs.Row {
				return inputs.Row{
					Key:       inputs.RowKey(r.key),
					Label:     r.label,
					Subheader: r.subheader,
					Disabled:  r.none,
					Texts:     []string{r.label, r.detail},
					Record:    map[string]any{"row": r},
				}
			},
		}
		b.signin.SetSource(b.signinSrc)
	}
	b.signinTitle, _ = core.FindByID(b, "access-person-signin-title").(*inputs.Label)
	b.account, _ = core.FindByID(b, "access-person-account").(*inputs.Container)
	b.accountTitle, _ = core.FindByID(b, "access-person-account-title").(*inputs.Label)
	b.accountButton, _ = core.FindByID(b, "access-person-account-button").(*inputs.Button)
	b.status, _ = core.FindByID(b, "access-person-status").(*inputs.Label)
	b.confirm, _ = core.FindByID(b, "access-person-confirm").(*dialogs.Dialog)
	b.confirmMsg, _ = core.FindByID(b, "access-person-confirm-msg").(*inputs.Label)
	b.checkButton, _ = core.FindByID(b, "access-person-check").(*inputs.Button)
	b.checkDialog, _ = core.FindByID(b, "access-person-check-dialog").(*dialogs.Dialog)
	b.checkBody, _ = core.FindByID(b, "access-check").(*AccessCheck)
	b.client = func() (*access.Client, error) {
		cfg := appsettings.Load()
		return access.New(cfg.ServerURL, cfg.DataToken())
	}
	return b
}

// fetchPerson loads one user id.
func (b *AccessPerson) fetchPerson(userID string) {
	b.userID = userID
	b.loaded = false
	if b.status != nil {
		b.status.SetText("")
	}
	go func() {
		client, err := b.client()
		if err != nil {
			if b.status != nil {
				b.status.SetText(err.Error())
			}
			return
		}
		p, err := client.Person(context.Background(), userID)
		if err != nil {
			if b.status != nil {
				b.status.SetText(err.Error())
			}
			return
		}
		if b.userID == userID {
			b.render(p)
		}
	}()
}

// setGroups supplies the groups the page knows for displaying group names.
func (b *AccessPerson) setGroups(groups []access.Group) {
	b.groups = append([]access.Group(nil), groups...)
}

// setPerson renders a Person directly (tests).
func (b *AccessPerson) setPerson(p access.Person) {
	b.person = p
	b.loaded = true
	b.render(p)
}

type accessMembershipRow struct {
	key   string
	label string
	m     access.Member
}

type accessSigninRow struct {
	key       string
	label     string
	kind      string // "identity", "key", or "grant"
	keyName   access.APIKey
	detail    string // middle-column text, e.g. "Linked Jan 2, 2026"
	subheader bool
	none      bool // disabled "None" row for an empty read part
}

func (b *AccessPerson) accessCellFor(node *inputs.TreeNode, col int) core.Widget {
	if node == nil || node.Record == nil {
		return nil
	}
	r, ok := node.Record["row"].(accessMembershipRow)
	if !ok {
		return nil
	}
	m := r.m
	switch col {
	case 0:
		return inputs.NewLabel("access-person-membership-"+m.MembershipID+"-group", r.label)
	case 1:
		tone := inputs.ToneNeutral
		if m.RoleException {
			tone = inputs.ToneWarning
		}
		role := inputs.NewStatusChip("access-person-membership-"+m.MembershipID+"-role", m.RoleName, "", tone)
		if !m.RoleDenies {
			return role
		}
		deny := inputs.NewStatusChip("access-person-membership-"+m.MembershipID+"-deny", "Has deny rules", "", inputs.ToneWarning)
		return newCellBox("access-person-membership-"+m.MembershipID+"-roles",
			layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)),
			role, deny)
	case 2:
		return inputs.NewLabel("access-person-membership-"+m.MembershipID+"-source", access.SourceWords(m))
	}
	return nil
}

// signinCellFor renders the first two columns of a sign-in row from its
// Texts; the third column is the action column handled by signinActionCell.
// A subheader row paints its own label, so its cells stay nil.
func (b *AccessPerson) signinCellFor(node *inputs.TreeNode, col int) core.Widget {
	if node == nil || node.IsSubheader || col > 1 {
		return nil
	}
	key := string(b.signin.RowKeyOf(node))
	if col == 0 {
		return inputs.NewLabel("access-person-signin-"+key+"-label", node.Label)
	}
	if col < len(node.Texts) && node.Texts[col] != "" {
		return inputs.NewLabel("access-person-signin-"+key+"-detail", node.Texts[col])
	}
	return nil
}

func (b *AccessPerson) signinActionCell(node *inputs.TreeNode, col int, typeName string) core.Widget {
	if typeName != "action" {
		return nil
	}
	if node == nil || node.Record == nil {
		return nil
	}
	r, ok := node.Record["row"].(accessSigninRow)
	if !ok || r.kind != "key" {
		return nil
	}
	revoke := inputs.NewButton("access-person-key-"+r.keyName.ID+"-revoke", "Revoke")
	revoke.SetVariant(theme.ButtonText)
	prev := revoke.Base().OnClick
	revoke.Base().OnClick = func(ev *core.MouseEvent) {
		if prev != nil {
			prev(ev)
		}
		b.signin.FireRowAction(col, node)
	}
	return revoke
}

func (b *AccessPerson) onKeyAction(ev inputs.RowActionEvent) {
	if ev.Row.Node == nil || ev.Row.Node.Record == nil {
		return
	}
	r, ok := ev.Row.Node.Record["row"].(accessSigninRow)
	if !ok || r.kind != "key" {
		return
	}
	b.askRevoke(r.keyName)
}

func kindLabel(kind string) string {
	switch kind {
	case "service":
		return "Service account"
	case "plugin":
		return "Plugin"
	default:
		return "Person"
	}
}

// formatServerDate renders a server timestamp as a calendar date, or
// shows the value as it came when timefmt does not recognise it.
func formatServerDate(s string) string {
	if s == "" {
		return ""
	}
	if v, ok := timefmt.Detect(s); ok {
		return timefmt.FormatDate(v, time.Now())
	}
	return s
}

func (b *AccessPerson) render(p access.Person) {
	b.person = p
	b.loaded = true
	// The name appears once, in the dialog title set by the host.
	if b.email != nil {
		b.email.SetText(p.Email)
	}
	if b.chips != nil {
		b.chips.SetVisible(true)
	}
	if b.kindChip != nil {
		b.kindChip.SetText(kindLabel(p.Kind))
	}
	if b.stateChip != nil {
		state := "Active"
		if p.Disabled {
			state = "Disabled"
		}
		b.stateChip.SetText(state)
	}
	if b.accessSrc != nil {
		rows := make([]accessMembershipRow, 0, len(p.Memberships))
		for _, m := range p.Memberships {
			rows = append(rows, accessMembershipRow{key: "access-person-membership-" + m.MembershipID, label: groupDisplayText(b.groups, access.Group{ID: m.GroupID, Name: m.GroupName, Path: m.GroupPath}), m: m})
		}
		b.accessSrc.Items = rows
		b.accessSrc.Reload()
	}
	if b.noAccess != nil {
		b.noAccess.SetVisible(len(p.Memberships) == 0)
	}
	if b.access != nil {
		b.access.SetVisible(true)
	}
	// Sign-in: identities, keys, grants, each under its own subheader.
	// A part whose list could not be read is left out; a part read and
	// empty shows its subheader and one disabled "None" row.
	if b.signinSrc != nil {
		var rows []accessSigninRow
		if p.IdentitiesAvailable {
			rows = append(rows, accessSigninRow{key: "access-person-signin-part-identity", label: "Sign-in methods", subheader: true})
			if len(p.Identities) == 0 {
				rows = append(rows, accessSigninRow{key: "access-person-signin-identity-none", label: "None", none: true})
			}
			for _, id := range p.Identities {
				detail := ""
				if d := formatServerDate(id.Created); d != "" {
					detail = "Linked " + d
				}
				rows = append(rows, accessSigninRow{key: "access-person-identity-" + id.Provider, label: id.Provider, kind: "identity", detail: detail})
			}
		}
		if p.KeysAvailable {
			rows = append(rows, accessSigninRow{key: "access-person-signin-part-key", label: "API keys", subheader: true})
			if len(p.Keys) == 0 {
				rows = append(rows, accessSigninRow{key: "access-person-signin-key-none", label: "None", none: true})
			}
			for _, k := range p.Keys {
				var parts []string
				if k.LastUsed == "" {
					parts = append(parts, "Never used")
				} else if d := formatServerDate(k.LastUsed); d != "" {
					parts = append(parts, "Last used "+d)
				}
				if k.Expires != "" {
					if d := formatServerDate(k.Expires); d != "" {
						parts = append(parts, "Expires "+d)
					}
				}
				rows = append(rows, accessSigninRow{key: "access-person-key-" + k.ID, label: k.Name, kind: "key", keyName: k, detail: strings.Join(parts, " · ")})
			}
		}
		if p.GrantsAvailable {
			rows = append(rows, accessSigninRow{key: "access-person-signin-part-grant", label: "AI clients", subheader: true})
			if len(p.Grants) == 0 {
				rows = append(rows, accessSigninRow{key: "access-person-signin-grant-none", label: "None", none: true})
			}
			for _, g := range p.Grants {
				var parts []string
				if d := formatServerDate(g.Created); d != "" {
					parts = append(parts, "Granted "+d)
				}
				if g.Expires != "" {
					if d := formatServerDate(g.Expires); d != "" {
						parts = append(parts, "Expires "+d)
					}
				}
				rows = append(rows, accessSigninRow{key: "access-person-grant-" + g.ClientName, label: g.ClientName, kind: "grant", detail: strings.Join(parts, " · ")})
			}
		}
		b.signinSrc.Items = rows
		b.signinSrc.Reload()
	}
	anySignin := p.IdentitiesAvailable || p.KeysAvailable || p.GrantsAvailable
	if b.signinTitle != nil {
		b.signinTitle.SetVisible(anySignin)
	}
	if b.signin != nil {
		b.signin.SetVisible(anySignin)
	}
	// Account section only when keys available.
	showAccount := p.KeysAvailable
	if b.accountTitle != nil {
		b.accountTitle.SetVisible(showAccount)
	}
	if b.account != nil {
		b.account.SetVisible(showAccount)
	}
	if showAccount && b.accountButton != nil {
		if p.Disabled {
			b.accountButton.SetText("Enable account")
		} else {
			b.accountButton.SetText("Disable account")
		}
		b.accountButton.SetVariant(theme.ButtonOutlined)
	}
}

func (b *AccessPerson) askToggleAccount() {
	if !b.loaded || !b.person.KeysAvailable {
		return
	}
	b.pendingKey = access.APIKey{}
	if b.person.Disabled {
		b.pendingKind = "enable"
		if b.confirmMsg != nil {
			b.confirmMsg.SetText(fmt.Sprintf("Enable %s? They can sign in again.", b.person.Name))
		}
	} else {
		b.pendingKind = "disable"
		if b.confirmMsg != nil {
			b.confirmMsg.SetText(fmt.Sprintf("Disable %s? They can no longer sign in, and their sessions and API keys stop working.", b.person.Name))
		}
	}
	if b.confirm != nil {
		b.confirm.Show(pickerBounds(b))
	}
}

func (b *AccessPerson) askRevoke(k access.APIKey) {
	b.pendingKind = "revoke"
	b.pendingKey = k
	if b.confirmMsg != nil {
		b.confirmMsg.SetText(fmt.Sprintf("Revoke the key %s? Anything using it stops working.", k.Name))
	}
	if b.confirm != nil {
		b.confirm.Show(pickerBounds(b))
	}
}

func (b *AccessPerson) cancelConfirm() {
	b.pendingKind = ""
	b.pendingKey = access.APIKey{}
	if b.confirm != nil {
		b.confirm.Close()
	}
}

func (b *AccessPerson) confirmPending() {
	kind := b.pendingKind
	key := b.pendingKey
	b.pendingKind = ""
	b.pendingKey = access.APIKey{}
	if b.confirm != nil {
		b.confirm.Close()
	}
	if kind == "" {
		return
	}
	client, err := b.client()
	if err != nil {
		b.showStatus(err.Error())
		return
	}
	go func() {
		switch kind {
		case "disable":
			err = client.SetDisabled(context.Background(), b.userID, true)
		case "enable":
			err = client.SetDisabled(context.Background(), b.userID, false)
		case "revoke":
			err = client.RevokeKey(context.Background(), key.ID)
		}
		if err != nil {
			b.showStatus(err.Error())
			if b.onRefusal != nil {
				b.onRefusal(err.Error())
			}
			return
		}
		if b.onChanged != nil {
			b.onChanged()
		}
		b.fetchPerson(b.userID)
	}()
}

func (b *AccessPerson) showStatus(msg string) {
	if b.status != nil {
		b.status.SetText(msg)
	}
}

// openCheck opens the Check access dialog for the loaded person,
// preselecting the first group in their memberships and "Wants to" view.
// The "In group" choice is every group the caller can see (ListGroups),
// so groups the person holds no role in can be checked too; memberships
// are only the fallback when that list cannot be read.
func (b *AccessPerson) openCheck() {
	if b.checkDialog == nil || b.checkBody == nil {
		return
	}
	preselect := ""
	if len(b.person.Memberships) > 0 {
		preselect = b.person.Memberships[0].GroupID
	}
	groups := b.membershipGroups()
	if client, err := b.client(); err == nil {
		if visible, lerr := client.ListGroups(context.Background()); lerr == nil {
			groups = visible
		}
	}
	b.checkDialog.Title = "Check access for " + b.person.Name
	b.checkBody.open(b.userID, b.person.Name, groups, preselect)
	b.checkDialog.Show(pickerBounds(b))
}

// membershipGroups builds the dialog's group list from the person's own
// memberships (the fallback when ListGroups cannot be read).
func (b *AccessPerson) membershipGroups() []access.Group {
	groups := make([]access.Group, 0, len(b.person.Memberships))
	seen := map[string]bool{}
	for _, m := range b.person.Memberships {
		if m.GroupID == "" || seen[m.GroupID] {
			continue
		}
		seen[m.GroupID] = true
		groups = append(groups, access.Group{ID: m.GroupID, Name: m.GroupName, Path: m.GroupPath})
	}
	return groups
}

func (b *AccessPerson) closeCheck() {
	if b.checkDialog != nil {
		b.checkDialog.Close()
	}
}
