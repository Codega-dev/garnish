package datasetio

import (
	"fmt"
	"strconv"
	"strings"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/inputs"
)

// timelineRegistryKey is the Go type an event-feed dataset target must
// resolve to — Timeline.SetSource(inputs.TimelineSource) is the only
// event-feed seam glimmer ships.
const timelineRegistryKey = "*inputs.Timeline"

// IsTimelineTarget reports whether ds is an event-feed query driving a
// Timeline rather than any rows/series sink.
func IsTimelineTarget(ds models.Dataset, reg *catalog.Registry, nodeType func(string) string) bool {
	if !ds.IsTimeline() {
		return false
	}
	e := reg.Get(nodeType(ds.Target))
	return e != nil && e.RegistryKey() == timelineRegistryKey
}

// emitTimelineBinding renders the wiring for a Timeline whose events come
// from a query: the source projects the spec's mapped fields, a
// TimelineAdapter turns each row's Record into a TimelineEvent — the mark
// row picking each event's icon and tone from the spec's value list — and
// SetSource binds it. The feed pumps the adapter off its own Update each
// frame, the way a board pumps its card adapter.
func emitTimelineBinding(ds models.Dataset, bc BindContext, srcVar, targetVar, dsVar, appear, watch string) (string, error) {
	if !ds.Timeline.HasLine() {
		return "", fmt.Errorf("databinding bind: timeline %q has neither an action nor a title field — pick one in the Bind step", ds.Target)
	}
	if ds.SourceFunc != nil {
		// A function-backed timeline projects the function's rows through the
		// same spec. There is no query source, so no Watch and no appear
		// wiring — the function owns its own state and the feed pumps the
		// adapter's Poll each frame from its Update.
		fn := ds.SourceFunc.Name + "()"
		if ds.SourceFunc.Recv != "" {
			recv := bc.RecvVar
			if recv == "" {
				recv = "recv"
			}
			fn = recv + "." + fn
		}
		return emitTimelineFuncBinding(ds, targetVar, fn), nil
	}
	fields := ds.Timeline.TimelineFields()
	quoted := make([]string, len(fields))
	for i, f := range fields {
		quoted[i] = strconv.Quote(f)
	}
	adapterVar := strings.TrimSuffix(srcVar, "Src") + "Events"
	var b strings.Builder
	fmt.Fprintf(&b, "\t%s := gqlsource.NewFromDataset(cfg.ServerURL, cfg.DataToken(), %s, gqlsource.FieldsFromNames([]string{%s}))\n",
		srcVar, dsVar, strings.Join(quoted, ", "))
	fmt.Fprintf(&b, "\t%s.SetAPIKeyFn(func() string { return appsettings.Load().DataToken() })\n", srcVar)
	fmt.Fprintf(&b, "\t%s.SetAuthFailFn(authstate.Fail)\n", srcVar)
	fmt.Fprintf(&b, "\t%s := gqlsource.NewTimelineAdapter(%s, %s)\n", adapterVar, srcVar, timelineSpecLiteral(*ds.Timeline))
	fmt.Fprintf(&b, "\t%s.SetSource(%s)\n", targetVar, adapterVar)
	fmt.Fprintf(&b, "\t%s.OnUpdate = %s.Poll\n", targetVar, adapterVar)
	b.WriteString(appear)
	b.WriteString(watch)
	return b.String(), nil
}

// emitTimelineFuncBinding renders a function-backed timeline: the target's
// events come from calling the chosen Go function (recv.Name() for a page
// method, Name() for a package function), projected through the same spec as
// a table timeline. There is no query source, so no Watch and no appear
// wiring.
func emitTimelineFuncBinding(ds models.Dataset, targetVar, fn string) string {
	base := catalog.VarName(ds.Target)
	adapterVar := base + "Events"
	var b strings.Builder
	fmt.Fprintf(&b, "\t%s := gqlsource.NewTimelineAdapter(%s, %s)\n", adapterVar, fn, timelineSpecLiteral(*ds.Timeline))
	fmt.Fprintf(&b, "\t%s.SetSource(%s)\n", targetVar, adapterVar)
	fmt.Fprintf(&b, "\t%s.OnUpdate = %s.Poll\n", targetVar, adapterVar)
	return b.String()
}

// timelineSpecLiteral renders a `models.TimelineSpec{…}` value — the shape
// the dataset var carries and the adapter takes. Empty slots are omitted;
// the parser tolerates their absence. A mark renders as its value, icon and
// tone; Color is never authored, so it never renders.
func timelineSpecLiteral(s models.TimelineSpec) string {
	var f []string
	add := func(name, v string) {
		if v != "" {
			f = append(f, fmt.Sprintf("%s: %s", name, strconv.Quote(v)))
		}
	}
	add("ActorField", s.ActorField)
	add("ActionField", s.ActionField)
	add("TargetField", s.TargetField)
	add("TitleField", s.TitleField)
	add("BodyField", s.BodyField)
	add("TimeField", s.TimeField)
	add("MarkField", s.MarkField)
	if len(s.Marks) > 0 {
		parts := make([]string, len(s.Marks))
		for i, m := range s.Marks {
			parts[i] = emitValueIconValue(m)
		}
		f = append(f, "Marks: []inputs.ValueIcon{"+strings.Join(parts, ", ")+"}")
	}
	return "models.TimelineSpec{" + strings.Join(f, ", ") + "}"
}

// emitValueIconValue renders one `inputs.ValueIcon{…}` mark literal: the
// value, the icon and the tone. A neutral tone is omitted — it is the zero
// value; Color is never rendered, a mark's colour is its tone.
func emitValueIconValue(v inputs.ValueIcon) string {
	var f []string
	f = append(f, "Value: "+strconv.Quote(v.Value))
	if v.Icon != "" {
		f = append(f, "Icon: "+strconv.Quote(v.Icon))
	}
	if v.Tone != inputs.ToneNeutral {
		f = append(f, "Tone: inputs.ParseTone("+strconv.Quote(v.Tone.String())+")")
	}
	return "{" + strings.Join(f, ", ") + "}"
}