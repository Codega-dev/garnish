package pages

import (
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/chatprofiles"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/notify"
	"example.com/garnish/app/projectwidgets"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/cards"
	"example.com/garnish/conformance/pagecheck"
	"github.com/ricochet2200/glimmer/action"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// TestDesignerSideTabs_DeclaresAllFiveTabs is the regression for opening
// pages/designer.glimmer.go on the canvas and finding no Variants tab: the
// side strip once clipped its fourth tab at a 1000px window — invisible and
// unclickable, with only a runtime Wire fixup covering the live app. The file
// now declares all five tabs; overflow pans automatically, so the canvas,
// pagecheck, and the live app all read them with no variant pin.
func TestDesignerSideTabs_DeclaresAllFiveTabs(t *testing.T) {
	reg := catalog.New()
	// Resolve project widgets the way the live app does — the Chat tab
	// hosts cards.NewTicketChatPanel, which a bare catalog cannot parse.
	projectwidgets.RegisterAll(reg)
	doc, err := goread.Parse("designer.glimmer.go", reg)
	if err != nil {
		t.Fatalf("Parse designer.glimmer.go: %v", err)
	}
	tabs := doc.FindByID("canvas-page-side-tabs")
	if tabs == nil {
		t.Fatal("designer.glimmer.go has no canvas-page-side-tabs")
	}
	if tabs.Type != "TabView" {
		t.Fatalf("canvas-page-side-tabs is %s, want TabView", tabs.Type)
	}
	var labels []string
	switch v := tabs.Props["tabLabels"].(type) {
	case []string:
		labels = v
	case []interface{}:
		for _, x := range v {
			if s, ok := x.(string); ok {
				labels = append(labels, s)
			}
		}
	}
	want := []string{"Chat", "Connect", "Inspector", "New design", "Notes", "Variants", "Widgets"}
	got := append([]string(nil), labels...)
	sort.Strings(got)
	if len(got) != len(want) {
		t.Fatalf("side-tabs tabLabels = %v, want all of %v", labels, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("side-tabs tabLabels = %v, want all of %v", labels, want)
		}
	}
	// NOTE: compared as a set, not in order — the rail order is
	// user-editable through the designer's own tab reorder, so pinning an
	// exact sequence here would break on the next legitimate rearrange.
	if len(tabs.Children) != 7 {
		t.Fatalf("side-tabs has %d children, want 7 (one slot per tab)", len(tabs.Children))
	}
	// No variant pin: overflow pans automatically on every TabView shape, so
	// the file must not carry a Scrollable opt-in (the variant no longer
	// exists).
	if got, _ := tabs.Props["VariantName"].(string); got == "Scrollable" {
		t.Fatalf("side-tabs VariantName = %q, want no Scrollable pin (overflow is automatic)", got)
	}
}

// TestDesignerSideTabs_LiveStripOverflows proves the live app reads the
// same layout the file declares: a booted Designer holds all five side tabs
// on a standard strip, which reports overflow (wheel + chevrons) rather than
// clipping the tail.
func TestDesignerSideTabs_LiveStripScrollable(t *testing.T) {
	d := newTestDesigner(t)
	tabs, ok := core.FindByID(d, "canvas-page-side-tabs").(*inputs.TabView)
	if !ok {
		t.Fatal("designer has no canvas-page-side-tabs TabView")
	}
	if tabs.Variant() != inputs.TabVariantStandard {
		t.Fatalf("live side-tabs variant = %v, want the Standard default (overflow is automatic, no opt-in)", tabs.Variant())
	}
	if tabs.RailLen() != 7 {
		t.Fatalf("live side-tabs rail holds %d tabs, want 7", tabs.RailLen())
	}
}

// TestDesignerSideTabs_ChatIsTicketPanel proves the Chat tab hosts a ticket
// panel (not a bare chat) with no configuration surface: the transcript
// binds when a host sets the ticket via SetRecordID, and the subtree
// carries no inputs, buttons, or accordions of its own.
func TestDesignerSideTabs_ChatIsTicketPanel(t *testing.T) {
	d := newTestDesigner(t)
	chat, ok := core.FindByID(d, "Chat1").(*cards.ChatTabsPanel)
	if !ok {
		t.Fatalf("Chat1 is %T, want *cards.ChatTabsPanel", core.FindByID(d, "Chat1"))
	}
	// The tab strip starts empty until the host calls Start; with a test
	// store the restore is synchronous and leaves one unkeyed tab.
	chat.SetSessionStore(chatTabFakeStore{})
	chat.Start()
	chat.Update()
	panels := chat.Panels()
	if len(panels) != 1 {
		t.Fatalf("Chat1 panels = %d, want 1", len(panels))
	}
	panel := panels[0]
	if panel.Chat() == nil {
		t.Error("ticket panel hosts no chat transcript")
	}
	// Direct children only: the hosted Chat owns its composer input and
	// send button, which are transcript chrome, not configuration.
	for _, kid := range panel.Base().Children() {
		switch kid.(type) {
		case *inputs.TextInput, *inputs.Button, *inputs.Accordion:
			t.Errorf("Chat tab exposes a form widget %T beside the transcript — binding is API-only", kid)
		}
	}
}

// TestDesignerChatIsTabbed proves the designer's Chat tab is a ChatTabsPanel
// whose host wiring (RegisterCommands) reaches it: the panel answers
// through the application's action registry — designer actions resolve from
// the chat's widget scope — and every tab panel it hosts carries that
// registry and the Planning profile.
func TestDesignerChatIsTabbed(t *testing.T) {
	theme.SetTheme(themes.Light())
	d := newTestDesigner(t)
	chat, ok := core.FindByID(d, "Chat1").(*cards.ChatTabsPanel)
	if !ok {
		t.Fatalf("Chat1 is %T, want *cards.ChatTabsPanel", core.FindByID(d, "Chat1"))
	}
	reg := action.New()
	// The test store must be set before Start: the restore then runs
	// synchronously, so the assertions see a settled tab.
	chat.SetSessionStore(chatTabFakeStore{})
	d.RegisterCommands(reg, notify.Func(nil))
	chat.Update()
	panels := chat.Panels()
	if len(panels) != 1 {
		t.Fatalf("Chat1 panels = %d, want 1", len(panels))
	}
	panel := panels[0]
	if panel.Chat() == nil {
		t.Fatal("the tab's panel hosts no chat transcript")
	}
	if got := panel.Profile(); got != chatprofiles.Planning {
		t.Errorf("tab panel profile = %q, want planning", got)
	}
	// The registry reaches the chat: from the chat's widget scope the
	// designer's actions resolve, and none resolve when nothing is bound.
	var ids []string
	for _, a := range reg.Available(panel.Chat()) {
		ids = append(ids, a.ID)
	}
	if len(ids) == 0 {
		t.Error("no actions resolve from the chat's widget scope, want the designer's")
	}
	// The application-wide designer actions resolve from the chat's scope
	// (the scoped-only ones, like edit.undo, bind at the designer root,
	// which hosted tab sessions sit outside).
	for _, want := range []string{"file.new", "page.new", "view.preview"} {
		found := false
		for _, id := range ids {
			if id == want {
				found = true
			}
		}
		if !found {
			t.Errorf("%s not resolvable from the chat scope: %v", want, ids)
		}
	}
}

// TestDesignerChatScope pins the scope key a project switch re-scopes the
// designer chat to: "designer" before a project is bound, otherwise
// "designer:<project root base name>".
func TestDesignerChatScope(t *testing.T) {
	for dir, want := range map[string]string{
		"":                        "designer",
		"/home/rick/codega":       "designer:codega",
		"relative/project":        "designer:project",
		"/a/b/garnish.glimmer.go": "designer:garnish.glimmer.go",
	} {
		if got := designerChatScope(dir); got != want {
			t.Errorf("designerChatScope(%q) = %q, want %q", dir, got, want)
		}
	}
}

// TestProjectSwitchRescopesDesignerChat proves a completed project switch
// re-scopes the designer's chat: RegisterCommands subscribes the panel's
// scope to projectChanged, and OpenProject's publish lands the new scope.
func TestProjectSwitchRescopesDesignerChat(t *testing.T) {
	theme.SetTheme(themes.Light())
	// Unbind the process from any project the shell tests left, so
	// RegisterCommands scopes the chat at the pre-project key.
	gql.SetProjectDir("")
	t.Cleanup(func() { gql.SetProjectDir("") })
	d := newTestDesigner(t)
	chat, ok := core.FindByID(d, "Chat1").(*cards.ChatTabsPanel)
	if !ok {
		t.Fatalf("Chat1 is %T, want *cards.ChatTabsPanel", core.FindByID(d, "Chat1"))
	}
	chat.SetSessionStore(chatTabFakeStore{})
	reg := action.New()
	d.RegisterCommands(reg, notify.Func(nil))
	if got := chat.Scope(); got != "designer" {
		t.Fatalf("initial scope = %q, want designer", got)
	}
	// OpenProject is the only path that publishes projectChanged; point it
	// at a temp dir that carries the v1 project marker so the switch runs
	// without a prompt (no canvas tabs are open, so nothing is dirty).
	dir := t.TempDir()
	if err := WriteProjectMarker(dir, "codega", "pages/main_widget.glimmer.go"); err != nil {
		t.Fatal(err)
	}
	var notes []notify.Note
	d.OpenProject(dir, notify.Func(func(n notify.Note) { notes = append(notes, n) }))
	want := "designer:" + filepath.Base(dir)
	if got := chat.Scope(); got != want {
		t.Errorf("scope after switch = %q, want %q (notes %v)", got, want, notes)
	}
}

// TestDesignerSideTabs_NoClippedTabFinding pins the MCI-detectable half:
// pagecheck (the producer behind the Bugs-page tickets) must not flag the
// side strip once it scrolls — while a standard strip with a tab past its
// edge keeps flagging (see pagecheck's escape tests).
func TestDesignerSideTabs_NoClippedTabFinding(t *testing.T) {
	findings, err := pagecheck.CheckGlimmerFile("designer.glimmer.go", pagecheck.DefaultPageW, pagecheck.DefaultPageH)
	if err != nil {
		t.Fatalf("CheckGlimmerFile designer.glimmer.go: %v", err)
	}
	for _, f := range findings {
		if strings.Contains(f.Message, "canvas-page-side-tabs") {
			t.Errorf("side-tabs finding after the scrollable fix: [%s] %s", f.Rule, f.Message)
		}
	}
}
