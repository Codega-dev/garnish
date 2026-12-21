package templateseeds

import (
	"context"
	"strings"
	"testing"

	"example.com/garnish/app/notify"
	"github.com/ricochet2200/glimmer/action"
)

type cmdHarness struct {
	reg      *action.Registry
	dir      string
	selected string
	newSlugs []string
	statuses []string
	opened   []string
	created  []createdTicket
	creErr   map[string]error
}

type createdTicket struct {
	key      string
	parentID string
	assignee string
	newID    string
}

func newHarness(dir string) *cmdHarness {
	h := &cmdHarness{dir: dir, reg: action.New(), creErr: map[string]error{}}
	RegisterCommands(h.reg, Deps{
		ProjectDir:       func() string { return h.dir },
		SelectedTemplate: func() string { return h.selected },
		NewSlug: func() (string, bool) {
			if len(h.newSlugs) == 0 {
				return "", false
			}
			slug := h.newSlugs[0]
			h.newSlugs = h.newSlugs[1:]
			return slug, true
		},
		Overrides: func() map[string]string { return map[string]string{"step-1": "bob"} },
		CreateTicket: func(ctx context.Context, ticket SeedTicket, parentID, assignee string) (string, error) {
			if err, ok := h.creErr[ticket.Key]; ok {
				return "", err
			}
			id := "id-" + ticket.Key
			h.created = append(h.created, createdTicket{ticket.Key, parentID, assignee, id})
			return id, nil
		},
		OpenTemplate: func(slug string) { h.opened = append(h.opened, slug) },
		Notify:       notify.Func(func(n notify.Note) { h.statuses = append(h.statuses, n.Text) }),
	}, nil)
	return h
}

func (h *cmdHarness) lastStatus() string {
	if len(h.statuses) == 0 {
		return ""
	}
	return h.statuses[len(h.statuses)-1]
}

func (h *cmdHarness) run(t *testing.T, id string) {
	t.Helper()
	if _, err := h.reg.Run(context.Background(), nil, id, action.EmptyArgs()); err != nil {
		t.Fatalf("%s not registered: %v", id, err)
	}
}

func TestTemplateNew(t *testing.T) {
	h := newHarness(t.TempDir())
	h.newSlugs = []string{"acme"}
	h.run(t, "template.new")
	if h.lastStatus() != `Created template "acme".` {
		t.Fatalf("status: %q", h.lastStatus())
	}
	seed, err := Load(h.dir, "acme")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(seed) != 1 || seed[0].Key != "epic" {
		t.Fatalf("starter seed: %+v", seed)
	}
	if len(h.opened) != 1 || h.opened[0] != "acme" {
		t.Fatalf("opened: %v", h.opened)
	}
}

func TestTemplateNewDuplicate(t *testing.T) {
	h := newHarness(t.TempDir())
	h.newSlugs = []string{"acme", "acme"}
	h.run(t, "template.new")
	h.run(t, "template.new")
	if h.lastStatus() != `Template "acme" already exists.` {
		t.Fatalf("status: %q", h.lastStatus())
	}
}

func TestTemplateDuplicate(t *testing.T) {
	h := newHarness(t.TempDir())
	if err := Save(h.dir, "src", validSeed()); err != nil {
		t.Fatal(err)
	}
	h.selected = "src"
	h.newSlugs = []string{"dst"}
	h.run(t, "template.duplicate")
	got, err := Load(h.dir, "dst")
	if err != nil {
		t.Fatalf("Load dst: %v", err)
	}
	if len(got) != 4 {
		t.Fatalf("duplicated seed: %+v", got)
	}
}

func TestTemplateDuplicateNoSelection(t *testing.T) {
	h := newHarness(t.TempDir())
	h.run(t, "template.duplicate")
	if h.lastStatus() != "Select a template first." {
		t.Fatalf("status: %q", h.lastStatus())
	}
}

func TestTemplateInstantiate(t *testing.T) {
	h := newHarness(t.TempDir())
	if err := Save(h.dir, "acme", validSeed()); err != nil {
		t.Fatal(err)
	}
	h.selected = "acme"
	h.run(t, "template.instantiate")
	if len(h.created) != 4 {
		t.Fatalf("created %d tickets: %+v", len(h.created), h.created)
	}
	if h.created[0].key != "epic" || h.created[0].parentID != "" {
		t.Fatalf("epic first: %+v", h.created[0])
	}
	byKey := map[string]createdTicket{}
	for _, c := range h.created {
		byKey[c.key] = c
	}
	if byKey["step-1"].parentID != "id-epic" || byKey["step-1a"].parentID != "id-step-1" {
		t.Fatalf("parent remap: %+v", h.created)
	}
	if byKey["step-1"].assignee != "bob" || byKey["step-2"].assignee != "" {
		t.Fatalf("overrides: %+v", h.created)
	}
	if h.lastStatus() != `Instantiated "acme": 4 tickets.` {
		t.Fatalf("status: %q", h.lastStatus())
	}
}

func TestTemplateInstantiateFailure(t *testing.T) {
	h := newHarness(t.TempDir())
	h.selected = "missing"
	h.run(t, "template.instantiate")
	if !strings.HasPrefix(h.lastStatus(), "Instantiate failed:") {
		t.Fatalf("status: %q", h.lastStatus())
	}
}
