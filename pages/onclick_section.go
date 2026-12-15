package pages

import (
	"strings"

	"example.com/garnish/app/models"
	"example.com/garnish/app/nodeops"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
)

type OnClickSection struct {
	*core.BaseWidget

	node     *models.NodeJSON
	onChange func()
	chosen   *data.Strings
	rows     *data.StringsRows
}

func NewOnClickSection(node *models.NodeJSON, onChange func(), clickFuncs []string) *OnClickSection {
	s := &OnClickSection{
		BaseWidget: core.NewBaseWidget("ip_onclick"),
		node:       node,
		onChange:   onChange,
	}
	s.chosen = data.NewStrings()
	if node != nil && node.Props != nil {
		for _, v := range nodeops.AsInterfaceSlice(node.Props["onClick"]) {
			if str, ok := v.(string); ok {
				s.chosen.Append(str)
			}
		}
	}
	s.rows = data.NewStringsRows(s.chosen)
	s.Build()
	if hdr, ok := core.FindByID(s, "ip_onclick_hdr").(*inputs.Label); ok {
		styleSectionHeader(hdr)
	}
	if ac, ok := core.FindByID(s, "ed_fld_onClick").(*inputs.ComboBox); ok {
		ac.SetOptions(clickFuncs)
	}
	return s
}

func (s *OnClickSection) OnPicked(ev inputs.ComboChangeEvent) {
	name := strings.TrimSpace(ev.Value)
	if name == "" {
		return
	}
	for _, v := range s.chosen.All() {
		if v == name {
			return
		}
	}
	s.chosen.Append(name)
	s.writeChosen()
	if s.onChange != nil {
		s.onChange()
	}
}

func (s *OnClickSection) ChosenSource() data.PagedSource[data.Row] {
	return s.rows
}

func (s *OnClickSection) RemoveChosen(key string) {
	idx := s.rows.Strings().IndexOfKey(data.Key(key))
	if idx < 0 {
		return
	}
	s.chosen.Remove(idx)
	s.writeChosen()
	if s.onChange != nil {
		s.onChange()
	}
}

func (s *OnClickSection) writeChosen() {
	if s.chosen.Len() == 0 {
		if s.node != nil && s.node.Props != nil {
			delete(s.node.Props, "onClick")
		}
		return
	}
	if s.node != nil {
		if s.node.Props == nil {
			s.node.Props = map[string]interface{}{}
		}
		s.node.Props["onClick"] = toIfaceStrings(s.chosen.All())
	}
}
