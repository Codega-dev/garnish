// Package enumcodec converts a widget enum value between its typed Go form
// (e.g. theme.ButtonSize) and its ordinal int, WITHOUT reflection. glimmer's
// FieldSpec.Set needs the typed value; a saved design and the variant panel
// carry ordinals. Each enum type registers a pair of typed closures (via Go
// generics — the concrete type is known at the call site), so the conversion
// is a plain map lookup + closure call.
//
// The registry lives in garnish (which imports every glimmer widget package),
// so glimmer stays reflection-free and unchanged, and a *built* project app
// never needs this — variantio emits the typed constant, which the built app
// compiles directly.
//
// **invariant:** every enum GoType the widget schema reports (a field with
// EnumOptions) has a registered codec. enumcodec_test enforces this.
package enumcodec

import (
	"time"

	"github.com/ricochet2200/glimmer/charts"
	"github.com/ricochet2200/glimmer/datetime"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/graphs"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/selection"
	"github.com/ricochet2200/glimmer/theme"
)

type ordinal interface {
	~int | ~int8 | ~int16 | ~int32 | ~int64 | ~uint | ~uint8 | ~uint16 | ~uint32 | ~uint64
}

type codec struct {
	from func(int) any
	to   func(any) int
}

var registry = map[string]codec{}

func register[T ordinal](goType string) {
	registry[goType] = codec{
		from: func(i int) any { return T(i) },
		to:   func(v any) int { return int(v.(T)) },
	}
}

// FromOrdinal returns the typed enum value for ordinal i of the enum named by
// goType (e.g. "theme.ButtonSize"). ok=false for an unregistered type.
func FromOrdinal(goType string, i int) (any, bool) {
	c, ok := registry[goType]
	if !ok {
		return nil, false
	}
	return c.from(i), true
}

// Ordinal returns the ordinal int of a typed enum value v whose type is goType.
// ok=false for an unregistered type (or a v of the wrong type — the closure
// panics, so callers pass a value they read through the field's typed Get).
func Ordinal(goType string, v any) (int, bool) {
	c, ok := registry[goType]
	if !ok {
		return 0, false
	}
	return c.to(v), true
}

// Registered reports whether goType has a codec.
func Registered(goType string) bool { _, ok := registry[goType]; return ok }

func init() {
	// ScaleKind is the Chart's axis mapping (linear / log / symlog / time /
	// category). It is a designer-editable enum on three fields — the
	// position axis and both value axes — so it needs a codec to round-trip.
	register[charts.ScaleKind]("charts.ScaleKind")
	register[charts.FlowAlign]("charts.FlowAlign")
	register[charts.LinkColorMode]("charts.LinkColorMode")
	register[inputs.AccordionIconPosition]("inputs.AccordionIconPosition")
	register[inputs.DrawerAnchor]("inputs.DrawerAnchor")
	register[inputs.DrawerVariant]("inputs.DrawerVariant")
	register[render.ShapeRole]("render.ShapeRole")
	register[inputs.LayoutKind]("inputs.LayoutKind")
	register[inputs.Overflow]("inputs.Overflow")
	register[inputs.SplitterOrientation]("inputs.SplitterOrientation")
	register[inputs.StepperOrientation]("inputs.StepperOrientation")
	register[inputs.TabEmphasis]("inputs.TabEmphasis")
	register[inputs.TabVariant]("inputs.TabVariant")
	register[inputs.ZoomMode]("inputs.ZoomMode")
	register[dialogs.DialogMaxWidth]("dialogs.DialogMaxWidth")
	register[theme.EditorVariant]("theme.EditorVariant")
	register[render.ShapeRole]("render.ShapeRole")
	// time.Duration is not a widget enum but the schema reports it as one
	// (charts.TimeSpanPicker.Span, whose options are the time constants), and
	// the invariant is "every enum GoType the schema reports has a codec".
	register[time.Duration]("time.Duration")
	register[inputs.MenuSize]("inputs.MenuSize")
	register[inputs.PopoverPlacement]("inputs.PopoverPlacement")
	register[inputs.ActionsRevealMode]("inputs.ActionsRevealMode")
	register[inputs.ValidateTrigger]("inputs.ValidateTrigger")
	register[datetime.CalendarView]("datetime.CalendarView")
	register[datetime.ClockView]("datetime.ClockView")
	register[datetime.Mode]("datetime.Mode")
	register[inputs.AvatarVariant]("inputs.AvatarVariant")
	register[inputs.BadgeAnchor]("inputs.BadgeAnchor")
	register[inputs.BadgeVariant]("inputs.BadgeVariant")
	register[inputs.DividerVariant]("inputs.DividerVariant")
	register[inputs.ImageAlign]("inputs.ImageAlign")
	register[inputs.ImageFit]("inputs.ImageFit")
	register[inputs.LinkUnderline]("inputs.LinkUnderline")
	register[inputs.Placement]("inputs.Placement")
	register[inputs.ProgressShape]("inputs.ProgressShape")
	register[inputs.ProgressVariant]("inputs.ProgressVariant")
	register[inputs.SkeletonAnimation]("inputs.SkeletonAnimation")
	register[inputs.SkeletonVariant]("inputs.SkeletonVariant")
	register[inputs.TextAlign]("inputs.TextAlign")
	register[inputs.ToolTipVariant]("inputs.ToolTipVariant")
	register[inputs.TruncationMode]("inputs.TruncationMode")
	register[files.FileDialogMode]("files.FileDialogMode")
	register[inputs.ChipSize]("inputs.ChipSize")
	register[inputs.CardVariant]("inputs.CardVariant")
	register[inputs.ChipVariant]("inputs.ChipVariant")
	register[inputs.Tone]("inputs.Tone")
	register[inputs.ChatVariant]("inputs.ChatVariant")
	register[inputs.KanbanVariant]("inputs.KanbanVariant")
	register[inputs.ComboVariant]("inputs.ComboVariant")
	register[inputs.ConditionVariant]("inputs.ConditionVariant")
	register[inputs.SelectableIndicator]("inputs.SelectableIndicator")
	register[inputs.NumberInputStyle]("inputs.NumberInputStyle")
	register[inputs.SelectableOrientation]("inputs.SelectableOrientation")
	register[inputs.RadioVariant]("inputs.RadioVariant")
	register[inputs.RowReorderMode]("inputs.RowReorderMode")
	register[inputs.RowSeparator]("inputs.RowSeparator")
	register[inputs.SelectableSize]("inputs.SelectableSize")
	register[inputs.SliderOrientation]("inputs.SliderOrientation")
	register[inputs.SliderTrackVariant]("inputs.SliderTrackVariant")
	register[inputs.SliderValueLabelDisplay]("inputs.SliderValueLabelDisplay")
	register[inputs.SortDir]("inputs.SortDir")
	register[inputs.TreeVariant]("inputs.TreeVariant")
	register[inputs.TimelineVariant]("inputs.TimelineVariant")
	register[inputs.PropertyGridDensity]("inputs.PropertyGridDensity")
	register[inputs.PaginationMode]("inputs.PaginationMode")
	register[graphs.ArrangeStrategy]("graphs.ArrangeStrategy")
	register[inputs.TreeCellBorder]("inputs.TreeCellBorder")
	register[inputs.AccordionVariant]("inputs.AccordionVariant")
	register[dialogs.DialogVariant]("dialogs.DialogVariant")
	register[inputs.WidgetColor]("inputs.WidgetColor")
	register[inputs.ButtonGroupLook]("inputs.ButtonGroupLook")
	register[selection.Mode]("selection.Mode")
	register[inputs.GanttBarKind]("inputs.GanttBarKind")
	register[inputs.GanttLook]("inputs.GanttLook")
	register[inputs.ShellNav]("inputs.ShellNav")
	register[inputs.ActionsOverflowMode]("inputs.ActionsOverflowMode")
	register[inputs.DrawOverlayVariant]("inputs.DrawOverlayVariant")
	register[inputs.OverlayTool]("inputs.OverlayTool")
	register[selection.Style]("selection.Style")
	register[theme.ButtonSize]("theme.ButtonSize")
	register[theme.ButtonVariant]("theme.ButtonVariant")
	register[theme.ContainerVariant]("theme.ContainerVariant")
	register[theme.FABSize]("theme.FABSize")
	register[theme.FABVariant]("theme.FABVariant")
	register[theme.TextInputSize]("theme.TextInputSize")
	register[theme.TextInputType]("theme.TextInputType")
	register[theme.TextInputVariant]("theme.TextInputVariant")
	register[theme.UITextStyleVariant]("theme.UITextStyleVariant")
	register[inputs.NotificationListVariant]("inputs.NotificationListVariant")
	register[inputs.NotificationListLayout]("inputs.NotificationListLayout")
	register[inputs.NoticeSurface]("inputs.NoticeSurface")
	register[inputs.NoticeSeverity]("inputs.NoticeSeverity")
	register[inputs.NoticeAnchor]("inputs.NoticeAnchor")
}
