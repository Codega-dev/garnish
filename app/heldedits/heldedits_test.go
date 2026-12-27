package heldedits

import (
	"errors"
	"slices"
	"testing"

	"example.com/garnish/app/serverproject"
)

type memory struct {
	values map[string]string
	room   int
}

func (m *memory) Names() []string {
	var out []string
	for n := range m.values {
		out = append(out, n)
	}
	return out
}
func (m *memory) Get(n string) string { return m.values[n] }
func (m *memory) Remove(n string)     { delete(m.values, n) }
func (m *memory) Set(n, v string) error {
	if _, there := m.values[n]; !there && len(m.values) == m.room {
		return errors.New("full")
	}
	m.values[n] = v
	return nil
}

func pages(held []Held) []string {
	var out []string
	for _, h := range held {
		out = append(out, h.Page)
	}
	return out
}

func TestEachPersonHasTheirOwn(t *testing.T) {
	s := &memory{map[string]string{"garnish_apikey": "k"}, 4}
	one, two := serverproject.Edits{Page: "1", Mine: map[string][]byte{"1": {0, 255}}}, serverproject.Edits{Page: "2"}
	if err := errors.Join(Put(s, "ann", []serverproject.Edits{one, two}), Put(s, "ann:x", []serverproject.Edits{{Page: "3"}})); err != nil {
		t.Fatal(err)
	}
	held := Of(s, "ann")
	if got := pages(held); !slices.Equal(got, []string{"1", "2"}) || string(held[0].Mine["1"]) != "\x00\xff" {
		t.Errorf("ann has %q", got)
	}
	if Of(s, "") != nil || Of(s, "bea") != nil {
		t.Error("nobody has the edits of ann")
	}
	held[1].Draft = "0007"
	if err := Replace(s, held[1]); err != nil || Of(s, "ann")[1].Draft != "0007" || len(s.values) != 4 {
		t.Errorf("replaced: %v, %+v", err, Of(s, "ann"))
	}
	Drop(s, held[0])
	if got := pages(Of(s, "ann")); !slices.Equal(got, []string{"2"}) {
		t.Errorf("then ann has %q", got)
	}
	// There is room for one more, not for two.
	if Put(s, "bea", []serverproject.Edits{one, two}) == nil || len(Of(s, "bea")) != 0 || len(s.values) != 3 {
		t.Errorf("of what does not fit %q stayed", pages(Of(s, "bea")))
	}
	if Put(s, "", []serverproject.Edits{one}) == nil {
		t.Error("stored for nobody")
	}
}
