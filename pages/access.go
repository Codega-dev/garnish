package pages

import (
	"context"
	"sort"
	"strings"
	"sync"

	"example.com/garnish/app/access"
	"example.com/garnish/app/appsettings"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// Access is the Access page: the group tree on the leading side and, on
// the other side, the selected group's path, what a role held there reaches
// and the direct members holding roles there and the indirect members
// reaching it from above.
//
// **invariant:** the page never offers a group action it cannot read:
// personal groups are left out, a failed load shows its reason on the
// alert and leaves the last tree intact, and an empty server hides the
// detail area.
type Access struct {
	*core.BaseWidget

	alert  *inputs.NotificationList
	tree   *inputs.Tree
	detail *inputs.Container
	title  *inputs.Label
	reach  *inputs.Label
	tabs   *inputs.TabView
	people *AccessPeople
	roles  *AccessRoles
	editor *AccessRoleEditor

	client     func() (*access.Client, error)
	groups     []access.Group
	selectedID string
	loaded     bool

	// alertMu serializes showFailure: loads run on background goroutines
	// (loadGroups, AccessPeople.loadMembers, ...) and two may fail at
	// once. NotificationList.Set writes its arrivals map unsynchronized,
	// so concurrent calls crash the process with "concurrent map writes".
	alertMu sync.Mutex
}

// emptyTreeSource gives a constructed Tree a data source before its first
// load, so the live page sweep sees a bound collection rather than an
// unbound view. The first render swaps it for the group-tree source.
func emptyTreeSource() inputs.DataSource {
	return &inputs.SliceSource[struct{}]{}
}

// NewAccess builds the Access page and defers the group load to the first
// time the page is shown.
func NewAccess() *Access {
	page := &Access{BaseWidget: core.NewBaseWidget("access")}
	page.Build()
	page.alert, _ = core.FindByID(page, "access-alert").(*inputs.NotificationList)
	page.tree, _ = core.FindByID(page, "access-tree").(*inputs.Tree)
	if page.tree != nil {
		page.tree.SetSource(emptyTreeSource())
	}
	page.detail, _ = core.FindByID(page, "access-detail").(*inputs.Container)
	page.title, _ = core.FindByID(page, "access-title").(*inputs.Label)
	page.reach, _ = core.FindByID(page, "access-reach").(*inputs.Label)
	page.people, _ = core.FindByID(page, "access-people").(*AccessPeople)
	page.tabs, _ = core.FindByID(page, "access-tabs").(*inputs.TabView)
	page.roles, _ = core.FindByID(page, "access-roles").(*AccessRoles)
	page.editor, _ = core.FindByID(page, "access-role-editor").(*AccessRoleEditor)
	page.client = func() (*access.Client, error) {
		cfg := appsettings.Load()
		return access.New(cfg.ServerURL, cfg.DataToken())
	}
	if page.people != nil {
		page.people.onError = page.showFailure
	}
	if page.roles != nil {
		page.roles.onError = page.showFailure
		page.roles.onOpen = func(r access.RoleSummary) {
			if page.editor != nil {
				if page.tabs != nil {
					page.tabs.SetVisible(false)
				}
				if page.tree != nil {
					page.tree.SetVisible(false)
				}
				page.editor.SetVisible(true)
				path := ""
				for _, g := range page.groups {
					if g.ID == r.GroupID {
						path = g.Path
					}
				}
				page.editor.groups = page.groups
				page.editor.groupID = r.GroupID
				page.editor.Open(r.ID, path)
			}
		}
	}
	if page.editor != nil {
		page.editor.onError = page.showFailure
		page.editor.onBack = func() {
			page.editor.SetVisible(false)
			if page.tree != nil {
				page.tree.SetVisible(true)
			}
			if page.tabs != nil {
				page.tabs.SetVisible(true)
			}
			if page.roles != nil && page.selectedID != "" {
				page.roles.ShowGroup(page.selectedID)
			}
		}
	}
	page.OnAppear = func() {
		if page.loaded {
			return
		}
		page.loaded = true
		page.loadGroups()
	}
	return page
}

func (p *Access) loadGroups() {
	client, err := p.client()
	if err != nil {
		p.showFailure(err.Error())
		return
	}
	go func() {
		groups, err := client.ListGroups(context.Background())
		if err != nil {
			p.showFailure(err.Error())
			return
		}
		p.showGroups(groups)
	}()
}

func (p *Access) showGroups(groups []access.Group) {
	visible := make([]access.Group, 0, len(groups))
	for _, g := range groups {
		if g.Kind == "personal" {
			continue
		}
		visible = append(visible, g)
	}
	sort.SliceStable(visible, func(i, j int) bool { return visible[i].Path < visible[j].Path })
	p.groups = visible
	if p.people != nil {
		p.people.setGroups(visible)
	}
	if len(visible) == 0 {
		if p.tree != nil {
			p.tree.SetSource(emptyTreeSource())
		}
		if p.detail != nil {
			p.detail.SetVisible(false)
		}
		p.selectedID = ""
		return
	}
	if p.detail != nil {
		p.detail.SetVisible(true)
	}
	p.renderTree(visible)
	// With no group selected the first group is selected.
	if p.selectedID == "" && p.tree != nil {
		first := visible[0]
		for _, node := range p.tree.VisibleNodes() {
			if p.tree.RowKeyOf(node) == inputs.RowKey(first.ID) {
				p.tree.Select(node)
				break
			}
		}
	}
}

func (p *Access) renderTree(groups []access.Group) {
	if p.tree == nil {
		return
	}
	top := make([]access.Group, 0, len(groups))
	for _, g := range groups {
		if p.parentGroup(groups, g) == "" {
			top = append(top, g)
		}
	}
	kids := func(g access.Group) []access.Group {
		var out []access.Group
		for _, cand := range groups {
			if p.parentGroup(groups, cand) == g.ID {
				out = append(out, cand)
			}
		}
		return out
	}
	p.tree.SetSource(&inputs.SliceSource[access.Group]{
		Items: top,
		Key:   func(g access.Group) inputs.RowKey { return inputs.RowKey(g.ID) },
		Row: func(g access.Group) inputs.Row {
			return inputs.Row{
				Key:     inputs.RowKey(g.ID),
				Label:   g.Name,
				HasKids: len(kids(g)) > 0,
				Record:  map[string]any{"id": g.ID, "name": g.Name, "path": g.Path},
			}
		},
		Kids: kids,
	})
	// Expand every group with children, parents before children: groups
	// are in Path order, so a parent always precedes its children.
	for _, g := range groups {
		if len(kids(g)) > 0 {
			p.tree.ExpandKey(inputs.RowKey(g.ID))
		}
	}
}

func (p *Access) parentGroup(groups []access.Group, g access.Group) string {
	best := ""
	for _, cand := range groups {
		if cand.ID == g.ID {
			continue
		}
		if !strings.HasPrefix(g.Path, cand.Path+".") {
			continue
		}
		if best == "" || len(cand.Path) > len(best) {
			best = cand.Path
		}
	}
	if best == "" {
		return ""
	}
	for _, cand := range groups {
		if cand.Path == best {
			return cand.ID
		}
	}
	return ""
}

func (p *Access) selectGroup(node *inputs.TreeNode) {
	if node == nil || node.Record == nil {
		return
	}
	id, _ := node.Record["id"].(string)
	if id == "" {
		return
	}
	p.selectedID = id
	if p.title != nil {
		p.title.SetText(accessTitle(p.groups, id))
	}
	if p.reach != nil {
		p.reach.SetText(access.ReachSentence(p.groups, id))
	}
	if p.people != nil {
		p.people.ShowGroup(id)
	}
	if p.roles != nil {
		p.roles.ShowGroup(id)
	}
}

func accessTitle(groups []access.Group, id string) string {
	for _, g := range groups {
		if g.ID == id {
			return groupDisplayText(groups, g)
		}
	}
	return ""
}

// groupDisplayText turns a group into its display text by the rule
// accessTitle uses: the names of the path's prefixes, joined by " / ",
// with the root "system" left out unless it is the group itself. A
// prefix the given groups do not know falls back to the path's own
// segment. A group the given groups do not know at all — by id — reads
// as the path's last segment.
func groupDisplayText(groups []access.Group, target access.Group) string {
	if target.ID != "" {
		known := false
		for _, g := range groups {
			if g.ID == target.ID {
				known = true
				break
			}
		}
		if !known {
			if i := strings.LastIndex(target.Path, "."); i >= 0 {
				return target.Path[i+1:]
			}
			if target.Path != "" {
				return target.Path
			}
			return target.Name
		}
	}
	if target.Path == "" {
		if target.Name != "" {
			return target.Name
		}
		return target.ID
	}
	byPath := map[string]string{}
	for _, g := range groups {
		byPath[g.Path] = g.Name
	}
	segments := strings.Split(target.Path, ".")
	names := make([]string, 0, len(segments))
	prefix := ""
	for _, seg := range segments {
		if prefix == "" {
			prefix = seg
		} else {
			prefix += "." + seg
		}
		name := byPath[prefix]
		if name == "" {
			name = seg
		}
		if prefix == "system" && target.Path != "system" {
			continue
		}
		names = append(names, name)
	}
	return strings.Join(names, " / ")
}

func (p *Access) showFailure(msg string) {
	if p.alert == nil {
		return
	}
	p.alertMu.Lock()
	defer p.alertMu.Unlock()
	p.alert.Set(inputs.NoticeData{Body: msg, Dismissible: true})
	p.alert.Show()
}
