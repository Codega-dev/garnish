package gqlsource

import (
	"context"
	"math"
	"sort"
	"sync"
	"time"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/numfmt"
)

// FrameSource presents the codegen `<series>Series(...)` field as a
// data.FrameSource, which is what the Chart widget binds to.
//
// Its reason to exist beyond the plain SeriesSource is multi-aggregate
// buckets. A mean±σ band is unrecoverable once the server has collapsed each
// bucket to one number, so an honest error band on server-bucketed data needs
// the spread requested alongside the mean. SeriesQuery.Aggregates asks for
// that; this source answers it by issuing one query per aggregate and merging
// the responses on the bucket timestamp, which works against today's server
// with no schema change. When the server grows a native multi-aggregate field,
// only runFrames changes — the frame shape it produces is already the target.
//
// A per-aggregate query that fails is dropped rather than failing the whole
// request: a server that does not know "stddev" should still draw the mean,
// with the band simply absent. Degrading to less information beats degrading
// to none.
//
// **invariant:** every frame this source returns has a "time" column in
// ascending order, and one numeric column per aggregate that answered, named
// by that aggregate's wire text.
type FrameSource struct {
	series *SeriesSource
	unit   string
	format numfmt.Format

	mu      sync.Mutex
	pending []pendingFrameResult
	changes core.Publisher[data.Change[data.Frame]]
	unsub   func()
}

type pendingFrameResult struct {
	done   func([]data.Frame, error)
	frames []data.Frame
	err    error
}

// FrameConfig configures a FrameSource. Unit is the display unit the value
// columns carry ("%", "ms", "bytes"), which is what lets an axis label read
// "1.5 GB" instead of "1610612736". Format, Decimals and FromFraction are the
// author's number format, empty meaning the unit's own formatting is kept.
type FrameConfig struct {
	SeriesConfig
	Unit         string
	Format       string
	Decimals     int
	FromFraction bool
}

// NewFrameSource builds a FrameSource from cfg.
func NewFrameSource(cfg FrameConfig) *FrameSource {
	f := &FrameSource{
		series: NewSeriesSource(cfg.SeriesConfig),
		unit:   cfg.Unit,
		format: numfmt.Format{
			Kind:         numfmt.ParseKind(cfg.Format),
			Decimals:     cfg.Decimals,
			FromFraction: cfg.FromFraction,
		},
	}
	f.unsub = f.series.Changes().Subscribe(func(data.Change[float64]) {
		f.changes.Publish(data.Change[data.Frame]{Kind: data.ChangeReload})
	})
	return f
}

// Changes implements data.Source[data.Frame].
func (f *FrameSource) Changes() *core.Publisher[data.Change[data.Frame]] { return &f.changes }

// QueryFrames implements data.FrameSource. Asynchronous — done fires once the
// round trips complete, marshalled onto the UI goroutine via Poll.
func (f *FrameSource) QueryFrames(q data.SeriesQuery, done func([]data.Frame, error)) {
	if done == nil {
		return
	}
	go func() {
		frames, err := f.runFrames(context.Background(), q)
		f.mu.Lock()
		f.pending = append(f.pending, pendingFrameResult{done: done, frames: frames, err: err})
		f.mu.Unlock()
	}()
}

// Poll satisfies data.Poller, draining results onto the UI goroutine.
func (f *FrameSource) Poll() {
	f.mu.Lock()
	pending := f.pending
	f.pending = f.pending[:0]
	f.mu.Unlock()
	for _, p := range pending {
		p.done(p.frames, p.err)
	}
}

// runFrames issues the queries and merges them into one frame per group key.
func (f *FrameSource) runFrames(ctx context.Context, q data.SeriesQuery) ([]data.Frame, error) {
	aggs := q.Aggregates
	if len(aggs) == 0 {
		res, err := f.series.runQuery(ctx, q)
		if err != nil {
			return nil, err
		}
		frames := data.FramesFromSeries(res, q.ValueName())
		for i := range frames {
			frames[i] = f.annotate(frames[i], q)
		}
		return frames, nil
	}

	// One round trip per aggregate. They are independent, so they run
	// concurrently and the wall-clock cost is one query, not N.
	type result struct {
		agg data.AggregateKind
		res map[string][]data.SeriesPoint[float64]
		err error
	}
	out := make([]result, len(aggs))
	var wg sync.WaitGroup
	for i, a := range aggs {
		wg.Add(1)
		go func(i int, a data.AggregateKind) {
			defer wg.Done()
			sub := q
			sub.Aggregate = a
			sub.Aggregates = nil
			res, err := f.series.runQuery(ctx, sub)
			out[i] = result{agg: a, res: res, err: err}
		}(i, a)
	}
	wg.Wait()

	// The first aggregate is the primary: if it failed there is nothing to
	// draw, so that error is the request's error.
	if out[0].err != nil {
		return nil, out[0].err
	}
	merged := mergeAggregates(out[0].res, out[0].agg)
	for _, r := range out[1:] {
		if r.err != nil {
			continue // a supplementary aggregate the server declined
		}
		addAggregate(merged, r.res, r.agg)
	}
	return f.finish(merged, q), nil
}

// bucketRows is one group's merged buckets, keyed by timestamp so several
// aggregates of the same bucket land in the same row.
type bucketRows struct {
	order []time.Time
	rows  map[time.Time]map[string]float64
}

// mergeAggregates seeds the merge from the primary aggregate's response.
func mergeAggregates(res map[string][]data.SeriesPoint[float64], agg data.AggregateKind) map[string]*bucketRows {
	out := make(map[string]*bucketRows, len(res))
	name := agg.Wire()
	for key, pts := range res {
		br := &bucketRows{rows: make(map[time.Time]map[string]float64, len(pts))}
		for _, p := range pts {
			if _, seen := br.rows[p.T]; !seen {
				br.order = append(br.order, p.T)
				br.rows[p.T] = map[string]float64{}
			}
			br.rows[p.T][name] = p.V
		}
		out[key] = br
	}
	return out
}

// addAggregate folds a supplementary response into the merge. A bucket the
// primary aggregate did not report is ignored rather than introducing a row
// with no value — the primary defines which buckets exist.
func addAggregate(merged map[string]*bucketRows, res map[string][]data.SeriesPoint[float64], agg data.AggregateKind) {
	name := agg.Wire()
	for key, pts := range res {
		br, ok := merged[key]
		if !ok {
			continue
		}
		for _, p := range pts {
			if row, ok := br.rows[p.T]; ok {
				row[name] = p.V
			}
		}
	}
}

// finish turns the merged buckets into frames.
func (f *FrameSource) finish(merged map[string]*bucketRows, q data.SeriesQuery) []data.Frame {
	keys := make([]string, 0, len(merged))
	for k := range merged {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	// Every frame carries the same aggregate columns so a layer's channel
	// bindings resolve identically across groups.
	cols := make([]string, 0, len(q.Aggregates))
	for _, a := range q.Aggregates {
		cols = append(cols, a.Wire())
	}

	frames := make([]data.Frame, 0, len(keys))
	for _, key := range keys {
		br := merged[key]
		sort.Slice(br.order, func(i, j int) bool { return br.order[i].Before(br.order[j]) })

		times := make([]time.Time, len(br.order))
		vals := make([][]float64, len(cols))
		for i := range vals {
			vals[i] = make([]float64, len(br.order))
		}
		for i, t := range br.order {
			times[i] = t
			row := br.rows[t]
			for c, name := range cols {
				v, ok := row[name]
				if !ok {
					// A bucket the supplementary aggregate did not answer for
					// is a hole, not a zero.
					v = math.NaN()
				}
				vals[c][i] = v
			}
		}

		name := key
		if name == "" {
			name = q.ValueName()
		}
		fr := data.NewFrame(name, data.TimeField("time", times))
		for c, colName := range cols {
			// Only the value-shaped aggregates carry the series' unit; a
			// count is a count whatever the observations were measured in.
			field := valueField(colName, vals[c], q.Aggregates[c] == data.AggCount, f.unit, f.format)
			if c == 0 {
				field = field.WithLabel(name)
			}
			fr.AddField(field)
		}
		frames = append(frames, f.annotate(fr, q))
	}
	return frames
}

// valueField builds one numeric frame column. The series' unit rides every
// value-shaped aggregate and never a count; the author's number format rides
// every column, counts included, whenever it is not Auto.
func valueField(name string, vals []float64, isCount bool, unit string, nf numfmt.Format) data.Field {
	field := data.NumberField(name, vals)
	if !isCount {
		field = field.WithUnit(unit)
	}
	if nf.Kind != numfmt.KindAuto {
		field = field.WithFormat(nf)
	}
	return field
}

// annotate records the aggregation the frame was built at, so a chart's
// readout can honestly say "grouped by 1h" rather than implying the samples
// are raw.
func (f *FrameSource) annotate(fr data.Frame, q data.SeriesQuery) data.Frame {
	if q.Bucket > 0 {
		fr = fr.WithMeta("bucket", q.Bucket)
	}
	return fr
}

// PrimaryValueColumn is the frame column a chart's value channel should bind
// to for a multi-aggregate query — the first aggregate requested.
func PrimaryValueColumn(q data.SeriesQuery) string {
	if len(q.Aggregates) > 0 {
		return q.Aggregates[0].Wire()
	}
	return q.ValueName()
}

// Compile-time assertions.
var (
	_ data.FrameSource = (*FrameSource)(nil)
	_ data.Poller      = (*FrameSource)(nil)
)
