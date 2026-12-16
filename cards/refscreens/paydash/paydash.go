package paydash

import (
	"fmt"
	"math"
	"time"

	"github.com/ricochet2200/glimmer/charts"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
)

// Paydash is the payments dashboard home page: its child tree is declared in
// paydash.glimmer.go, its charts and lists read the sample data below.
//
// **invariant:** NewPaydash always returns a fully built page; Build (which
// binds data) has run, so a caller never sees an empty tree.
type Paydash struct {
	*core.BaseWidget

	single bool // the comparison box says "No comparison": charts draw the current period only
}

// NewPaydash builds the page. Nullary, so the designer canvas can construct it.
func NewPaydash() *Paydash {
	p := &Paydash{BaseWidget: core.NewBaseWidget("paydash")}
	p.Build()
	return p
}

// sampleDay is the "today" of the sample data: midnight, local time.
var sampleDay = time.Date(2026, 11, 24, 0, 0, 0, 0, time.Local)

// wave is a deterministic, noisy, daily-seasonal signal in [lo, hi]: a base
// day-curve (quiet at night, busy mid-day) plus a hash-noise term, so a chart
// of it looks like real payment traffic without any random seed to drift.
func wave(i int, perDay int, lo, hi float64, salt int) float64 {
	phase := float64(i%perDay) / float64(perDay)
	day := 0.5 - 0.5*math.Cos(2*math.Pi*(phase-0.15))
	h := uint32(i*2654435761+salt*40503) ^ 0x9e3779b9
	h ^= h >> 15
	h *= 2246822519
	h ^= h >> 13
	noise := float64(h%1000)/1000.0 - 0.5
	v := 0.15 + 0.7*day + 0.28*noise
	if v < 0.02 {
		v = 0.02
	}
	return lo + (hi-lo)*v
}

// series builds n points starting at start, step apart, from wave.
func series(start time.Time, step time.Duration, n, perDay int, lo, hi float64, salt int, shift time.Duration) ([]time.Time, []float64) {
	ts := make([]time.Time, n)
	vs := make([]float64, n)
	for i := 0; i < n; i++ {
		ts[i] = start.Add(time.Duration(i)*step + shift)
		vs[i] = math.Round(wave(i, perDay, lo, hi, salt)*100) / 100
	}
	return ts, vs
}

// cumulative turns per-bucket volumes into a running total.
func cumulative(v []float64) []float64 {
	out := make([]float64, len(v))
	sum := 0.0
	for i, x := range v {
		sum += x
		out[i] = math.Round(sum*100) / 100
	}
	return out
}

// TodayFrames is the hero chart: today's running gross volume (15-minute
// buckets up to 2:30 PM) against yesterday's whole day, shifted forward 24h so
// both lines share one time axis.
func (p *Paydash) TodayFrames() data.FrameSource {
	tt, tv := series(sampleDay, 15*time.Minute, 59, 96, 8, 180, 1, 0)
	yt, yv := series(sampleDay.Add(-24*time.Hour), 15*time.Minute, 96, 96, 8, 190, 2, 24*time.Hour)
	return data.StaticFrames(
		data.NewFrame("Today", data.TimeField("time", tt), data.NumberField("value", cumulative(tv))),
		data.NewFrame("Yesterday", data.TimeField("time", yt), data.NumberField("value", cumulative(yv))),
	)
}

// periodFrames is one metric card's chart: the last 7 days hourly (168
// points) against the previous 7 days drawn over the same axis.
func periodFrames(lo, hi float64, salt int, single bool) data.FrameSource {
	start := sampleDay.Add(-7 * 24 * time.Hour)
	ct, cv := series(start, time.Hour, 168, 24, lo, hi, salt, 0)
	cur := data.NewFrame("Current period", data.TimeField("time", ct), data.NumberField("value", cv))
	if single {
		return data.StaticFrames(cur)
	}
	pt, pv := series(start.Add(-7*24*time.Hour), time.Hour, 168, 24, lo*0.9, hi*0.95, salt+7, 7*24*time.Hour)
	return data.StaticFrames(cur, data.NewFrame("Previous period", data.TimeField("time", pt), data.NumberField("value", pv)))
}

// GrossFrames feeds the Gross volume card.
func (p *Paydash) GrossFrames() data.FrameSource { return periodFrames(180, 3400, 11, p.single) }

// NetFrames feeds the Net volume card.
func (p *Paydash) NetFrames() data.FrameSource { return periodFrames(160, 3150, 23, p.single) }

// CustomerFrames feeds the New customers card: daily counts, two series.
func (p *Paydash) CustomerFrames() data.FrameSource {
	start := sampleDay.Add(-7 * 24 * time.Hour)
	cur := []float64{22, 31, 27, 29, 24, 18, 32}
	prev := []float64{27, 26, 30, 28, 29, 21, 33}
	ct := make([]time.Time, 7)
	for i := range ct {
		ct[i] = start.Add(time.Duration(i) * 24 * time.Hour)
	}
	current := data.NewFrame("Current period", data.TimeField("time", ct), data.NumberField("value", cur))
	if p.single {
		return data.StaticFrames(current)
	}
	return data.StaticFrames(current, data.NewFrame("Previous period", data.TimeField("time", ct), data.NumberField("value", prev)))
}

// MethodFrames feeds the Payment methods card: volume by method.
func (p *Paydash) MethodFrames() data.FrameSource {
	return data.StaticFrames(data.NewFrame("Volume",
		data.StringField("method", []string{"Card", "Wallet", "Bank debit", "Transfer", "Other"}),
		data.NumberField("value", []float64{26120, 9840, 3105, 1420, 723})))
}

// failure is one failed payment in the Failed payments card.
type failure struct {
	ID, Amount, Reason, Customer string
}

var sampleFailures = []failure{
	{"py_3Q1", "$128.00", "Card declined", "mira.okafor@example.com"},
	{"py_3Q2", "$54.90", "Insufficient funds", "j.lindqvist@example.com"},
	{"py_3Q3", "$310.00", "Expired card", "billing@harborlane.example"},
	{"py_3Q4", "$19.00", "Incorrect CVC", "tomas.rey@example.com"},
	{"py_3Q5", "$742.25", "Fraud suspected", "ops@brightwave.example"},
}

// FailedSource is the "Function Call" source the Failed payments list binds to.
func (p *Paydash) FailedSource() inputs.DataSource {
	return &inputs.SliceSource[failure]{
		Items: sampleFailures,
		Key:   func(r failure) inputs.RowKey { return inputs.RowKey(r.ID) },
		Row: func(r failure) inputs.Row {
			return inputs.Row{
				Key:    inputs.RowKey(r.ID),
				Label:  r.Amount,
				Texts:  []string{r.Amount, r.Reason, r.Customer},
				Record: map[string]any{"id": r.ID, "amount": r.Amount, "reason": r.Reason, "customer": r.Customer},
			}
		},
	}
}

// FailedSourceColumns is the design-time column menu for FailedSource.
func (p *Paydash) FailedSourceColumns() []inputs.TreeColumn {
	return []inputs.TreeColumn{{Title: "Amount", Field: "amount"}, {Title: "Reason", Field: "reason"}, {Title: "Customer", Field: "customer"}}
}

// spender is one ranked customer in the Top customers card.
type spender struct {
	Rank     int
	Customer string
	Spend    string
}

var sampleSpenders = []spender{
	{1, "Harbor Lane Coffee", "$8,420.50"},
	{2, "Brightwave Studio", "$6,115.00"},
	{3, "Mira Okafor", "$4,880.25"},
	{4, "Northwind Supply", "$3,902.75"},
	{5, "Tomas Rey", "$2,744.10"},
	{6, "Lindqvist & Co", "$1,968.00"},
}

// SpendersSource is the "Function Call" source the Top customers table binds to.
func (p *Paydash) SpendersSource() inputs.DataSource {
	return &inputs.SliceSource[spender]{
		Items: sampleSpenders,
		Key:   func(r spender) inputs.RowKey { return inputs.RowKey(fmt.Sprint(r.Rank)) },
		Row: func(r spender) inputs.Row {
			return inputs.Row{
				Key:    inputs.RowKey(fmt.Sprint(r.Rank)),
				Label:  fmt.Sprint(r.Rank),
				Texts:  []string{fmt.Sprint(r.Rank), r.Customer, r.Spend},
				Record: map[string]any{"rank": fmt.Sprint(r.Rank), "customer": r.Customer, "spend": r.Spend},
			}
		},
	}
}

// SpendersSourceColumns is the design-time column menu the binding wizard
// offers for SpendersSource.
func (p *Paydash) SpendersSourceColumns() []inputs.TreeColumn {
	return []inputs.TreeColumn{
		{Title: "#", Field: "rank"},
		{Title: "Customer", Field: "customer"},
		{Title: "Spend", Field: "spend"},
	}
}

// setComparison redraws the three period charts with or without the previous
// period, following the comparison box.
func (p *Paydash) setComparison(ev inputs.ComboChangeEvent) {
	p.single = ev.Value == "No comparison"
	for id, src := range map[string]data.FrameSource{
		"paydash-card-gross-chart":     p.GrossFrames(),
		"paydash-card-net-chart":       p.NetFrames(),
		"paydash-card-customers-chart": p.CustomerFrames(),
	} {
		if c, ok := core.FindByID(p, id).(*charts.Chart); ok {
			c.SetSource(src)
		}
	}
}

// toggleTestMode shows the orange test-data banner while the top-bar switch is on.
func (p *Paydash) toggleTestMode(active int) {
	if b, ok := core.FindByID(p, "paydash-banner").(*inputs.Container); ok {
		b.SetVisible(active == 1)
	}
}

// toggleRange shows or hides the date-range picker row under the top bar.
func (p *Paydash) toggleRange() {
	if r, ok := core.FindByID(p, "paydash-range-row").(*inputs.Container); ok {
		r.SetVisible(!r.IsVisible())
	}
}
