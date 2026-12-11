package projectwidgets

import (
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/sourcetrip"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestRegisterAll_RegistersBuilders verifies every key in the generated
// Builders map ends up reachable via sourcetrip.Construct (the path the
// canvas drop pipeline now uses). The catalog Entry exists for palette
// enumeration; instantiation flows through sourcetrip.
func TestRegisterAll_RegistersBuilders(t *testing.T) {
	if len(Builders) == 0 {
		t.Skip("no project widgets in Builders; nothing to register")
	}
	reg := catalog.New()
	RegisterAll(reg)
	for name := range Builders {
		entry := reg.Get(name)
		if entry == nil {
			t.Errorf("RegisterAll did not register %q in the catalog", name)
			continue
		}
		w := sourcetrip.Construct(name, name+"_id", nil)
		if w == nil {
			t.Errorf("%s: sourcetrip.Construct returned nil", name)
		}
	}
}

// TestRegisterAll_DoesNotShadowBuiltins ensures a project widget whose
// Name collides with a glimmer-side built-in (e.g. "Button") is skipped
// rather than overwriting the registry. Otherwise the canvas would lose
// the ability to drop the original widget after a name collision.
func TestRegisterAll_DoesNotShadowBuiltins(t *testing.T) {
	reg := catalog.New()
	originalButton := reg.Get("Button")
	if originalButton == nil {
		t.Fatal("expected Button to be a built-in")
	}
	originalConstructor := originalButton.Constructor

	saved, hadSaved := Builders["Button"]
	Builders["Button"] = func() core.Widget { return inputs.NewLabel("fake", "fake") }
	defer func() {
		if hadSaved {
			Builders["Button"] = saved
		} else {
			delete(Builders, "Button")
		}
	}()

	RegisterAll(reg)
	// Semantic check: Button still resolves to the glimmer-shipped entry
	// (Constructor "NewButton"), not the project-widget fake we tried to
	// register. Pointer identity is not preserved because Registry.Get
	// allocates a fresh Entry on each glimmer fallthrough lookup.
	after := reg.Get("Button")
	if after == nil || after.Constructor != originalConstructor {
		t.Errorf("RegisterAll shadowed the built-in Button: Constructor=%q want %q", after.Constructor, originalConstructor)
	}
}

// TestRegisterAll_EmitUsesNewConstructor confirms the round-trip surface:
// sourcetrip.Emit for a project widget produces a `<qualifier>.New<Name>()`
// call (qualifier from the generator: widgets/, cards/, or pages/) so
// gowrite emits source goread can re-parse on next load.
func TestRegisterAll_EmitUsesNewConstructor(t *testing.T) {
	if len(Builders) == 0 {
		t.Skip("no project widgets in Builders")
	}
	reg := catalog.New()
	RegisterAll(reg)
	for name := range Builders {
		if reg.Get(name) == nil {
			continue
		}
		lines, _, _ := sourcetrip.Emit(name, "v_"+name, "anId", nil)
		if len(lines) == 0 {
			t.Errorf("%s: sourcetrip.Emit returned no lines", name)
			continue
		}
		want := builderQualifier(name) + ".New" + name + "()"
		if !containsAny(lines, want) {
			t.Errorf("%s: Emit did not include %q; got %v", name, want, lines)
		}
	}
}

func containsAny(lines []string, needle string) bool {
	for _, line := range lines {
		if strings.Contains(line, needle) {
			return true
		}
	}
	return false
}

// TestRegisterAll_TicketChatPanel proves the ticket-thread panel resolves
// end to end: catalog entry (palette + inspector enumeration), sourcetrip
// construction (canvas materialization), and emission of the id-taking
// constructor call goread re-parses on next load. Every designer path
// addresses sourcetrip by the entry's ConstructKey.
func TestRegisterAll_TicketChatPanel(t *testing.T) {
	reg := catalog.New()
	RegisterAll(reg)

	entry := reg.Get("TicketChatPanel")
	if entry == nil {
		t.Fatal("RegisterAll did not register TicketChatPanel in the catalog")
	}
	if entry.Constructor != "NewTicketChatPanel" {
		t.Errorf("Constructor = %q, want NewTicketChatPanel", entry.Constructor)
	}

	w := sourcetrip.Construct(entry.ConstructKey(), "tcp_id", nil)
	if w == nil {
		t.Fatal("sourcetrip.Construct(TicketChatPanel) returned nil")
	}

	lines, _, _ := sourcetrip.Emit(entry.ConstructKey(), "v_tcp", "tcp_id", nil)
	if !containsAny(lines, `cards.NewTicketChatPanel("tcp_id")`) {
		t.Errorf("Emit did not include the id-taking constructor; got %v", lines)
	}
}

// TestRegisterAll_TicketChatPanelVariantRoundTrips proves the panel stays
// on sourcetrip's catalog path: it resolves to the entry cards registers,
// is no project widget, and a selected variant reaches both the built
// widget and the emitted source as a catalog.ApplyVariant line after the
// id-taking constructor.
func TestRegisterAll_TicketChatPanelVariantRoundTrips(t *testing.T) {
	reg := catalog.New()
	RegisterAll(reg)
	entry := reg.Get("TicketChatPanel")
	if entry == nil || entry.Qualifier != "cards" || entry.ConstructKey() != "*cards.TicketChatPanel" {
		t.Fatalf("entry = %+v, want the cards-registered entry", entry)
	}
	if sourcetrip.IsProjectWidget(entry.ConstructKey()) {
		t.Fatal("TicketChatPanel is a sourcetrip project widget: an applied variant would be lost on save")
	}

	props := map[string]interface{}{"VariantName": "Planning"}
	w, ok := sourcetrip.Construct(entry.ConstructKey(), "tcp_id", props).(*cards.TicketChatPanel)
	if !ok {
		t.Fatal("Construct did not build a *cards.TicketChatPanel")
	}
	defer w.Close()
	if got := w.Profile(); got != "planning" {
		t.Errorf("built profile = %q, want planning", got)
	}

	lines, _, _ := sourcetrip.EmitInPackage(entry.ConstructKey(), "v_tcp", "tcp_id", "pages", props)
	want := []string{`v_tcp := cards.NewTicketChatPanel("tcp_id")`, `catalog.ApplyVariant(v_tcp, "TicketChatPanel", "Planning")`}
	if len(lines) != len(want) || lines[0] != want[0] || lines[1] != want[1] {
		t.Errorf("Emit = %q, want %q", lines, want)
	}
	if lines, _, _ := sourcetrip.EmitInPackage(entry.ConstructKey(), "v_tcp", "tcp_id", "cards", props); len(lines) == 0 || lines[0] != `v_tcp := NewTicketChatPanel("tcp_id")` {
		t.Errorf("Emit in package cards = %q, want the unqualified constructor", lines)
	}
}

// TestRegisterAll_ChatTabsPanel proves the tabbed chat host resolves end
// to end: catalog entry (palette + inspector enumeration), sourcetrip
// construction (canvas materialization), and emission of the id-taking
// constructor call goread re-parses on next load. Every designer path
// addresses sourcetrip by the entry's ConstructKey.
func TestRegisterAll_ChatTabsPanel(t *testing.T) {
	reg := catalog.New()
	RegisterAll(reg)

	entry := reg.Get("ChatTabsPanel")
	if entry == nil {
		t.Fatal("RegisterAll did not register ChatTabsPanel in the catalog")
	}
	if entry.Constructor != "NewChatTabsPanel" {
		t.Errorf("Constructor = %q, want NewChatTabsPanel", entry.Constructor)
	}

	w := sourcetrip.Construct(entry.ConstructKey(), "ctp_id", nil)
	if w == nil {
		t.Fatal("sourcetrip.Construct(ChatTabsPanel) returned nil")
	}

	lines, _, _ := sourcetrip.Emit(entry.ConstructKey(), "v_ctp", "ctp_id", nil)
	if !containsAny(lines, `cards.NewChatTabsPanel("ctp_id")`) {
		t.Errorf("Emit did not include the id-taking constructor; got %v", lines)
	}
}

// TestRegisterAll_ChatTabsPanelVariantRoundTrips proves the panel stays on
// sourcetrip's catalog path: it resolves to the entry cards registers, is
// no project widget, and a selected variant reaches both the built widget
// and the emitted source as a catalog.ApplyVariant line after the
// id-taking constructor.
func TestRegisterAll_ChatTabsPanelVariantRoundTrips(t *testing.T) {
	reg := catalog.New()
	RegisterAll(reg)
	entry := reg.Get("ChatTabsPanel")
	if entry == nil || entry.Qualifier != "cards" || entry.ConstructKey() != "*cards.ChatTabsPanel" {
		t.Fatalf("entry = %+v, want the cards-registered entry", entry)
	}
	if sourcetrip.IsProjectWidget(entry.ConstructKey()) {
		t.Fatal("ChatTabsPanel is a sourcetrip project widget: an applied variant would be lost on save")
	}

	props := map[string]interface{}{"VariantName": "Planning"}
	w, ok := sourcetrip.Construct(entry.ConstructKey(), "ctp_id", props).(*cards.ChatTabsPanel)
	if !ok {
		t.Fatal("Construct did not build a *cards.ChatTabsPanel")
	}
	if got := w.Profile(); got != "planning" {
		t.Errorf("built profile = %q, want planning", got)
	}

	lines, _, _ := sourcetrip.EmitInPackage(entry.ConstructKey(), "v_ctp", "ctp_id", "pages", props)
	want := []string{`v_ctp := cards.NewChatTabsPanel("ctp_id")`, `catalog.ApplyVariant(v_ctp, "ChatTabsPanel", "Planning")`}
	if len(lines) != len(want) || lines[0] != want[0] || lines[1] != want[1] {
		t.Errorf("Emit = %q, want %q", lines, want)
	}
	if lines, _, _ := sourcetrip.EmitInPackage(entry.ConstructKey(), "v_ctp", "ctp_id", "cards", props); len(lines) == 0 || lines[0] != `v_ctp := NewChatTabsPanel("ctp_id")` {
		t.Errorf("Emit in package cards = %q, want the unqualified constructor", lines)
	}
}
