package pages

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"example.com/garnish/app/notify"
	"example.com/garnish/app/ops"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/app/templateseeds"
	"github.com/ricochet2200/glimmer/action"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/prompts"
)

// Templates is the root widget defined by templates.glimmer.go: a local-file
// browser and editor for process template seeds
// (template-seeds/<slug>/seed.json). The picker lists templates, the tree
// shows the selected template's epic hierarchy, and the detail form edits
// the selected ticket; Save writes seed.json, never the tickets tables.
// Toolbar buttons fire the same template.new/duplicate/instantiate verbs
// the palette offers, so there is one path per action.
//
// Layout and signal wires are authored in the .glimmer.go via Build(); this
// file supplies only the imperative pieces the designer model doesn't
// express — seed loading, tree building, detail editing, and the live
// ticket creator behind instantiate.
//
// **invariant:** seed always validates — every mutation path re-saves
// through templateseeds.Save, which rejects invalid seeds, so the tree and
// the file never disagree.
// **invariant:** widget lookups happen after Build and may be nil in
// headless tests; every handler nil-guards before touching them.
type Templates struct {
	*core.BaseWidget

	projectDir func() string
	notify     notify.Func
	client     *gql.Client
	reg        *action.Registry

	slug   string
	seed   templateseeds.Seed
	selKey string
	slugs  *data.Strings
}

// NewTemplates builds the Templates page and installs its layout.
func NewTemplates() *Templates {
	page := &Templates{BaseWidget: core.NewBaseWidget("templates")}
	page.Hints.StretchH, page.Hints.StretchV = 1, 1
	page.Build()
	page.slugs = data.NewStrings()
	if picker := page.picker(); picker != nil {
		picker.SetSource(page.slugs)
	}
	return page
}

// Wire attaches the project root, the shell toast sink, and the live server
// client, then loads the first template. Re-wireable: a project switch
// re-roots the picker without rebuilding the page.
func (page *Templates) Wire(projectDir func() string, notifyFn notify.Func) {
	page.projectDir = projectDir
	page.notify = notifyFn
	page.client = gql.ClientFromAppSettings()
	page.refreshPicker()
}

// RegisterTemplateCommands declares template.new/duplicate/instantiate and
// remembers reg so toolbar buttons fire the same verbs as palette picks.
// Handlers bind at the Templates page with an application-wide fallback so
// the palette lists them from anywhere.
func (page *Templates) RegisterTemplateCommands(reg *action.Registry) {
	page.reg = reg
	templateseeds.RegisterCommands(reg, templateseeds.Deps{
		ProjectDir:       page.dir,
		SelectedTemplate: func() string { return page.slug },
		NewSlug:          page.promptSlug,
		GroupID:          page.groupID,
		CreateTicket:     page.createLiveTicket,
		OpenTemplate:     page.openSlug,
		Notify:           page.notify,
	}, page)
}

func (page *Templates) dir() string {
	if page.projectDir == nil {
		return ""
	}
	return page.projectDir()
}

func (page *Templates) picker() *inputs.ComboBox {
	c, _ := core.FindByID(page, "templates-picker").(*inputs.ComboBox)
	return c
}

func (page *Templates) tree() *inputs.Tree {
	t, _ := core.FindByID(page, "templates-tree").(*inputs.Tree)
	return t
}

func (page *Templates) alert() *inputs.NotificationList {
	a, _ := core.FindByID(page, "templates-alert").(*inputs.NotificationList)
	return a
}

func (page *Templates) input(id string) *inputs.TextInput {
	in, _ := core.FindByID(page, id).(*inputs.TextInput)
	return in
}

func inputText(in *inputs.TextInput) string {
	if in == nil {
		return ""
	}
	return strings.TrimSpace(in.Text())
}

func setInput(in *inputs.TextInput, s string) {
	if in != nil {
		in.SetText(s)
	}
}

// refreshPicker reloads the template list, keeps the current selection when
// it still exists, and opens the first template otherwise.
func (page *Templates) refreshPicker() {
	picker := page.picker()
	if picker == nil {
		return
	}
	slugs, rejected := templateseeds.List(page.dir())
	page.slugs.SetAll(slugs)
	for _, s := range slugs {
		if s == page.slug {
			page.openSlug(s)
			page.noteRejected(rejected)
			return
		}
	}
	if len(slugs) > 0 {
		page.openSlug(slugs[0])
	} else {
		page.slug = ""
		page.seed = nil
		page.selKey = ""
		page.rebuildTree()
		page.clearDetail()
	}
	page.noteRejected(rejected)
}

func (page *Templates) noteRejected(rejected map[string]string) {
	if len(rejected) == 0 {
		return
	}
	names := make([]string, 0, len(rejected))
	for n := range rejected {
		names = append(names, n)
	}
	sort.Strings(names)
	page.notify.Warning("template-load", fmt.Sprintf("Skipped invalid templates: %s.", strings.Join(names, ", ")))
}

// openSlug loads slug, selects it in the picker, and rebuilds the tree. It
// is the OpenTemplate target for the commands, so new/duplicate land on
// the template they just wrote.
func (page *Templates) openSlug(slug string) {
	seed, err := templateseeds.Load(page.dir(), slug)
	if err != nil {
		if a := page.alert(); a != nil {
			a.ShowError(err.Error())
		}
		page.notify.Error("template:"+slug, "Open template failed: "+err.Error())
		return
	}
	page.slug = slug
	page.seed = seed
	page.selKey = ""
	if picker := page.picker(); picker != nil {
		for i, v := range picker.Options() {
			if v == slug {
				picker.SetSelected(i, true)
				break
			}
		}
	}
	page.rebuildTree()
	page.clearDetail()
}

// selectTemplate drives the tree from the picker. A re-entrant change for
// the already-open slug is a no-op (openSlug syncs the picker, which may
// publish).
func (page *Templates) selectTemplate(ev inputs.ComboChangeEvent) {
	if ev.Value == "" || ev.Value == page.slug {
		return
	}
	page.openSlug(ev.Value)
}

// rebuildTree stamps the flat seed as nested rows in seed order: the epic
// stays visible as the root, tasks nest under their parents.
func (page *Templates) rebuildTree() {
	tree := page.tree()
	if tree == nil {
		return
	}
	nodes := map[string]*inputs.TreeNode{}
	var roots []*inputs.TreeNode
	for _, t := range page.seed {
		n := &inputs.TreeNode{
			Label:    t.Title,
			Texts:    []string{t.Owner, t.KB},
			Expanded: true,
			Record:   map[string]any{"key": t.Key},
		}
		nodes[t.Key] = n
	}
	for _, t := range page.seed {
		n := nodes[t.Key]
		if t.Parent == "" {
			roots = append(roots, n)
			continue
		}
		if p, ok := nodes[t.Parent]; ok {
			p.Children = append(p.Children, n)
		} else {
			roots = append(roots, n)
		}
	}
	tree.SetRoot(&inputs.TreeNode{Label: page.slug, Expanded: true, Children: roots})
	tree.SetVisible(len(page.seed) > 0)
}

// selectSeedRow drives the detail form from a tree selection.
func (page *Templates) selectSeedRow(v inputs.RowActivated) {
	if v.Node == nil {
		return
	}
	key, _ := v.Node.Record["key"].(string)
	if key == "" {
		return
	}
	for _, t := range page.seed {
		if t.Key == key {
			page.selKey = key
			page.fillDetail(t)
			return
		}
	}
}

func (page *Templates) fillDetail(t templateseeds.SeedTicket) {
	setInput(page.input("templates-in-title"), t.Title)
	setInput(page.input("templates-in-owner"), t.Owner)
	setInput(page.input("templates-in-kb"), t.KB)
	setInput(page.input("templates-in-question"), t.Question)
}

func (page *Templates) clearDetail() {
	setInput(page.input("templates-in-title"), "")
	setInput(page.input("templates-in-owner"), "")
	setInput(page.input("templates-in-kb"), "")
	setInput(page.input("templates-in-question"), "")
}

// saveDetail writes the detail form back onto the selected ticket and
// persists seed.json. Titles re-render in the tree, so it rebuilds.
func (page *Templates) saveDetail() {
	if page.slug == "" {
		page.notify.Info("template-save", "Select a template first.")
		return
	}
	if page.selKey == "" {
		page.notify.Info("template-save", "Select a ticket first.")
		return
	}
	for i, t := range page.seed {
		if t.Key != page.selKey {
			continue
		}
		page.seed[i].Title = inputText(page.input("templates-in-title"))
		page.seed[i].Owner = inputText(page.input("templates-in-owner"))
		page.seed[i].KB = inputText(page.input("templates-in-kb"))
		page.seed[i].Question = inputText(page.input("templates-in-question"))
	}
	if err := templateseeds.Save(page.dir(), page.slug, page.seed); err != nil {
		if a := page.alert(); a != nil {
			a.ShowError(err.Error())
		}
		page.notify.Error("template-save:"+page.slug, "Save failed: "+err.Error())
		return
	}
	page.rebuildTree()
	page.notify.Success("template-save:"+page.slug, fmt.Sprintf("Saved %q.", page.slug))
}

// addTask appends a task under the selection (or the epic when nothing is
// selected) and selects it for editing.
func (page *Templates) addTask() {
	if page.slug == "" {
		page.notify.Info("template-add", "Select a template first.")
		return
	}
	parent := page.selKey
	if parent == "" {
		for _, t := range page.seed {
			if t.Parent == "" {
				parent = t.Key
				break
			}
		}
	}
	key := page.uniqueKey("new-task")
	page.seed = append(page.seed, templateseeds.SeedTicket{Key: key, Parent: parent, Title: "New task"})
	if err := templateseeds.Save(page.dir(), page.slug, page.seed); err != nil {
		page.seed = page.seed[:len(page.seed)-1]
		page.notify.Error("template-add:"+page.slug, "Add failed: "+err.Error())
		return
	}
	page.rebuildTree()
	page.selKey = key
	page.fillDetail(page.seed[len(page.seed)-1])
}

// deleteSelected removes the selection and its subtasks after confirm. The
// epic is refused: removing the root unroots the template, so deleting a
// whole template means removing its folder.
func (page *Templates) deleteSelected() {
	if page.selKey == "" {
		page.notify.Info("template-delete", "Select a ticket first.")
		return
	}
	var target *templateseeds.SeedTicket
	for i, t := range page.seed {
		if t.Key == page.selKey {
			target = &page.seed[i]
			break
		}
	}
	if target == nil {
		return
	}
	if target.Parent == "" {
		page.notify.Info("template-delete", "Cannot delete the epic — remove the template folder to delete a template.")
		return
	}
	tree := page.tree()
	prompts.Confirm(tree, "Delete this ticket and its subtasks?", "Delete", func() {
		key := page.selKey
		page.seed = removeSubtree(page.seed, key)
		if err := templateseeds.Save(page.dir(), page.slug, page.seed); err != nil {
			page.notify.Error("template-delete:"+key, "Delete failed: "+err.Error())
			return
		}
		page.selKey = ""
		page.rebuildTree()
		page.clearDetail()
		page.notify.Success("template-delete:"+key, "Deleted.")
	})
}

// removeSubtree drops key and its descendants, preserving order. Pure so
// tests cover the pruning without driving the confirm dialog.
func removeSubtree(seed templateseeds.Seed, key string) templateseeds.Seed {
	drop := map[string]bool{key: true}
	for changed := true; changed; {
		changed = false
		for _, t := range seed {
			if drop[t.Parent] && !drop[t.Key] {
				drop[t.Key] = true
				changed = true
			}
		}
	}
	kept := seed[:0]
	for _, t := range seed {
		if !drop[t.Key] {
			kept = append(kept, t)
		}
	}
	return kept
}

// uniqueKey derives a filename-safe key from want, suffixing until free
// of the seed's keys.
func (page *Templates) uniqueKey(want string) string {
	base := slugify(want)
	taken := map[string]bool{}
	for _, t := range page.seed {
		taken[t.Key] = true
	}
	if !taken[base] {
		return base
	}
	for i := 2; ; i++ {
		cand := fmt.Sprintf("%s-%d", base, i)
		if !taken[cand] {
			return cand
		}
	}
}

// slugify maps free text to a filename-safe slug ("Acme Onboarding" →
// "acme-onboarding"), falling back to "template" when nothing survives.
func slugify(s string) string {
	base := strings.ToLower(s)
	base = strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			return r
		}
		return '-'
	}, base)
	base = strings.Trim(base, "-")
	if base == "" {
		return "template"
	}
	return base
}

// runCommand fires a template verb; toolbar buttons share the palette path.
func (page *Templates) runCommand(id string) {
	if page.reg == nil {
		page.notify.Info("templates", "Commands not wired yet.")
		return
	}
	_, _ = page.reg.Run(context.Background(), page, id, action.EmptyArgs())
}

// promptSlug reads the toolbar name field for template.new/duplicate,
// slugifying free text ("Acme Onboarding" → "acme-onboarding") so the
// verbs accept human input instead of demanding file-safe names. Duplicate
// detection stays in the verbs, which own the template namespace.
func (page *Templates) promptSlug() (string, bool) {
	if inputText(page.input("templates-new-name")) == "" {
		page.notify.Info("templates", "Type a template name first.")
		return "", false
	}
	return slugify(inputText(page.input("templates-new-name"))), true
}

// groupID reads the toolbar group field for template.instantiate.
func (page *Templates) groupID() string {
	return inputText(page.input("templates-group"))
}

// createLiveTicket is the templateseeds.Creator behind template.instantiate:
// one base ticket row per seed ticket, parent remapped to the new IDs. The
// server auto-manages the ltree path from parentId — no client path patch.
// Assignee overrides have no generic mutation yet — bulk-assign the epic
// subtree with the ticket verbs after instantiate — so a non-empty assignee
// is an explicit error, never a silent drop.
func (page *Templates) createLiveTicket(ctx context.Context, t templateseeds.SeedTicket, parentID, assignee string) (string, error) {
	if page.client == nil {
		return "", fmt.Errorf("not connected")
	}
	group := page.groupID()
	if group == "" {
		return "", fmt.Errorf("set a group ID first")
	}
	if assignee != "" {
		return "", fmt.Errorf("assignee overrides need a bound ticket source (assign after instantiate)")
	}
	res, err := gql.Run[ops.CreateTicketResult](ctx, page.client, ops.CreateTicket{Title: t.Title, GroupID: group, ParentID: parentID})
	if err != nil {
		return "", err
	}
	return res.CreateTickets.ID, nil
}
