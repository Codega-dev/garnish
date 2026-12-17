package tickets

import (
	"testing"
)

func TestNormalizeKind(t *testing.T) {
	for _, tc := range []struct {
		name string
		row  map[string]any
		want string
	}{
		{"nil is bare anchor", nil, "ticket"},
		{"missing kind", map[string]any{"id": "x"}, "ticket"},
		{"empty kind", map[string]any{"kind": ""}, "ticket"},
		{"non-string kind", map[string]any{"kind": 7}, "ticket"},
		{"lowercases", map[string]any{"kind": "Bugs"}, "bugs"},
		{"trims", map[string]any{"kind": "  TemplateTickets "}, "templatetickets"},
	} {
		if got := NormalizeKind(tc.row); got != tc.want {
			t.Errorf("%s: NormalizeKind = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestKindLabel_HidesStorageSlugs(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"templatetickets", "Ticket"},
		{"  TemplateTickets ", "Ticket"},
		{"ticket", "Ticket"},
		{"", "Ticket"},
		{"bugs", "Bug"},
		{"BUGS", "Bug"},
		{"tasks", "Task"},
		{"devs", "Dev"},
		{"designs", "Design"},
		{"chats", "Chat"},
		{"requirements", "Requirement"},
		{"objectives", "Objective"},
		{"tests", "Test"},
		{"frobnix", "Frobnix"},
		{"labels", "Label"},
	} {
		if got := KindLabel(tc.in); got != tc.want {
			t.Errorf("KindLabel(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

// The conversations kind is the chat kind under its omni name: it reads as
// "Chat" and draws the same icon as chats, which stays.
func TestConversationsKindReadsAsChat(t *testing.T) {
	chats, ok := kindFaces["chats"]
	if !ok {
		t.Fatal("chats entry dropped")
	}
	conv, ok := kindFaces["conversations"]
	if !ok {
		t.Fatal("conversations entry missing")
	}
	if conv.Label != "Chat" || conv.Icon != chats.Icon {
		t.Errorf("conversations = %+v, want label Chat and the chats icon %q", conv, chats.Icon)
	}
	if got := KindLabel("conversations"); got != "Chat" {
		t.Errorf("KindLabel(conversations) = %q, want Chat", got)
	}
}

func TestLookup_FallsBackToBase(t *testing.T) {
	Register(Spec{Kind: "*", View: ""})
	Register(Spec{Kind: "bugs", View: "bugs"})

	if s, ok := Lookup("bugs"); !ok || s.Kind != "bugs" {
		t.Errorf(`Lookup("bugs") = (%v, %v), want exact match`, s, ok)
	}
	if s, ok := Lookup("BUGS"); !ok || s.Kind != "bugs" {
		t.Errorf(`Lookup("BUGS") = (%v, %v), want case-insensitive exact match`, s, ok)
	}
	if s, ok := Lookup("requirements"); ok || s.Kind != "*" {
		t.Errorf(`Lookup("requirements") = (%v, %v), want base fallback`, s, ok)
	}
	if s, ok := Lookup(""); ok || s.Kind != "*" {
		t.Errorf(`Lookup("") = (%v, %v), want base fallback`, s, ok)
	}
}

func TestNeedsFetch(t *testing.T) {
	base := Spec{Kind: "*", View: ""}
	bugs := Spec{Kind: "bugs", View: "bugs"}
	if NeedsFetch(base, "templatetickets") {
		t.Error("base spec must never fetch")
	}
	if !NeedsFetch(bugs, "bugs") {
		t.Error("bugs row must fetch its typed view")
	}
	if !NeedsFetch(bugs, "BUGS") {
		t.Error("kind match must be case-insensitive")
	}
	if NeedsFetch(bugs, "templatetickets") {
		t.Error("non-bugs row must push the anchor, never fetch the bugs view")
	}
}

// A kind's view file always overrides its compiled panel: the served
// descriptor wins over the compiled spec for the same kind.
// Descriptor-only kinds resolve to their doc.
func TestLookup_ServedFileOverridesCompiled(t *testing.T) {
	Register(Spec{Kind: "wintest", View: "wintest"})
	rejected := RegisterDescriptors([]KindDoc{
		{Kind: "wintest", View: "", Doc: loadTestDoc()},
		{Kind: "onlydesc", View: "", Doc: loadTestDoc()},
	})
	if len(rejected) != 0 {
		t.Fatalf("rejected = %v, want none", rejected)
	}
	if s, _ := Lookup("wintest"); s.Doc == nil {
		t.Error("compiled panel shadowed the served view file — the file must win")
	}
	s, ok := Lookup("onlydesc")
	if !ok || s.Doc == nil {
		t.Error("descriptor-only kind should resolve to its doc")
	}
}

func TestRegisteredKinds_CoversBothMaps(t *testing.T) {
	kinds := map[string]bool{}
	for _, k := range RegisteredKinds() {
		kinds[k] = true
	}
	for _, want := range []string{"*", "bugs", "wintest", "onlydesc"} {
		if !kinds[want] {
			t.Errorf("RegisteredKinds missing %q: %v", want, RegisteredKinds())
		}
	}
}

func TestWorkflowKindOptions_BugsFirstCleanRest(t *testing.T) {
	Register(Spec{Kind: "wintest", View: "wintest"})
	opts := WorkflowKindOptions()
	if len(opts) == 0 || opts[0] != "bugs" {
		t.Fatalf("options = %v, want bugs first", opts)
	}
	seen := map[string]bool{}
	for _, o := range opts {
		if o == "" || o == "*" {
			t.Errorf("options carries %q, want slugs only", o)
		}
		if seen[o] {
			t.Errorf("duplicate option %q in %v", o, opts)
		}
		seen[o] = true
	}
	for i := 2; i < len(opts); i++ {
		if opts[i-1] > opts[i] {
			t.Errorf("options tail unsorted: %v", opts)
			break
		}
	}
	if !seen["wintest"] {
		t.Errorf("options = %v, want registered kinds beyond bugs", opts)
	}
}
