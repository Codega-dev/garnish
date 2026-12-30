package servedpage

import (
	"maps"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
)

// slot is a place in the page for a part of the host's.
type slot struct {
	Slot
	in     *inputs.Container
	make   func(Args) core.Widget
	filled Args // what the part in it is about, nil before the first
}

func (s *scope) open(sl Slot) {
	in, ok := s.find(sl.Target).(*inputs.Container)
	if !ok {
		s.gap(sl.Target + ": no container for the slot " + sl.Name)
		return
	}
	make := s.o.Slots[sl.Name]
	if make == nil {
		s.gap(sl.Target + ": this application has nothing for the slot " + sl.Name)
		return
	}
	s.checkArgs(sl.Args)
	s.slots = append(s.slots, &slot{Slot: sl, in: in, make: make})
}

// fillSlots has the host fill the slots that are shown and are about something else than
// before.
func (s *scope) fillSlots() {
	for _, sl := range s.slots {
		if !s.seen(sl.in) {
			continue
		}
		args := s.args(sl.Args, nil)
		if sl.filled != nil && maps.EqualFunc(args, sl.filled, func(a, b any) bool { return text(a) == text(b) }) {
			continue
		}
		sl.filled = args
		part := sl.make(args)
		if part == nil {
			sl.in.SetSource(nil, nil)
			continue
		}
		sl.in.SetSource(data.NewStringsRows(data.NewStrings(part.ID())), func() (core.Widget, func(data.Row)) {
			return part, func(data.Row) {}
		})
	}
}
