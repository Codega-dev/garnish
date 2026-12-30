package servedpage

import (
	"encoding/json"
	"maps"
	"math"
	"slices"

	"github.com/ricochet2200/glimmer/charts"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
)

// A List whose Target is a chart of points draws a point for each of its rows: the chart's
// column properties (X, ColorBy, LabelBy) name columns of the rows. It is read to its end
// in windows and drawn once.
//
// Its columns have "selected" besides, how many points are, and a list in a container with
// Of has a card for each of those.

// plotWindow is how many points are asked for at a time.
const plotWindow = 5000

// plot reads the points of it, after those it has, and draws them all. When the rows are
// those of another Version by then, it starts again.
func (s *scope) plot(it *list, chart *charts.Scatter3D, had []Row, version string) {
	if len(had) == 0 {
		it.asking++
	}
	it.window("", len(had), plotWindow, func(a Answer, err error) {
		if err != nil {
			return // the old points are better than none
		}
		if len(had) > 0 && a.Version != version {
			s.plot(it, chart, nil, "")
			return
		}
		rows := append(had, a.Rows...)
		if len(a.Rows) > 0 && a.Total != nil && len(rows) < *a.Total {
			s.plot(it, chart, rows, a.Version)
			return
		}
		it.points = rows
		chart.SetMarkers()
		chart.SetFrames(frame(it.Target, rows, chart.X, chart.Y, chart.Z, chart.ColorBy, chart.SizeBy, chart.LabelBy, chart.DetailBy))
		s.picked(it)
	})
}

// frame has these columns of rows. One is numbers where the first value in it is.
func frame(name string, rows []Row, names ...string) data.Frame {
	var fields []data.Field
	slices.Sort(names)
	for _, column := range slices.Compact(names) {
		if column == "" {
			continue
		}
		value := func(r Row) any {
			switch column {
			case "key":
				return r.Key
			case "label":
				return r.Label
			case "detail":
				return r.Detail
			}
			return r.Record[column]
		}
		at := slices.IndexFunc(rows, func(r Row) bool { return value(r) != nil })
		if at < 0 {
			continue
		}
		if _, isNumber := value(rows[at]).(float64); isNumber {
			numbers := make([]float64, len(rows))
			for i, r := range rows {
				n, ok := value(r).(float64)
				if !ok {
					n = math.NaN()
				}
				numbers[i] = n
			}
			fields = append(fields, data.NumberField(column, numbers))
			continue
		}
		words := make([]string, len(rows))
		for i, r := range rows {
			words[i] = text(value(r))
		}
		fields = append(fields, data.StringField(column, words))
	}
	return data.NewFrame(name, fields...)
}

// picked tells of the points of it that are selected now.
func (s *scope) picked(it *list) {
	if s.over() {
		return
	}
	n := len(it.at.(*charts.Scatter3D).Selected())
	if columns := s.answered[it.Target]; columns != nil {
		columns["selected"] = n
	}
	s.showOnly(it.Target, map[string]any{"selected": n})
	for _, l := range s.lists {
		if l.Of == it.Target && l.bound {
			s.askAgain(l)
		}
	}
}

// selection is a window of the rows whose points are selected in the chart called id.
func (s *scope) selection(id string, offset, limit int) json.RawMessage {
	var rows []Row
	total := 0
	if it := s.list(id); it != nil {
		if chart, ok := it.at.(*charts.Scatter3D); ok {
			all := chart.Selected()
			total = len(all)
			part := all[min(offset, total):]
			if limit > 0 {
				part = part[:min(limit, len(part))]
			}
			for _, i := range part {
				rows = append(rows, it.points[i])
			}
		}
	}
	raw, err := json.Marshal(map[string]any{"rows": rows, "total": total})
	if err != nil {
		return json.RawMessage(`{}`) // it was JSON before
	}
	return raw
}

// plotCommands are the page's commands for a chart of points, whose id is "list".
var plotCommands = map[string]func(s *scope, it *list, chart *charts.Scatter3D, args Args){
	// unselect takes the point of the row "key" out of the selection, without one all.
	"unselect": func(_ *scope, it *list, chart *charts.Scatter3D, args Args) {
		key := args.Text("key")
		chart.Select(slices.DeleteFunc(chart.Selected(), func(i int) bool { return key == "" || it.points[i].Key == key }))
	},
	// mark puts a sphere with a "label" at "x", "y", "z" with "radius", selects the points in it that
	// are shown, and goes there. Without a place it takes the sphere away.
	"mark": func(_ *scope, _ *list, chart *charts.Scatter3D, args Args) {
		n := map[string]float64{}
		for _, name := range []string{"x", "y", "z", "radius"} {
			if v, ok := args[name].(float64); ok {
				n[name] = v
			}
		}
		if len(n) < 4 {
			chart.SetMarkers()
			return
		}
		x, y, z, radius := n["x"], n["y"], n["z"], n["radius"]
		chart.SetMarkers(charts.SphereMarker{X: x, Y: y, Z: z, Radius: radius, Label: args.Text("label")})
		chart.Select(slices.DeleteFunc(chart.RowsWithin(x, y, z, radius), func(i int) bool {
			p, _ := chart.Point(i)
			return chart.GroupHidden(p.Group)
		}))
		const room = 1.6 // so that what lies round it is seen too
		chart.FocusOn(x, y, z, radius*room)
	},
	// overview shows all points again.
	"overview": func(_ *scope, _ *list, chart *charts.Scatter3D, _ Args) { chart.ResetView() },
}

func init() {
	for name := range maps.Keys(plotCommands) {
		pageCommands[name] = true
	}
}

// plotCommand runs one of plotCommands, and reports whether name is.
func (s *scope) plotCommand(name string, args Args) bool {
	do := plotCommands[name]
	if do == nil {
		return false
	}
	if it := s.list(args.Text("list")); it != nil {
		if chart, ok := it.at.(*charts.Scatter3D); ok {
			do(s, it, chart, args)
		}
	}
	return true
}

func isPlot(w core.Widget) bool { _, ok := w.(*charts.Scatter3D); return ok }
