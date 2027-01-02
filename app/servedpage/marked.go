package servedpage

import (
	"encoding/json"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// Marked is a column whose text has marked parts, such as the words that were looked for
// (omni's plugin.Marked): a label or a link shows them bold. Marks are from and to, in
// bytes of the text, in order.
type Marked struct {
	Text  string   `json:"text"`
	Marks [][2]int `json:"marks"`
}

// markedText is v as a text with marks, when it is one.
func markedText(v any) (m Marked, ok bool) {
	if _, ok = v.(map[string]any); !ok {
		return m, false
	}
	raw, err := json.Marshal(v)
	return m, err == nil && json.Unmarshal(raw, &m) == nil
}

// setRuns marks parts of the text that w shows, or with none takes the marks away.
func setRuns(w core.Widget, runs []inputs.LabelRun) {
	switch w := w.(type) {
	case *inputs.Label:
		w.Runs = runs
	case *inputs.Link:
		w.Runs = runs
	}
}

// runs is the text in its marked parts and the others. A mark that is not in the text is
// left out.
func (m Marked) runs() (out []inputs.LabelRun) {
	at := 0
	for _, r := range m.Marks {
		if r[0] < at || r[1] <= r[0] || r[1] > len(m.Text) {
			continue
		}
		if r[0] > at {
			out = append(out, inputs.LabelRun{Text: m.Text[at:r[0]]})
		}
		out = append(out, inputs.LabelRun{Text: m.Text[r[0]:r[1]], Strong: true})
		at = r[1]
	}
	if at > 0 && at < len(m.Text) {
		out = append(out, inputs.LabelRun{Text: m.Text[at:]})
	}
	return out
}
