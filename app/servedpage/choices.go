package servedpage

import (
	"cmp"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// A List whose Target is a ComboBox fills its options: a row's label is what the person
// reads, its key what the option stands for.

// choose from the rows of it in box. What was picked stays picked, also when the page or
// the host picked it before the options were there.
func (it *list) offer(box *inputs.ComboBox, s *scope) {
	it.asking++
	it.window("", 0, 0, func(a Answer, err error) {
		if err != nil {
			return // the old ones are better than none
		}
		pairs := make([]inputs.ComboOption, len(a.Rows))
		for i, r := range a.Rows {
			pairs[i] = inputs.ComboOption{Label: r.Label, Value: r.Key, Detail: r.Detail, Icon: r.Icon}
		}
		one, many := cmp.Or(box.Value(), s.wished[it.Target]), box.Values()
		delete(s.wished, it.Target)
		box.SetOptionPairs(pairs)
		if box.Multiple {
			box.SetValues(many)
		} else if one != box.Value() {
			box.SetValue(one)
		}
		if it.SelectFirst && !box.Multiple && box.Value() == "" && len(pairs) > 0 {
			box.SetValue(pairs[0].Value)
		}
	})
}

// setColumn also keeps the value that a column gives a choice whose options are not there
// yet, for offer: such a box does not hold it.
func (s *scope) setColumn(w core.Widget, f Field, value any) {
	s.View.setColumn(w, f, value)
	if box, ok := w.(*inputs.ComboBox); ok && f.Property == "Value" && !box.Multiple && box.Value() == "" {
		if s.wished == nil {
			s.wished = map[string]string{}
		}
		s.wished[f.Target] = text(value)
	}
}

// texts is a column that is a list of texts.
func texts(v any) []string {
	switch v := v.(type) {
	case []string:
		return v
	case []any:
		out := make([]string, len(v))
		for i, e := range v {
			out[i] = text(e)
		}
		return out
	}
	if t := text(v); t != "" {
		return []string{t}
	}
	return nil
}
