package cards

import (
	"strconv"
	"strings"

	"example.com/garnish/app/gpuqueue"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// GpuRuleForm is the root widget defined by gpu_rule_form.glimmer.go: the
// editor for one placement rule on the GPU queue page. Build() (in that
// file) lays out the fields; the behaviour below fills them from a rule and
// reads them back.
//
// The form knows nothing of the wire: Save and Delete publish what the
// person asked for (SubscribeSaved, SubscribeDeleted), and the host decides
// how that reaches mci — the page posts the whole rule list.
//
// **invariant:** Rule() returns exactly the rule Edit was given until a
// field is touched — kind, glob, lane, target, tier and VRAM all round-trip,
// including a target card the host no longer lists (it stays selectable as
// its UUID), so saving an untouched form never rewrites the rule.
// **invariant:** every control is resolved through FindByID and
// nil-tolerated, so a layout edit that drops one degrades the form instead
// of panicking.
type GpuRuleForm struct {
	*core.BaseWidget

	index   int // the rule being edited; -1 for a new one
	targets []GpuRuleTarget
	saved   core.Publisher[GpuRuleEdit]
	deleted core.Publisher[int]
}

// GpuRuleTarget is one card a rule can route to: its UUID (the stable half
// the policy names) and the name the person sees.
type GpuRuleTarget struct {
	UUID  string
	Label string
}

// GpuRuleEdit is what Save publishes: the rule's position in the list (-1
// when it is new) and the rule the fields now describe.
type GpuRuleEdit struct {
	Index int
	Rule  gpuqueue.Rule
}

// laneDefaultLabel leads the target list: an empty UUID, meaning the card
// the rule's lane lands on by default.
const laneDefaultLabel = "lane default"

// NewGpuRuleForm constructs a GpuRuleForm under id. The id parameter keeps
// the constructor off the designer palette: the form needs its host's
// targets and handlers, so it cannot be dropped onto a canvas bare.
func NewGpuRuleForm(id string) *GpuRuleForm {
	form := &GpuRuleForm{BaseWidget: core.NewBaseWidget(id), index: -1}
	form.Build()
	if b, ok := core.FindByID(form, "gpu-rule-save").(*inputs.Button); ok {
		b.SubscribeClicked(form.save)
	}
	if b, ok := core.FindByID(form, "gpu-rule-delete").(*inputs.Button); ok {
		b.SubscribeClicked(form.remove)
	}
	if n, ok := core.FindByID(form, "gpu-rule-vram").(*inputs.NumberInput); ok {
		n.SetRange(0, 1<<20)
	}
	form.SetTargets(nil)
	form.Edit(-1, gpuqueue.Rule{Lane: gpuqueue.LaneGPU})
	return form
}

// SubscribeSaved registers fn for the Save button: the edit the fields now
// describe. Returns an unsubscribe handle.
func (f *GpuRuleForm) SubscribeSaved(fn func(GpuRuleEdit)) func() { return f.saved.Subscribe(fn) }

// SubscribeDeleted registers fn for the Delete button, with the index of the
// rule being edited. Returns an unsubscribe handle.
func (f *GpuRuleForm) SubscribeDeleted(fn func(index int)) func() { return f.deleted.Subscribe(fn) }

// Index reports which rule the form edits: its position in the list, or -1
// for a rule not yet added.
func (f *GpuRuleForm) Index() int { return f.index }

// SetTargets lists the cards a rule may route to, in the order given. "lane
// default" always leads. The current target stays selected by UUID; a
// target no longer listed keeps an option of its own so it survives a save.
func (f *GpuRuleForm) SetTargets(targets []GpuRuleTarget) {
	f.targets = append([]GpuRuleTarget(nil), targets...)
	f.syncTargets(f.targetUUID())
}

// Edit fills the form from rule at position index (-1 for a new rule) and
// shows Delete only when there is a rule to delete.
func (f *GpuRuleForm) Edit(index int, rule gpuqueue.Rule) {
	f.index = index
	if t, ok := core.FindByID(f, "gpu-rule-title").(*inputs.Label); ok {
		if index < 0 {
			t.SetText("New rule")
		} else {
			t.SetText("Rule " + strconv.Itoa(index+1))
		}
	}
	if c, ok := core.FindByID(f, "gpu-rule-kind").(*inputs.ComboBox); ok {
		c.Selected = 0
		if rule.Kind != "" {
			c.SetValue(rule.Kind)
		}
	}
	if t, ok := core.FindByID(f, "gpu-rule-pattern").(*inputs.TextInput); ok {
		t.SetText(rule.Skill)
	}
	if c, ok := core.FindByID(f, "gpu-rule-lane").(*inputs.ComboBox); ok {
		c.Selected = rule.Lane
	}
	f.syncTargets(rule.GPUUUID)
	if c, ok := core.FindByID(f, "gpu-rule-tier").(*inputs.ComboBox); ok {
		if rule.Tier == nil {
			c.Selected = 0
		} else {
			c.Selected = *rule.Tier
		}
	}
	if n, ok := core.FindByID(f, "gpu-rule-vram").(*inputs.NumberInput); ok {
		n.SetValue(float64(rule.VRAMMB))
	}
	if b, ok := core.FindByID(f, "gpu-rule-delete").(*inputs.Button); ok {
		b.SetVisible(index >= 0)
	}
	f.Repaint()
}

// Rule reads the fields back into a rule.
func (f *GpuRuleForm) Rule() gpuqueue.Rule {
	var r gpuqueue.Rule
	if c, ok := core.FindByID(f, "gpu-rule-kind").(*inputs.ComboBox); ok && c.Selected > 0 {
		r.Kind = c.Options()[c.Selected]
	}
	if t, ok := core.FindByID(f, "gpu-rule-pattern").(*inputs.TextInput); ok {
		r.Skill = strings.TrimSpace(t.Text())
	}
	if c, ok := core.FindByID(f, "gpu-rule-lane").(*inputs.ComboBox); ok && c.Selected >= 0 {
		r.Lane = c.Selected
	}
	r.GPUUUID = f.targetUUID()
	if c, ok := core.FindByID(f, "gpu-rule-tier").(*inputs.ComboBox); ok && c.Selected > 0 {
		tier := c.Selected
		r.Tier = &tier
	}
	if n, ok := core.FindByID(f, "gpu-rule-vram").(*inputs.NumberInput); ok {
		r.VRAMMB = int(n.Value())
	}
	return r
}

// targetUUID reads the selected target's UUID; "" for the lane default.
func (f *GpuRuleForm) targetUUID() string {
	if c, ok := core.FindByID(f, "gpu-rule-target").(*inputs.ComboBox); ok {
		return c.Value()
	}
	return ""
}

// syncTargets rebuilds the target options and selects uuid among them. A
// uuid the host does not list gets its own trailing option so it is neither
// dropped nor silently swapped for another card.
func (f *GpuRuleForm) syncTargets(uuid string) {
	c, ok := core.FindByID(f, "gpu-rule-target").(*inputs.ComboBox)
	if !ok {
		return
	}
	pairs := []inputs.ComboOption{{Value: "", Label: laneDefaultLabel}}
	listed := uuid == ""
	for _, t := range f.targets {
		pairs = append(pairs, inputs.ComboOption{Value: t.UUID, Label: t.Label})
		if t.UUID == uuid {
			listed = true
		}
	}
	if !listed {
		pairs = append(pairs, inputs.ComboOption{Value: uuid, Label: uuid + " (not listed)"})
	}
	c.SetOptionPairs(pairs)
	c.SetValue(uuid)
}

func (f *GpuRuleForm) save() {
	f.saved.Publish(GpuRuleEdit{Index: f.index, Rule: f.Rule()})
}

func (f *GpuRuleForm) remove() {
	if f.index < 0 {
		return
	}
	f.deleted.Publish(f.index)
}
