package cards

import (
	"slices"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// InspectorBindPopover is the inspector's bind editor: one card hosting the
// four bind forms the Fields grid can open — the free-solo string combo, the
// icon autocomplete, the static-checkbox-plus-column-picker bool row and the
// static-number-plus-column-picker int row — hidden as needed so exactly one
// shows per open field. The host drives the content through the Show* and
// SetHint methods and reads commits back through the Subscribe* methods.
//
// **invariant:** exactly one of ip-bind-text, ip-bind-icon, ip-bind-bool, ip-bind-int is visible after a Show call.
//
// **invariant:** a commit publishes the value the host stores: a column, an ƒ label, a literal, or "" to unbind ("(none)" commits "").
type InspectorBindPopover struct {
	*core.BaseWidget

	committed core.Publisher[string]
	static    core.Publisher[bool]
	staticInt core.Publisher[string]
	seeding   bool
}

// NewInspectorBindPopover builds the bind editor over the fixed
// ip-bind-pop-body id: the hint, the four forms and their wires declared in
// Build; every form starts hidden until a Show* call offers it.
func NewInspectorBindPopover() *InspectorBindPopover {
	p := &InspectorBindPopover{BaseWidget: core.NewBaseWidget("ip-bind-pop-body")}
	p.SetSelf(p)
	p.Build()
	for _, id := range []string{"ip-bind-text", "ip-bind-icon", "ip-bind-bool-pick", "ip-bind-int-pick"} {
		if cb, ok := core.FindByID(p, id).(*inputs.ComboBox); ok && cb != nil {
			cb.Trigger().SetSize(theme.TextInputSizeSmall)
		}
	}
	if cb, ok := core.FindByID(p, "ip-bind-text").(*inputs.ComboBox); ok && cb != nil {
		cb.GroupBy = bindOptionGroup
	}
	return p
}

// ShowText offers the free-solo bind combo for a string property: the host's
// columns and ƒ functions as options grouped under Record and Function
// headers, the bound display (or the static text) as the value. A binding the
// offered set no longer holds rides at the end, ungrouped — never silently
// dropped.
func (p *InspectorBindPopover) ShowText(current, stale string, bound bool, opts []string) {
	cb, _ := core.FindByID(p, "ip-bind-text").(*inputs.ComboBox)
	if cb == nil {
		return
	}
	options := append([]string{}, opts...)
	if bound && stale != "" && !slices.Contains(options, stale) {
		options = append(options, stale)
	}
	cb.SetOptions(options)
	cb.SetValue(current)
	p.showOnlyForm("ip-bind-text")
}

// ShowIcon offers the bind combo for a bindable icon property: the icon
// picker's own vocabulary (static icons stay settable) plus the host's
// columns/ƒ under a "Record" subheader. "(none)" commits "" (unbinds when
// bound, clears the static icon otherwise). A binding the offered set no
// longer holds rides at the end — never silently dropped.
func (p *InspectorBindPopover) ShowIcon(current, stale string, bound bool, opts []string) {
	cb, _ := core.FindByID(p, "ip-bind-icon").(*inputs.ComboBox)
	if cb == nil {
		return
	}
	options := append([]string{iconNone}, opts...)
	if bound && stale != "" && !slices.Contains(options, stale) {
		options = append(options, stale)
	}
	inOpts := make(map[string]bool, len(options))
	for _, o := range options {
		inOpts[o] = true
	}
	options = append(options, iconNameOptions()[1:]...)
	cb.GroupBy = func(_ int, value string) string {
		if inOpts[value] && value != iconNone {
			return "Record"
		}
		if value != iconNone {
			return "Icons"
		}
		return ""
	}
	cb.SetOptions(options)
	cb.SetValue(current)
	p.showOnlyForm("ip-bind-icon")
}

// ShowBool offers the bool form: the static checkbox beside a column picker,
// so one row owns both the literal and the binding. The checkbox writes the
// static bool through its commit; picking a bool column or ƒ binds, clearing
// unbinds. A bound display the offered set no longer holds rides at the end —
// never silently dropped.
func (p *InspectorBindPopover) ShowBool(checked bool, opts []string, pick string) {
	if box, ok := core.FindByID(p, "ip-bind-bool-static").(*inputs.Checkbox); ok && box != nil {
		box.SetChecked(checked)
	}
	if cb, ok := core.FindByID(p, "ip-bind-bool-pick").(*inputs.ComboBox); ok && cb != nil {
		options := append([]string{}, opts...)
		if pick != "" && !slices.Contains(options, pick) {
			options = append(options, pick)
		}
		cb.GroupBy = bindOptionGroup
		cb.SetOptions(options)
		cb.SetValue(pick)
	}
	p.showOnlyForm("ip-bind-bool")
}

// ShowInt offers the int form: the static number editor beside a column
// picker. Typing a number writes the static int through its commit; blank
// deletes the prop; picking an int column or ƒ binds, clearing unbinds. The
// text is seeded with seeding set so the declared wire's fire on SetText
// publishes nothing. A bound display the offered set no longer holds rides at
// the end — never silently dropped.
func (p *InspectorBindPopover) ShowInt(text string, opts []string, pick string) {
	if ti, ok := core.FindByID(p, "ip-bind-int-static").(*inputs.TextInput); ok && ti != nil {
		p.seeding = true
		ti.SetText(text)
		p.seeding = false
	}
	if cb, ok := core.FindByID(p, "ip-bind-int-pick").(*inputs.ComboBox); ok && cb != nil {
		options := append([]string{}, opts...)
		if pick != "" && !slices.Contains(options, pick) {
			options = append(options, pick)
		}
		cb.GroupBy = bindOptionGroup
		cb.SetOptions(options)
		cb.SetValue(pick)
	}
	p.showOnlyForm("ip-bind-int")
}

// SetHint sets the caption above the forms and shows it when text is
// non-empty; an empty text hides it.
func (p *InspectorBindPopover) SetHint(text string) {
	lb, _ := core.FindByID(p, "ip-bind-hint").(*inputs.Label)
	if lb == nil {
		return
	}
	lb.SetText(text)
	lb.SetVisible(text != "")
}

// SubscribeCommitted registers fn for bind commits (a picked column/ƒ or
// typed literal); returns unsubscribe.
func (p *InspectorBindPopover) SubscribeCommitted(fn func(string)) func() {
	return p.committed.Subscribe(fn)
}

// SubscribeStatic registers fn for static bool writes; returns unsubscribe.
func (p *InspectorBindPopover) SubscribeStatic(fn func(bool)) func() {
	return p.static.Subscribe(fn)
}

// SubscribeStaticInt registers fn for static number edits (raw text; the
// caller parses); returns unsubscribe.
func (p *InspectorBindPopover) SubscribeStaticInt(fn func(string)) func() {
	return p.staticInt.Subscribe(fn)
}

// showOnlyForm makes the form with id the visible one and hides the other
// three. The hint is independent of the forms.
func (p *InspectorBindPopover) showOnlyForm(id string) {
	for _, fid := range []string{"ip-bind-text", "ip-bind-icon", "ip-bind-bool", "ip-bind-int"} {
		if w := core.FindByID(p, fid); w != nil {
			w.Base().SetVisible(fid == id)
		}
	}
}

// The handlers below are connected as wires in Build(); each publishes the
// value the host stores.
func (p *InspectorBindPopover) onTextPicked(ev inputs.ComboChangeEvent) {
	p.committed.Publish(ev.Value)
}

func (p *InspectorBindPopover) onIconPicked(ev inputs.ComboChangeEvent) {
	name := ev.Value
	if name == iconNone {
		name = ""
	}
	p.committed.Publish(name)
}

func (p *InspectorBindPopover) onStaticChecked(sel []int) {
	p.static.Publish(len(sel) > 0 && sel[0] == 0)
}

func (p *InspectorBindPopover) onBoolPicked(ev inputs.ComboChangeEvent) {
	p.committed.Publish(ev.Value)
}

func (p *InspectorBindPopover) onIntTyped(text string) {
	if p.seeding {
		return
	}
	p.staticInt.Publish(text)
}

func (p *InspectorBindPopover) onIntPicked(ev inputs.ComboChangeEvent) {
	p.committed.Publish(ev.Value)
}
