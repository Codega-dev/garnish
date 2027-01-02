package servedpage

import (
	"fmt"

	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/selection"
	"github.com/ricochet2200/glimmer/theme"
)

// Vocabulary is what pages may be made of: widgets by their constructor, and named
// values. An application makes one for all its pages.
type Vocabulary struct {
	widgets map[string]catalog.Widget
	values  map[string]any
	signals map[string]SignalFunc
}

// SignalFunc connects a signal of w to fire, whose row is the one the signal is about,
// nil when it is about none. It reports whether w is a widget of its kind.
type SignalFunc func(w core.Widget, fire func(row *inputs.RowActivated)) bool

// NewVocabulary has the widgets of glimmer's catalog with these names ("Label",
// "Tree"), the spacing and text styles of the theme, and the signals of glimmer's own
// buttons, fields and lists.
//
// It panics when the catalog has no such widget: its package is not linked, which is a
// mistake in the program and not in a page.
func NewVocabulary(widgets ...string) *Vocabulary {
	v := &Vocabulary{widgets: map[string]catalog.Widget{}, values: map[string]any{}, signals: map[string]SignalFunc{}}
	for _, name := range widgets {
		w, ok := catalog.Get(name)
		if !ok {
			panic(fmt.Sprintf("servedpage: the catalog has no widget %q: is its package imported?", name))
		}
		v.AddWidget(w)
	}
	for name, value := range standardValues {
		v.AddValue(name, value)
	}
	for name, fn := range standardSignals {
		v.AddSignal(name, fn)
	}
	return v
}

// AddWidget lets pages build w, also one that is not in glimmer's catalog.
func (v *Vocabulary) AddWidget(w catalog.Widget) { v.widgets[w.Qualifier+"."+w.Constructor] = w }

// AddValue lets pages name a value, by the Go name it has in a page
// ("inputs.OverflowAuto").
func (v *Vocabulary) AddValue(name string, value any) { v.values[name] = value }

// AddSignal lets pages connect a signal, by "<widget>.<signal>" ("Button.Clicked").
func (v *Vocabulary) AddSignal(name string, fn SignalFunc) { v.signals[name] = fn }

// constructors are those of glimmer whose catalog entry makes something else than the Go
// function of that name: a new Tree of the catalog is a table.
var constructors = map[string]func(id string) core.Widget{
	"inputs.NewTree": func(id string) core.Widget { return inputs.NewTree(id) },
}

// constructorFields are the properties that a constructor takes after the id. The others
// take the id alone.
var constructorFields = map[string][]string{
	"inputs.NewLabel":       {"Text"},
	"inputs.NewButton":      {"Text"},
	"inputs.NewLink":        {"Text"},
	"inputs.NewChip":        {"Text"},
	"inputs.NewNotice":      {"Body"},
	"inputs.NewCheckbox":    {"Options"},
	"inputs.NewRadioButton": {"Options"},
	"inputs.NewComboBox":    {"Options"},
}

// standardValues are the constants that pages use most. An application adds others.
var standardValues = map[string]any{
	"theme.GapUnitTight": theme.GapUnitTight, "theme.GapUnitDefault": theme.GapUnitDefault, "theme.GapUnitLoose": theme.GapUnitLoose,
	"theme.InsetUnitSm": theme.InsetUnitSm, "theme.InsetUnitMd": theme.InsetUnitMd, "theme.InsetUnitLg": theme.InsetUnitLg,

	"theme.UITextStyleTitle": theme.UITextStyleTitle, "theme.UITextStyleSubtitle": theme.UITextStyleSubtitle,
	"theme.UITextStyleBody": theme.UITextStyleBody, "theme.UITextStyleLabel": theme.UITextStyleLabel,
	"theme.UITextStyleCaption": theme.UITextStyleCaption, "theme.UITextStyleStrong": theme.UITextStyleStrong,
	"theme.UITextStyleHeadline": theme.UITextStyleHeadline,

	"core.AlignStart": core.AlignStart, "core.AlignCenter": core.AlignCenter,
	"core.AlignEnd": core.AlignEnd, "core.AlignStretch": core.AlignStretch,

	"theme.ButtonSizeSmall": theme.ButtonSizeSmall, "theme.ButtonSizeMedium": theme.ButtonSizeMedium, "theme.ButtonSizeLarge": theme.ButtonSizeLarge,

	"theme.TextInputSizeSmall": theme.TextInputSizeSmall, "theme.TextInputSizeMedium": theme.TextInputSizeMedium,

	"inputs.WidgetColorDefault": inputs.WidgetColorDefault, "inputs.WidgetColorPrimary": inputs.WidgetColorPrimary,
	"inputs.WidgetColorError": inputs.WidgetColorError, "inputs.WidgetColorWarning": inputs.WidgetColorWarning, "inputs.WidgetColorSuccess": inputs.WidgetColorSuccess,
	"inputs.ChipSizeSmall": inputs.ChipSizeSmall, "inputs.ChipSizeMedium": inputs.ChipSizeMedium,

	"inputs.NoticeInfo": inputs.NoticeInfo, "inputs.NoticeSuccess": inputs.NoticeSuccess,
	"inputs.NoticeWarning": inputs.NoticeWarning, "inputs.NoticeError": inputs.NoticeError,

	"selection.None": selection.None, "selection.Single": selection.Single, "selection.Multi": selection.Multi,
	"selection.Checkbox": selection.Checkbox, "selection.CheckboxOnHover": selection.CheckboxOnHover,

	"inputs.OverflowAuto": inputs.OverflowAuto, "inputs.OverflowVisible": inputs.OverflowVisible,
	"inputs.TextAlignLeft": inputs.TextAlignLeft, "inputs.TextAlignCenter": inputs.TextAlignCenter, "inputs.TextAlignRight": inputs.TextAlignRight,
	"inputs.TruncateNone": inputs.TruncateNone, "inputs.TruncateEllipsis": inputs.TruncateEllipsis, "inputs.TruncateWrap": inputs.TruncateWrap,
}

// standardSignals has the catalog's names for the signals.
var standardSignals = map[string]SignalFunc{
	"Button.Clicked": func(w core.Widget, fire func(*inputs.RowActivated)) bool {
		b, ok := w.(*inputs.Button)
		if ok {
			b.SubscribeClicked(func() { fire(nil) })
		}
		return ok
	},
	"Link.Clicked": func(w core.Widget, fire func(*inputs.RowActivated)) bool {
		l, ok := w.(*inputs.Link)
		if ok {
			l.SubscribeClicked(func() { fire(nil) })
		}
		return ok
	},
	"Chip.Clicked": func(w core.Widget, fire func(*inputs.RowActivated)) bool {
		c, ok := w.(*inputs.Chip)
		if ok {
			c.SubscribeClicked(func() { fire(nil) })
		}
		return ok
	},
	"EmptyState.ActionClicked": func(w core.Widget, fire func(*inputs.RowActivated)) bool {
		e, ok := w.(*inputs.EmptyState)
		if ok {
			e.SubscribeActionClicked(func() { fire(nil) })
		}
		return ok
	},
	"Checkbox.Changed": func(w core.Widget, fire func(*inputs.RowActivated)) bool {
		c, ok := w.(*inputs.Checkbox)
		if ok {
			c.SubscribeChanged(func([]int) { fire(nil) })
		}
		return ok
	},
	"ComboBox.Changed": func(w core.Widget, fire func(*inputs.RowActivated)) bool {
		c, ok := w.(*inputs.ComboBox)
		if ok {
			c.SubscribeChanged(func(inputs.ComboChangeEvent) { fire(nil) })
			c.SubscribeMultiChanged(func([]string) { fire(nil) }) // with Multiple
		}
		return ok
	},
	"TextInput.Changed": func(w core.Widget, fire func(*inputs.RowActivated)) bool {
		t, ok := w.(*inputs.TextInput)
		if ok {
			t.SubscribeChanged(func(string) { fire(nil) })
		}
		return ok
	},
	"RadioButton.Changed": func(w core.Widget, fire func(*inputs.RowActivated)) bool {
		r, ok := w.(*inputs.RadioButton)
		if ok {
			r.SubscribeChanged(func(inputs.RadioChangeEvent) { fire(nil) })
		}
		return ok
	},
	"TextInput.Submitted": func(w core.Widget, fire func(*inputs.RowActivated)) bool {
		t, ok := w.(*inputs.TextInput)
		if ok {
			t.SubscribeSubmitted(func() { fire(nil) })
		}
		return ok
	},
	"Tree.RowClicked": func(w core.Widget, fire func(*inputs.RowActivated)) bool {
		t, ok := w.(*inputs.Tree)
		if ok {
			t.SubscribeRowClicked(func(ev inputs.RowActivated) { fire(&ev) })
		}
		return ok
	},
	"Tree.Activated": func(w core.Widget, fire func(*inputs.RowActivated)) bool {
		t, ok := w.(*inputs.Tree)
		if ok {
			t.SubscribeActivated(func(ev inputs.RowActivated) { fire(&ev) })
		}
		return ok
	},
	"Tree.SelectionChanged": func(w core.Widget, fire func(*inputs.RowActivated)) bool {
		t, ok := w.(*inputs.Tree)
		if ok {
			t.SubscribeSelectionChanged(func(n *inputs.TreeNode) {
				if n == nil {
					fire(nil)
					return
				}
				fire(&inputs.RowActivated{Key: t.RowKeyOf(n), Label: n.Label, Texts: n.Texts, Node: n})
			})
		}
		return ok
	},
}
