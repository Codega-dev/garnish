package pages

import (
	"context"
	"fmt"
	"strings"
	"time"

	"example.com/garnish/app/access"
	"example.com/garnish/app/accessrequests"
	"example.com/garnish/app/appsettings"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

const previewDebounce = 100 * time.Millisecond

// AccessAddPeople is the body of the Add people dialog: a ChipInput for email
// addresses or @domain entries, the group's radio role list (exception roles
// left out, each role carrying a "Has deny rules" warning chip when it has
// deny rules), a "What happens" area listing the server's dry-run step
// lines, the group's reach sentence and, when the chosen role has deny
// rules, the deny-rules sentence, plus a status label.
//
// **invariant:** the preview is a dry run against the server; the dialog
// writes nothing until confirm sends the real call. While a preview
// request is pending the previous lines stay shown.
type AccessAddPeople struct {
	*core.BaseWidget

	entries *inputs.ChipInput
	roles   *inputs.RadioButton
	noRoles *inputs.Label
	what    *inputs.Label
	status  *inputs.Label

	client      func() (*access.Client, error)
	rolesClient func() (*accessrequests.Client, error)
	// addFn, when set, performs the add-people call instead of the
	// client's (tests inject it; fixed mode routes through it).
	addFn func(ctx context.Context, groupID, roleID string, entries []string, dryRun bool) (access.AddPeopleResult, error)

	group    access.Group
	groups   []access.Group
	roleList []accessrequests.Role

	fixed         bool
	seq           int
	entryErr      string
	previewSeq    int
	previewTimer  *time.Timer
	previewSteps  []access.ServerStep
	previewKey    string
	previewActive bool
}

// NewAccessAddPeople builds the Add people dialog body, installs the entry
// validator (access.ParseEntry) and resolves its declared parts.
func NewAccessAddPeople() *AccessAddPeople {
	b := &AccessAddPeople{BaseWidget: core.NewBaseWidget("access-add-people")}
	b.Build()
	b.entries, _ = core.FindByID(b, "access-add-people-entries").(*inputs.ChipInput)
	b.roles, _ = core.FindByID(b, "access-add-people-roles").(*inputs.RadioButton)
	b.noRoles, _ = core.FindByID(b, "access-add-people-no-roles").(*inputs.Label)
	b.what, _ = core.FindByID(b, "access-add-people-what").(*inputs.Label)
	b.status, _ = core.FindByID(b, "access-add-people-status").(*inputs.Label)
	if b.entries != nil {
		b.entries.SetValidator(func(s string) error {
			_, err := access.ParseEntry(s)
			if err != nil {
				b.entryErr = err.Error()
			} else {
				b.entryErr = ""
			}
			return err
		})
	}
	b.client = func() (*access.Client, error) {
		cfg := appsettings.Load()
		return access.New(cfg.ServerURL, cfg.DataToken())
	}
	b.rolesClient = func() (*accessrequests.Client, error) {
		cfg := appsettings.Load()
		return accessrequests.New(cfg.ServerURL, cfg.DataToken())
	}
	return b
}

// open resets the body for one group and loads its roles from the server.
func (b *AccessAddPeople) open(group access.Group, groups []access.Group) {
	b.fixed = false
	b.seq++
	b.group = group
	b.groups = append([]access.Group(nil), groups...)
	b.previewSteps = nil
	b.previewKey = ""
	b.entryErr = ""
	if b.entries != nil {
		b.entries.SetValues(nil)
	}
	b.setStatus("")
	b.fillRoleList(nil)
	if b.noRoles != nil {
		b.noRoles.SetVisible(false)
	}
	b.renderStatic()
	b.load()
}

// openFixed resets the body for one group from already-loaded roles (a test
// or staged preview). It does not talk to the server.
func (b *AccessAddPeople) openFixed(group access.Group, groups []access.Group, roles []accessrequests.Role) {
	b.fixed = true
	b.seq++
	b.group = group
	b.groups = append([]access.Group(nil), groups...)
	b.previewSteps = nil
	b.previewKey = ""
	b.entryErr = ""
	if b.entries != nil {
		b.entries.SetValues(nil)
	}
	b.setStatus("")
	b.fillRoleList(roles)
}

func (b *AccessAddPeople) load() {
	seq := b.seq
	group := b.group
	go func() {
		rc, err := b.rolesClient()
		if err != nil {
			if b.seq == seq {
				b.fail(err.Error())
			}
			return
		}
		roles, err := rc.ListRoles(context.Background(), group.ID)
		if err != nil {
			if b.seq == seq {
				b.fail(err.Error())
			}
			return
		}
		if b.seq != seq {
			return
		}
		b.fillRoleList(roles)
	}()
}

// fillRoleList replaces the role radio list: exception roles are left out, and a
// role carrying deny rules gets a "Has deny rules" warning chip in its card.
// With no roles at all the "no roles yet" line replaces the list.
func (b *AccessAddPeople) fillRoleList(roles []accessrequests.Role) {
	filtered := make([]accessrequests.Role, 0, len(roles))
	for _, r := range roles {
		if r.Exception() {
			continue
		}
		filtered = append(filtered, r)
	}
	b.roleList = filtered
	if b.roles == nil {
		b.renderStatic()
		return
	}
	b.roles.OptionWidgets = nil
	b.roles.Descriptions = nil
	b.roles.Trailing = nil
	b.roles.Selected = map[int]bool{}
	b.roles.SelectedIndex = -1
	if len(filtered) == 0 {
		b.roles.SetOptions([]string{})
		b.roles.SetVisible(false)
		if b.noRoles != nil {
			b.noRoles.SetVisible(true)
		}
		b.renderStatic()
		return
	}
	if b.noRoles != nil {
		b.noRoles.SetVisible(false)
	}
	b.roles.SetVisible(true)
	names := make([]string, len(filtered))
	for i, r := range filtered {
		names[i] = r.Name
	}
	b.roles.SetOptions(names)
	for i, r := range filtered {
		if !r.HasDeny {
			continue
		}
		chip := inputs.NewStatusChip("access-add-people-role-"+r.ID+"-deny", "Has deny rules", "", inputs.ToneWarning)
		row := newCellBox("access-add-people-role-"+r.ID+"-row",
			layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)), chip)
		for len(b.roles.OptionWidgets) <= i {
			b.roles.OptionWidgets = append(b.roles.OptionWidgets, nil)
		}
		b.roles.OptionWidgets[i] = row
		row.SetParent(b.roles)
	}
	b.renderStatic()
}

func (b *AccessAddPeople) onEntriesChanged() {
	b.setStatus("")
	b.entryErr = ""
	b.requestPreview()
}

func (b *AccessAddPeople) onRoleChanged(v inputs.RadioChangeEvent) {
	b.setStatus("")
	b.requestPreview()
}

func (b *AccessAddPeople) parsedEntries() ([]access.Entry, error) {
	if b.entries == nil {
		return nil, nil
	}
	values := b.entries.Values()
	out := make([]access.Entry, 0, len(values))
	for _, v := range values {
		e, err := access.ParseEntry(v)
		if err != nil {
			return out, err
		}
		out = append(out, e)
	}
	return out, nil
}

func (b *AccessAddPeople) selectedRole() *accessrequests.Role {
	if b.roles == nil {
		return nil
	}
	i := b.roles.SelectedIndex
	if i < 0 || i >= len(b.roleList) {
		return nil
	}
	r := b.roleList[i]
	return &r
}

// requestPreview asks the server for a dry run of the current entries and
// role, at most once per settled change. While a request is pending the
// previous lines stay shown.
func (b *AccessAddPeople) requestPreview() {
	entries, err := b.parsedEntries()
	role := b.selectedRole()
	if err != nil || len(entries) == 0 || role == nil {
		// No valid preview input: drop any stale steps but keep the
		// reach and deny sentences.
		if len(b.previewSteps) > 0 {
			b.previewSteps = nil
			b.previewKey = ""
			b.renderStatic()
		}
		return
	}
	strs := make([]string, len(entries))
	for i, e := range entries {
		strs[i] = e.String()
	}
	key := b.group.ID + "\x00" + role.ID + "\x00" + strings.Join(strs, "\x00")
	if key == b.previewKey && b.previewActive {
		return
	}
	b.previewKey = key
	if b.previewTimer != nil {
		b.previewTimer.Stop()
	}
	b.previewTimer = time.AfterFunc(previewDebounce, func() {
		b.runPreview(strs, role)
	})
}

func (b *AccessAddPeople) runPreview(entries []string, role *accessrequests.Role) {
	// Re-check the key still matches the current input.
	curEntries, err := b.parsedEntries()
	curRole := b.selectedRole()
	if err != nil || curRole == nil || curRole.ID != role.ID {
		return
	}
	cur := make([]string, len(curEntries))
	for i, e := range curEntries {
		cur[i] = e.String()
	}
	if strings.Join(cur, "\x00") != strings.Join(entries, "\x00") {
		return
	}
	b.previewSeq++
	seq := b.previewSeq
	b.previewActive = true
	if b.fixed {
		if b.addFn == nil {
			b.previewActive = false
			return
		}
		res, err := b.addFn(context.Background(), b.group.ID, role.ID, entries, true)
		if seq != b.previewSeq {
			return
		}
		b.previewActive = false
		if err != nil {
			return
		}
		b.previewSteps = res.Steps
		b.renderStatic()
		return
	}
	go func() {
		client, err := b.client()
		if err != nil {
			if seq == b.previewSeq {
				b.previewActive = false
			}
			return
		}
		res, err := client.AddPeople(context.Background(), b.group.ID, role.ID, entries, true)
		if seq != b.previewSeq {
			return
		}
		b.previewActive = false
		if err != nil {
			return
		}
		b.previewSteps = res.Steps
		b.renderStatic()
	}()
}

func (b *AccessAddPeople) renderStatic() {
	role := b.selectedRole()
	lines := make([]string, 0, len(b.previewSteps)+2)
	for _, s := range b.previewSteps {
		lines = append(lines, access.StepLine(s, roleNameOf(role)))
	}
	if reach := access.ReachSentence(b.groups, b.group.ID); reach != "" {
		lines = append(lines, reach)
	}
	if role != nil && role.HasDeny {
		lines = append(lines, fmt.Sprintf("%s has deny rules. They override every other role these people hold.", role.Name))
	}
	if b.what != nil {
		b.what.SetText(strings.Join(lines, "\n"))
	}
}

func roleNameOf(r *accessrequests.Role) string {
	if r == nil {
		return ""
	}
	return r.Name
}

// prepareAdd validates the dialog and returns the group ID, role ID and
// entry strings for the real call, or a reason. A non-empty reason means
// nothing should be written and the status line shows it.
func (b *AccessAddPeople) prepareAdd() (groupID, roleID string, entries []string, reason string) {
	if b.entries == nil {
		return "", "", nil, "Add at least one email address or @domain."
	}
	if b.entries.Invalid() {
		r := b.entryErr
		if r == "" {
			r = "That entry is not an email address or @domain."
		}
		return "", "", nil, r
	}
	if len(b.entries.Values()) == 0 {
		return "", "", nil, "Add at least one email address or @domain."
	}
	parsed, err := b.parsedEntries()
	if err != nil {
		return "", "", nil, err.Error()
	}
	role := b.selectedRole()
	if role == nil {
		if len(b.roleList) == 0 {
			return "", "", nil, "This group has no roles yet."
		}
		return "", "", nil, "Choose a role."
	}
	strs := make([]string, len(parsed))
	for i, e := range parsed {
		strs[i] = e.String()
	}
	return b.group.ID, role.ID, strs, ""
}

func (b *AccessAddPeople) setStatus(msg string) {
	if b.status != nil {
		b.status.SetText(msg)
	}
}

func (b *AccessAddPeople) fail(msg string) { b.setStatus(msg) }
