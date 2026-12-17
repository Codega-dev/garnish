package pages

import (
	"testing"

	"example.com/garnish/app/notify"
	"example.com/garnish/app/templateseeds"
	"github.com/ricochet2200/glimmer/action"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

func seedFixture() templateseeds.Seed {
	return templateseeds.Seed{
		{Key: "epic", Title: "Onboarding"},
		{Key: "step-1", Parent: "epic", Title: "First step", Owner: "ada", KB: "intro"},
		{Key: "step-2", Parent: "epic", Title: "Second step"},
		{Key: "step-1a", Parent: "step-1", Title: "Subtask"},
	}
}

func newTemplatesForTest(t *testing.T, dir string) (*Templates, *[]notify.Note) {
	t.Helper()
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })
	page := unmountAtEnd(t, NewTemplates())
	var notes []notify.Note
	page.Wire(func() string { return dir }, notify.Func(func(n notify.Note) { notes = append(notes, n) }))
	return page, &notes
}

func writeSeed(t *testing.T, dir, slug string) {
	t.Helper()
	if err := templateseeds.Save(dir, slug, seedFixture()); err != nil {
		t.Fatalf("Save: %v", err)
	}
}

func TestTemplatesPickerListsSlugs(t *testing.T) {
	dir := t.TempDir()
	writeSeed(t, dir, "zeta")
	writeSeed(t, dir, "acme")
	page, _ := newTemplatesForTest(t, dir)
	picker, _ := core.FindByID(page, "templates-picker").(*inputs.ComboBox)
	if picker == nil {
		t.Fatalf("picker missing")
	}
	got := picker.Options()
	if len(got) != 2 || got[0] != "acme" || got[1] != "zeta" {
		t.Fatalf("picker options: %v", got)
	}
	// First slug auto-opens.
	if page.slug != "acme" || len(page.seed) != 4 {
		t.Fatalf("auto-open: slug=%q seed=%d", page.slug, len(page.seed))
	}
}

func TestTemplatesSelectLoadsSeed(t *testing.T) {
	dir := t.TempDir()
	writeSeed(t, dir, "acme")
	page, _ := newTemplatesForTest(t, dir)
	page.selectTemplate(inputs.ComboChangeEvent{Value: "acme"})
	if page.slug != "acme" {
		t.Fatalf("slug: %q", page.slug)
	}
	// Re-selecting the open slug is a no-op.
	page.seed = nil
	page.selectTemplate(inputs.ComboChangeEvent{Value: "acme"})
	if page.seed != nil {
		t.Fatalf("re-select should no-op")
	}
}

func TestTemplatesSelectRowFillsDetail(t *testing.T) {
	dir := t.TempDir()
	writeSeed(t, dir, "acme")
	page, _ := newTemplatesForTest(t, dir)
	page.selectSeedRow(inputs.RowActivated{Node: &inputs.TreeNode{Record: map[string]any{"key": "step-1"}}})
	if page.selKey != "step-1" {
		t.Fatalf("selKey: %q", page.selKey)
	}
	title, _ := core.FindByID(page, "templates-in-title").(*inputs.TextInput)
	owner, _ := core.FindByID(page, "templates-in-owner").(*inputs.TextInput)
	if title.Text() != "First step" || owner.Text() != "ada" {
		t.Fatalf("detail: title=%q owner=%q", title.Text(), owner.Text())
	}
}

func TestTemplatesSaveRoundTrip(t *testing.T) {
	dir := t.TempDir()
	writeSeed(t, dir, "acme")
	page, notes := newTemplatesForTest(t, dir)
	page.selectSeedRow(inputs.RowActivated{Node: &inputs.TreeNode{Record: map[string]any{"key": "step-2"}}})
	title, _ := core.FindByID(page, "templates-in-title").(*inputs.TextInput)
	title.SetText("Renamed step")
	page.saveDetail()
	got, err := templateseeds.Load(dir, "acme")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got[2].Title != "Renamed step" {
		t.Fatalf("saved title: %q", got[2].Title)
	}
	if len(*notes) == 0 {
		t.Fatal("saveDetail reported no note")
	}
	if last := (*notes)[len(*notes)-1]; last.Kind != notify.Success ||
		last.Topic != "template-save:acme" || last.Text != `Saved "acme".` {
		t.Fatalf("last note = %+v, want Success on template-save:acme with %q", last, `Saved "acme".`)
	}
}

func TestTemplatesAddTask(t *testing.T) {
	dir := t.TempDir()
	writeSeed(t, dir, "acme")
	page, _ := newTemplatesForTest(t, dir)
	page.selectSeedRow(inputs.RowActivated{Node: &inputs.TreeNode{Record: map[string]any{"key": "step-1"}}})
	page.addTask()
	if len(page.seed) != 5 {
		t.Fatalf("seed len: %d", len(page.seed))
	}
	last := page.seed[4]
	if last.Parent != "step-1" || last.Title != "New task" {
		t.Fatalf("added: %+v", last)
	}
	if _, err := templateseeds.Load(dir, "acme"); err != nil {
		t.Fatalf("persisted seed invalid: %v", err)
	}
}

func TestTemplatesDeleteEpicRefused(t *testing.T) {
	dir := t.TempDir()
	writeSeed(t, dir, "acme")
	page, notes := newTemplatesForTest(t, dir)
	page.selectSeedRow(inputs.RowActivated{Node: &inputs.TreeNode{Record: map[string]any{"key": "epic"}}})
	page.deleteSelected()
	if len(page.seed) != 4 {
		t.Fatalf("epic deleted")
	}
	if len(*notes) == 0 {
		t.Fatal("expected refusal note")
	}
	if last := (*notes)[len(*notes)-1]; last.Kind != notify.Info || last.Text == "" {
		t.Fatalf("refusal note = %+v, want Info with text", last)
	}
}

func TestRemoveSubtree(t *testing.T) {
	got := removeSubtree(seedFixture(), "step-1")
	if len(got) != 2 || got[0].Key != "epic" || got[1].Key != "step-2" {
		t.Fatalf("pruned: %+v", got)
	}
}

func TestSlugify(t *testing.T) {
	if slugify("Acme Onboarding!") != "acme-onboarding" {
		t.Fatalf("slugify: %q", slugify("Acme Onboarding!"))
	}
	if slugify("!!!") != "template" {
		t.Fatalf("fallback: %q", slugify("!!!"))
	}
}

func TestTemplatesCommandsWired(t *testing.T) {
	dir := t.TempDir()
	writeSeed(t, dir, "acme")
	page, _ := newTemplatesForTest(t, dir)
	reg := action.New()
	page.RegisterTemplateCommands(reg)
	for _, id := range []string{"template.new", "template.duplicate", "template.instantiate"} {
		if _, ok := reg.Resolve(page, id); !ok {
			t.Fatalf("%s not registered", id)
		}
	}
	// Toolbar New flows through the verb: name field seeds the slug.
	name, _ := core.FindByID(page, "templates-new-name").(*inputs.TextInput)
	name.SetText("Beta Process")
	page.runCommand("template.new")
	if page.slug != "beta-process" {
		t.Fatalf("slug after new: %q", page.slug)
	}
}
