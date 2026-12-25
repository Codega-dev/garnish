package pages

import (
	"bytes"
	"os"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/chatprofiles"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/models/gowrite"
	"example.com/garnish/app/projectwidgets"
	"example.com/garnish/app/sourcetrip"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// The designer's Chat tab is a planning chat: designer.glimmer.go applies
// the Planning variant to Chat1.
func TestDesigner_ChatTabIsPlanning(t *testing.T) {
	theme.SetTheme(themes.Light())
	d := unmountAtEnd(t, NewDesigner())
	chat, ok := core.FindByID(d, "Chat1").(*cards.ChatTabsPanel)
	if !ok {
		t.Fatalf("Chat1 = %T, want *cards.ChatTabsPanel", core.FindByID(d, "Chat1"))
	}
	if got := chat.Profile(); got != chatprofiles.Planning {
		t.Fatalf("Chat1 profile = %q, want planning", got)
	}
	// With no open session yet the tab strip holds one unkeyed chat; the
	// tab's own panel carries the transcript and its placeholder.
	chat.SetSessionStore(chatTabFakeStore{})
	chat.Start()
	chat.Update()
	panels := chat.Panels()
	if len(panels) != 1 {
		t.Fatalf("Chat1 panels = %d, want 1", len(panels))
	}
	if got := panels[0].Chat().Placeholder(); got != "Ask about the project…" {
		t.Fatalf("Chat1 placeholder before any reply = %q", got)
	}
}

// The two page files the profiles live in read and re-emit byte for
// byte: the designer writes the variant back as the catalog.ApplyVariant
// line the file carries, after the id-taking constructor. The DesignIntake
// chat now lives in the Designer's New design tab, not a Designs page.
func TestChatProfilePages_RoundTrip(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	for _, tc := range []struct{ path, want string }{
		{"designer.glimmer.go", `catalog.ApplyVariant(Chat1, "ChatTabsPanel", "Planning")`},
		{"designer.glimmer.go", `catalog.ApplyVariant(designs_chat, "ChatTabsPanel", "DesignIntake")`},
		{"wiki.glimmer.go", `catalog.ApplyVariant(wiki_chat, "ChatTabsPanel", "Wiki")`},
	} {
		path, want := tc.path, tc.want
		onDisk, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(onDisk, []byte(want)) {
			t.Fatalf("%s does not carry %s", path, want)
		}
		doc, err := goread.Parse(path, reg)
		if err != nil {
			t.Fatalf("%s: goread: %v", path, err)
		}
		out, err := gowrite.Build(path, doc, reg, gowrite.PackageNameFor(path))
		if err != nil {
			t.Fatalf("%s: gowrite: %v", path, err)
		}
		if !bytes.Equal(onDisk, out) {
			t.Fatalf("%s does not re-emit unchanged:\n%s", path, out)
		}
	}
}

// A dropped panel builds through the catalog path, so the inspector's
// variant pick reaches the live widget and the emitted source.
func TestTicketChatPanel_VariantThroughSourcetrip(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	entry := reg.Get("TicketChatPanel")
	if entry == nil {
		t.Fatal("no TicketChatPanel entry")
	}
	props := map[string]interface{}{"VariantName": "DesignIntake"}
	w, ok := sourcetrip.Construct(entry.ConstructKey(), "chat", props).(*cards.TicketChatPanel)
	if !ok {
		t.Fatalf("Construct = %T, want *cards.TicketChatPanel", w)
	}
	t.Cleanup(w.Close)
	if got := w.Profile(); got != chatprofiles.DesignIntake {
		t.Fatalf("constructed profile = %q, want design-intake", got)
	}
	lines, _, _ := sourcetrip.EmitInPackage(entry.ConstructKey(), "chat", "chat", "pages", props)
	want := []string{`chat := cards.NewTicketChatPanel("chat")`, `catalog.ApplyVariant(chat, "TicketChatPanel", "DesignIntake")`}
	if len(lines) != 2 || lines[0] != want[0] || lines[1] != want[1] {
		t.Fatalf("emitted %q, want %q", lines, want)
	}
}
