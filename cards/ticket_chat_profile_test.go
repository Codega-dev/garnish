package cards

import (
	"context"
	"fmt"
	"net/http/httptest"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"

	"example.com/garnish/app/chatloop"
	"example.com/garnish/app/chatprofiles"
	"github.com/ricochet2200/glimmer/action"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
)

// profileReply answers chat.models with a reply the test changes between
// messages: two models (so the Model dropdown would show) and the seats
// the plugin lists. It counts every call.
type profileReply struct {
	mu    sync.Mutex
	tiers []string
	calls int
}

func (r *profileReply) fn(context.Context) (chatloop.ModelList, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls++
	return chatloop.ModelList{
		Default: "m1",
		Items:   []chatloop.ModelOption{{ID: "m1", Label: "m1"}, {ID: "m2", Label: "m2"}},
		Tiers:   append([]string(nil), r.tiers...),
	}, nil
}

func (r *profileReply) setTiers(tiers ...string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.tiers = tiers
}

func (r *profileReply) callCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.calls
}

// profileFakeModel records every turn request and answers each with one
// clean assistant row: no tool runs and no approval is asked.
type profileFakeModel struct {
	mu    sync.Mutex
	store *sessionFakeStore
	reqs  []chatloop.TurnRequest
}

func (m *profileFakeModel) Models(context.Context) (chatloop.ModelList, error) {
	return chatloop.ModelList{}, nil
}

func (m *profileFakeModel) StartTurn(_ context.Context, req chatloop.TurnRequest) (string, error) {
	m.mu.Lock()
	m.reqs = append(m.reqs, req)
	n := len(m.reqs)
	m.mu.Unlock()
	m.store.mu.Lock()
	defer m.store.mu.Unlock()
	m.store.seq++
	id := fmt.Sprintf("row-%d", m.store.seq)
	m.store.rows[id] = chatloop.Row{ID: id, SessionID: req.SessionID, Seq: m.store.seq, Role: "assistant", Status: "done", Content: fmt.Sprintf("answer %d", n)}
	return id, nil
}

func (m *profileFakeModel) StopTurn(context.Context, string, string) error { return nil }

func (m *profileFakeModel) requests() []chatloop.TurnRequest {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]chatloop.TurnRequest(nil), m.reqs...)
}

// profileOmni is the fake omni /mcp: tools the profiles keep and tools
// they drop.
func profileOmni() *builtinFakeTools {
	var tools []chatloop.Tool
	for _, n := range []string{"search_find", "query", "mutate", "schema_apply", "mci_code_read", "mci_program_file", "mci_design_file_ticket", "mci_go_test"} {
		tools = append(tools, chatloop.Tool{Name: n, Description: n})
	}
	return &builtinFakeTools{tools: tools}
}

// profileRig is a panel whose built-in loop is built by the panel itself,
// from the profile in force, over fake transport: nothing reaches a
// server.
type profileRig struct {
	p     *TicketChatPanel
	model *profileFakeModel
	store *sessionFakeStore
	reply *profileReply
}

// newProfileRig builds an unbound panel with the given profile, mci
// present or not, and the action registry when reg is non-nil, then
// applies one chat.models reply listing tiers, as the person's first key
// would.
func newProfileRig(t *testing.T, id, profile string, present bool, reg *action.Registry, tiers ...string) *profileRig {
	t.Helper()
	store := newSessionFakeStore(nil)
	model := &profileFakeModel{store: store}
	omni := profileOmni()
	reply := &profileReply{tiers: tiers}
	p := NewTicketChatPanel(id)
	t.Cleanup(p.Close)
	p.presenceOverride = &present
	p.listModelsFn = reply.fn
	p.builtinTransport = func() (chatloop.Store, chatloop.Model, chatloop.ToolSource) { return store, model, omni }
	if reg != nil {
		p.SetActionRegistry(reg)
	}
	if profile != "" {
		p.SetProfile(profile)
	}
	p.SetEndpointURL(panelGQL(t).URL)
	p.refreshPresenceAsync()
	p.refreshBuiltinModelsAsync()
	p.Update()
	return &profileRig{p: p, model: model, store: store, reply: reply}
}

// send drives one message through the composer and waits for the n-th
// turn's answer to land.
func (r *profileRig) send(t *testing.T, text string, n int) chatloop.TurnRequest {
	t.Helper()
	composerSend(t, r.p, text)
	waitBuiltin(t, r.p, func() bool {
		return transcriptHas(r.p, inputs.ChatRoleAssistant, fmt.Sprintf("answer %d", n)) && !r.p.Chat().Busy()
	})
	reqs := r.model.requests()
	if len(reqs) != n {
		t.Fatalf("model saw %d turns, want %d", len(reqs), n)
	}
	return reqs[n-1]
}

// loop is the loop the gate built for the last message.
func (r *profileRig) loop(t *testing.T) *chatloop.Loop {
	t.Helper()
	g, ok := r.p.builtinSvc.(*builtinGate)
	if !ok {
		t.Fatalf("built-in service = %T, want *builtinGate", r.p.builtinSvc)
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	loop, ok := g.loop.(*chatloop.Loop)
	if !ok {
		t.Fatalf("gate loop = %T, want *chatloop.Loop", g.loop)
	}
	return loop
}

func toolNames(req chatloop.TurnRequest) map[string]bool {
	out := map[string]bool{}
	for _, d := range req.Tools {
		out[d.Name] = true
	}
	return out
}

func sortedNames(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for n := range set {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// assistantTools is what the assistant offers over profileOmni with the
// test registry: every omni tool plus every action.
var assistantTools = []string{"file_save", "mci_code_read", "mci_design_file_ticket", "mci_go_test", "mci_program_file", "mutate", "ping", "query", "schema_apply", "search_find"}

// No profile, or the assistant named, is today's panel whatever the
// plugin lists: the loop sends no tier and the model from the dropdown,
// the package prompt and step limit and every omni tool plus the actions;
// both dropdowns show; the placeholder asks about the project.
func TestTicketChatPanel_AssistantProfileIsToday(t *testing.T) {
	withTheme(t)
	for _, profile := range []string{"", chatprofiles.Assistant, "no-such-profile"} {
		t.Run("profile="+profile, func(t *testing.T) {
			r := newProfileRig(t, "tcp-prof-asst", profile, true, builtinActionRegistry(t), "strong")
			if got := r.p.Profile(); got != chatprofiles.Assistant {
				t.Fatalf("Profile() = %q, want assistant", got)
			}
			if modelCombo(t, r.p) == nil || backendCombo(t, r.p) == nil {
				t.Fatal("assistant hides the Model or Backend dropdown")
			}
			if got := r.p.Chat().Placeholder(); got != "Ask about the project…" {
				t.Fatalf("placeholder = %q", got)
			}
			r.p.Chat().SetDropdownValue(modelOptionID, "m2")
			req := r.send(t, "hello", 1)
			if req.Tier != "" || req.Model != "m2" {
				t.Fatalf("turn tier=%q model=%q, want no tier and the dropdown's m2", req.Tier, req.Model)
			}
			if req.System != chatloop.SystemPrompt {
				t.Fatalf("turn system = %q, want the package prompt", req.System)
			}
			if got := sortedNames(toolNames(req)); !reflect.DeepEqual(got, assistantTools) {
				t.Fatalf("turn tools = %v, want %v", got, assistantTools)
			}
			loop := r.loop(t)
			if loop.Tier != "" || loop.System != "" || loop.MaxSteps != 0 {
				t.Fatalf("loop tier=%q system=%q steps=%d, want today's loop", loop.Tier, loop.System, loop.MaxSteps)
			}
			r.p.setBackend(backendHarness)
			if r.p.currentBackend() != backendHarness {
				t.Fatal("assistant could not switch to the harness")
			}
		})
	}
}

// planning in force — the reply lists strong — runs the strong seat with
// no model, the planning prompt, forty steps and the planning tools plus
// the actions; it shows no dropdown even with two models and mci present,
// cannot be switched to the harness, and says it plans.
func TestTicketChatPanel_PlanningInForce(t *testing.T) {
	withTheme(t)
	r := newProfileRig(t, "tcp-prof-plan", chatprofiles.Planning, true, builtinActionRegistry(t), "strong")
	planning, _ := chatprofiles.Get(chatprofiles.Planning)

	if cb := modelCombo(t, r.p); cb != nil {
		t.Errorf("Model dropdown under planning: %v", cb.Options())
	}
	if cb := backendCombo(t, r.p); cb != nil {
		t.Errorf("Backend dropdown under planning: %v", cb.Options())
	}
	if got := r.p.Chat().Placeholder(); got != "Describe an Epic…" {
		t.Errorf("placeholder = %q, want Describe an Epic…", got)
	}
	r.p.setBackend(backendHarness)
	r.p.Update()
	if r.p.backendSel == backendHarness || r.p.currentBackend() != backendBuiltin || r.p.Chat().Service() == nil {
		t.Fatalf("setBackend(harness) changed planning: sel=%q current=%q", r.p.backendSel, r.p.currentBackend())
	}
	// Whatever backendSel holds, a tier profile runs built in.
	r.p.backendSel = backendHarness
	if r.p.currentBackend() != backendBuiltin {
		t.Fatal("planning reports the harness backend")
	}
	r.p.backendSel = ""

	req := r.send(t, "plan it", 1)
	if req.Tier != "strong" || req.Model != "" {
		t.Fatalf("turn tier=%q model=%q, want strong and no model", req.Tier, req.Model)
	}
	if req.System != planning.System {
		t.Fatalf("turn system = %.60q…, want the planning text", req.System)
	}
	tools := toolNames(req)
	for _, keep := range []string{"ping", "file_save", "mci_program_file", "mci_code_read", "search_find", "query"} {
		if !tools[keep] {
			t.Errorf("planning turn lacks %s; tools = %v", keep, sortedNames(tools))
		}
	}
	for _, drop := range []string{"mutate", "schema_apply", "mci_go_test", "mci_design_file_ticket"} {
		if tools[drop] {
			t.Errorf("planning turn offers %s", drop)
		}
	}
	if loop := r.loop(t); loop.MaxSteps != 40 {
		t.Errorf("loop steps = %d, want planning's 40", loop.MaxSteps)
	}
	if cb := modelCombo(t, r.p); cb != nil {
		t.Errorf("Model dropdown came back after the turn: %v", cb.Options())
	}
}

// planning with a reply that lists no tier is the assistant: no tier, the
// assistant's tools, both dropdowns, the ordinary placeholder.
func TestTicketChatPanel_PlanningWithoutTierIsAssistant(t *testing.T) {
	withTheme(t)
	r := newProfileRig(t, "tcp-prof-notier", chatprofiles.Planning, true, builtinActionRegistry(t))
	if got := r.p.Profile(); got != chatprofiles.Planning {
		t.Fatalf("Profile() = %q, want planning recorded", got)
	}
	if modelCombo(t, r.p) == nil || backendCombo(t, r.p) == nil {
		t.Fatal("planning without a strong tier hides a dropdown")
	}
	if got := r.p.Chat().Placeholder(); got != "Ask about the project…" {
		t.Fatalf("placeholder = %q, want the ordinary one", got)
	}
	req := r.send(t, "hello", 1)
	if req.Tier != "" || req.Model != "m1" {
		t.Fatalf("turn tier=%q model=%q, want no tier and the default model", req.Tier, req.Model)
	}
	if req.System != chatloop.SystemPrompt {
		t.Fatal("turn system is not the package prompt")
	}
	if got := sortedNames(toolNames(req)); !reflect.DeepEqual(got, assistantTools) {
		t.Fatalf("turn tools = %v, want the assistant's %v", got, assistantTools)
	}
}

// Before any chat.models reply a tier profile is the assistant too.
func TestTicketChatPanel_TierProfileBeforeAnyReply(t *testing.T) {
	withTheme(t)
	present := true
	p := NewTicketChatPanel("tcp-prof-noreply")
	t.Cleanup(p.Close)
	p.presenceOverride = &present
	p.SetProfile(chatprofiles.Planning)
	p.refreshPresenceAsync()
	p.Update()
	if got := p.effectiveProfile().Name; got != chatprofiles.Assistant {
		t.Fatalf("profile in force = %q before any reply, want assistant", got)
	}
	if backendCombo(t, p) == nil {
		t.Fatal("no Backend dropdown before any reply")
	}
	if got := p.Chat().Placeholder(); got != "Ask about the project…" {
		t.Fatalf("placeholder = %q", got)
	}
}

// The tier appearing between two messages runs the second under the
// profile, and disappearing runs the third as the assistant — all three
// in the one conversation ticket the first message created.
func TestTicketChatPanel_TierChangesMidSession(t *testing.T) {
	withTheme(t)
	r := newProfileRig(t, "tcp-prof-mid", chatprofiles.Planning, false, builtinActionRegistry(t))

	first := r.send(t, "first", 1)
	if first.Tier != "" {
		t.Fatalf("first turn tier = %q, want none", first.Tier)
	}

	r.reply.setTiers("strong")
	second := r.send(t, "second", 2)
	if second.Tier != "strong" || second.Model != "" || toolNames(second)["mutate"] {
		t.Fatalf("second turn tier=%q model=%q tools=%v, want planning", second.Tier, second.Model, sortedNames(toolNames(second)))
	}
	if got := r.p.Chat().Placeholder(); got != "Describe an Epic…" {
		t.Errorf("placeholder after the tier appeared = %q", got)
	}
	if modelCombo(t, r.p) != nil {
		t.Error("Model dropdown still shown after the tier appeared")
	}

	r.reply.setTiers()
	third := r.send(t, "third", 3)
	if third.Tier != "" || !toolNames(third)["mutate"] {
		t.Fatalf("third turn tier=%q, want the assistant again", third.Tier)
	}
	if modelCombo(t, r.p) == nil {
		t.Error("no Model dropdown after the tier disappeared")
	}

	for i, req := range []chatloop.TurnRequest{first, second, third} {
		if req.SessionID != "sess-new" {
			t.Errorf("turn %d session = %q, want sess-new", i+1, req.SessionID)
		}
	}
	r.store.mu.Lock()
	created := len(r.store.created)
	r.store.mu.Unlock()
	if created != 1 {
		t.Fatalf("created %d sessions, want the one the first message opened", created)
	}
	if n := len(r.p.Chat().Messages()); n < 6 {
		t.Fatalf("transcript has %d messages, want all three exchanges kept", n)
	}
}

// design-intake in force runs the strong seat with its own prompt and
// twenty steps, offers mutate and no action even with a registry, and
// says it takes a design.
func TestTicketChatPanel_DesignIntakeInForce(t *testing.T) {
	withTheme(t)
	r := newProfileRig(t, "tcp-prof-intake", chatprofiles.DesignIntake, true, builtinActionRegistry(t), "strong")
	intake, _ := chatprofiles.Get(chatprofiles.DesignIntake)
	if got := r.p.Chat().Placeholder(); got != "Describe a new design…" {
		t.Errorf("placeholder = %q, want Describe a new design…", got)
	}
	if modelCombo(t, r.p) != nil || backendCombo(t, r.p) != nil {
		t.Error("design-intake shows a dropdown")
	}
	req := r.send(t, "a stat tile", 1)
	if req.Tier != "strong" || req.Model != "" || req.System != intake.System {
		t.Fatalf("turn tier=%q model=%q, want strong, no model and the design-intake text", req.Tier, req.Model)
	}
	tools := toolNames(req)
	if !tools["mutate"] || !tools["mci_design_file_ticket"] {
		t.Errorf("design-intake tools = %v, want mutate and Designs filing", sortedNames(tools))
	}
	for _, drop := range []string{"ping", "file_save", "mci_program_file", "schema_apply"} {
		if tools[drop] {
			t.Errorf("design-intake offers %s", drop)
		}
	}
	if loop := r.loop(t); loop.MaxSteps != 20 {
		t.Errorf("loop steps = %d, want design-intake's 20", loop.MaxSteps)
	}
}

// The wiki profile has no tier, so it is always in force, and its
// composer asks about the wiki.
func TestTicketChatPanel_WikiPlaceholder(t *testing.T) {
	withTheme(t)
	r := newProfileRig(t, "tcp-prof-wiki", "", true, nil)
	r.p.SetProfile("wiki")
	r.p.Update()
	if got := r.p.effectiveProfile().Name; got != chatprofiles.Wiki {
		t.Fatalf("effective profile = %q, want wiki", got)
	}
	if got := r.p.Chat().Placeholder(); got != "Ask the wiki…" {
		t.Fatalf("placeholder = %q, want Ask the wiki…", got)
	}
}

// A bound ticket ignores the profile: sends post a comment, the built-in
// loop never runs, no dropdown shows and the placeholder is the thread's.
func TestTicketChatPanel_ThreadModeIgnoresProfile(t *testing.T) {
	withTheme(t)
	postWait := make(chan struct{})
	close(postWait)
	thread := &liveThread{comments: []string{`{"id":"c-1","body":"first"}`}, postWait: postWait}
	srv := httptest.NewServer(thread.handler(t))
	t.Cleanup(srv.Close)

	r := newProfileRig(t, "tcp-prof-thread", chatprofiles.Planning, true, nil, "strong")
	if r.p.effectiveProfile().Name != chatprofiles.Planning {
		t.Fatal("planning not in force before the bind")
	}
	r.p.SetEndpointURL(srv.URL)
	r.p.SetRecordID("t-1")
	waitBuiltin(t, r.p, func() bool { return len(r.p.Chat().Messages()) >= 2 })
	if r.p.Chat().Service() != nil {
		t.Fatal("thread mode keeps the built-in service")
	}
	if got := r.p.Chat().Placeholder(); got != "Ask about this ticket." {
		t.Fatalf("thread placeholder = %q", got)
	}
	composerSend(t, r.p, "hello thread")
	waitBuiltin(t, r.p, func() bool {
		thread.mu.Lock()
		defer thread.mu.Unlock()
		return thread.posts == 1
	})
	if n := len(r.model.requests()); n != 0 {
		t.Fatalf("built-in loop ran %d turns in thread mode, want none", n)
	}
	if modelCombo(t, r.p) != nil || backendCombo(t, r.p) != nil {
		t.Fatal("thread mode shows a dropdown")
	}
	r.p.SetProfile(chatprofiles.DesignIntake)
	if got := r.p.Chat().Placeholder(); got != "Ask about this ticket." {
		t.Fatalf("SetProfile changed the thread placeholder to %q", got)
	}
}

// Building the panel and setting its profile — by call or by variant —
// phones no chat.models.
func TestTicketChatPanel_SetProfileMakesNoCall(t *testing.T) {
	withTheme(t)
	reply := &profileReply{tiers: []string{"strong"}}
	absent := false
	p := NewTicketChatPanel("tcp-prof-quiet")
	t.Cleanup(p.Close)
	p.presenceOverride = &absent
	p.listModelsFn = reply.fn
	p.SetEndpointURL(panelGQL(t).URL)
	p.SetProfile(chatprofiles.Planning)
	if err := catalog.ApplyVariant(p, "TicketChatPanel", "DesignIntake"); err != nil {
		t.Fatal(err)
	}
	// No signal exists: the assertion is that no goroutine ever calls
	// chat.models while building the panel.
	settle(t, p.Update)
	if n := reply.callCount(); n != 0 {
		t.Fatalf("chat.models called %d times building the panel and setting its profile, want none", n)
	}
	if got := p.Profile(); got != chatprofiles.DesignIntake {
		t.Fatalf("Profile() = %q, want design-intake", got)
	}
}

// TicketChatPanel is in glimmer's catalog with one enum Feature, Profile,
// over chatprofiles.All(), and one variant per profile; applying a
// variant sets the profile.
func TestTicketChatPanel_CatalogProfileFeature(t *testing.T) {
	w, ok := catalog.Get("TicketChatPanel")
	if !ok {
		t.Fatal("TicketChatPanel not in glimmer's catalog")
	}
	if w.Category != "" || w.Constructor != "NewTicketChatPanel" || w.Qualifier != "cards" || w.ImportPath != "example.com/garnish/cards" {
		t.Fatalf("entry = category %q constructor %q qualifier %q import %q", w.Category, w.Constructor, w.Qualifier, w.ImportPath)
	}
	if len(w.Fields) != 0 || len(w.Style) != 0 || len(w.Features) != 1 {
		t.Fatalf("entry has %d fields, %d features, %d style; want one feature", len(w.Fields), len(w.Features), len(w.Style))
	}
	f := w.Features[0]
	if f.Name != "Profile" || f.Type != catalog.FieldEnum || f.Default != chatprofiles.Assistant {
		t.Fatalf("feature = %s type %v default %v", f.Name, f.Type, f.Default)
	}
	var got, want []string
	for _, o := range f.Options {
		got = append(got, fmt.Sprintf("%v=%s", o.Value, o.Label))
	}
	for _, prof := range chatprofiles.All() {
		want = append(want, prof.Name+"="+prof.Label)
	}
	if len(got) != 4 || !reflect.DeepEqual(got, want) {
		t.Fatalf("options = %v, want %v", got, want)
	}

	if names := catalog.Variants("TicketChatPanel"); strings.Join(names, ",") != "Assistant,DesignIntake,Planning,Wiki" {
		t.Fatalf("variants = %v", names)
	}
	for name, profile := range map[string]string{
		"Assistant":    chatprofiles.Assistant,
		"Planning":     chatprofiles.Planning,
		"DesignIntake": chatprofiles.DesignIntake,
		"Wiki":         chatprofiles.Wiki,
	} {
		v, ok := catalog.LookupVariant("TicketChatPanel", name)
		if !ok || v.Summary == "" || len(v.FieldOverrides) != 1 || v.FieldOverrides[0] != (catalog.FieldOverride{Field: "Profile", Value: profile}) {
			t.Errorf("variant %s = %+v, want one Profile=%s override and a summary", name, v, profile)
		}
		p := NewTicketChatPanel("tcp-prof-variant-" + name)
		if err := catalog.ApplyVariant(p, "TicketChatPanel", name); err != nil {
			t.Fatalf("ApplyVariant %s: %v", name, err)
		}
		if p.Profile() != profile || f.Get(p) != profile {
			t.Errorf("after %s: Profile() = %q, feature reads %v, want %s", name, p.Profile(), f.Get(p), profile)
		}
		p.Close()
	}
}
