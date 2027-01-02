package servedpage

import (
	"encoding/json"
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// A choice with SelectFirst has its first option picked, unless a column says which, also
// before the options are there.
func TestAChoiceBegins(t *testing.T) {
	const page = `package views

type Pick struct{}

func (pick *Pick) Build() {
	where := inputs.NewComboBox("where", []string{})
	pick.AddChild(where)
}

const PickBindings = ` + "`" + `{"Lists": [{"Target": "where", "Handler": "tasks.projects", "SelectFirst": true}],
  "Records": [{"Fields": [{"Target": "where", "Column": "in", "Property": "Value"}]}]}` + "`"
	for _, c := range []struct{ before, want string }{{"", "s"}, {"g", "g"}} {
		var done func(json.RawMessage, error)
		v, err := New("pick", page, Options{Owner: "tasks", Words: NewVocabulary("Container", "ComboBox"),
			Call: func(_ string, _ map[string]any, answer func(json.RawMessage, error)) { done = answer }})
		if err != nil {
			t.Fatal(err)
		}
		box := core.FindByID(v, "where").(*inputs.ComboBox)
		if c.before != "" {
			v.SetRow(map[string]any{"in": c.before})
		}
		done(json.RawMessage(`{"rows":[{"key":"s","label":"Shed"},{"key":"g","label":"Garden"}]}`), nil)
		if got := box.Value(); got != c.want {
			t.Errorf("picked %q before: %q, want %q", c.before, got, c.want)
		}
		v.Close()
	}
}
