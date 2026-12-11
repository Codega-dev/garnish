package cards

import (
	"context"
	"fmt"
	"strings"
	"time"

	"example.com/garnish/app/labelfeed"
	"example.com/garnish/app/tickets"
)

func init() {
	tickets.Register(tickets.Spec{
		Kind: "labels",
		View: "labels",
		New:  func() tickets.View { return NewLabelTicketPanel() },
	})
}

// LabelTicketPanel renders a Labels ticket through ReviewPanel: the
// adjudicating question up top, the rival sub-line, verbatim premise and
// hypothesis, and one button per verdict class plus Drop. Before it
// existed labels fell back to BaseTicket (title, description, key list):
// no question, no context faces, no actions — the blank-looking ticket
// from the report.
//
// Text-tier labels never stage a picture: no live widget can stage a
// premise and no png captures one (see app/labelfeed/doc.go), so the
// question plus verbatim context IS the full rendering, not a degraded
// one.
//
// It is push-only for rows and fetch-on-id for typed selections: SetRow
// renders a pushed anchor row with no query, SetRecordID fetches the full
// row through labelfeed. Either tolerates absence by clearing or by an
// honest empty state, never a "?" question over a blank.
//
// **invariant:** verdict presses never block the UI thread — feed calls
// run in a goroutine and re-render on completion, and a selection that
// moved on discards the late result.
type LabelTicketPanel struct {
	*ReviewPanel
	rowID  string
	ticket LabelTicket
	feed   func() labelfeed.Feed
}

var _ tickets.View = (*LabelTicketPanel)(nil)

// NewLabelTicketPanel constructs an empty view. The feed resolves lazily
// per action (labelfeed.FromAppSettings) so tests can substitute a fake.
func NewLabelTicketPanel() *LabelTicketPanel {
	return &LabelTicketPanel{ReviewPanel: NewReviewPanel(), feed: labelfeed.FromAppSettings}
}

// SetRow renders a pushed anchor row with no query. Nil clears.
func (p *LabelTicketPanel) SetRow(row map[string]any) {
	if row == nil {
		p.clear()
		return
	}
	id, _ := row["id"].(string)
	p.render(LabelTicketFromRow(row), id)
}

// SetRecordID fetches the full row for a typed selection (the host calls
// this because View is set); "" clears. The fetch runs off-thread; a
// selection that moved on discards the late result.
func (p *LabelTicketPanel) SetRecordID(id string) {
	if id == "" {
		p.clear()
		return
	}
	p.rowID = id
	feed := p.feed()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		l, ok, err := feed.Fetch(ctx, id)
		if err != nil {
			p.fail(fmt.Sprintf("reading label: %v", err))
			return
		}
		if !ok {
			p.fail("label resolves null — falling back to the pushed row")
			return
		}
		if p.rowID != id {
			return
		}
		p.render(labelTicketFromLabel(l), id)
		p.Repaint()
	}()
}

// labelTicketFromLabel converts a fetched feed row to view input: rivals
// become the options, premise/hypothesis the contexts.
func labelTicketFromLabel(l labelfeed.Label) LabelTicket {
	conf := ""
	if l.Confidence > 0 {
		conf = fmt.Sprintf("%d%%", int(100*l.Confidence+0.5))
	}
	return LabelTicket{
		ID:       l.ID,
		State:    l.State,
		Question: l.Question(),
		ContextA: l.Premise,
		ContextB: l.Hypothesis,
		OptionA:  l.Stored,
		OptionB:  l.Model,
		Stratum:  l.Stratum,
		Scorer:   l.Scorer,
		Conf:     conf,
	}
}

// render paints one ticket: question, rivals, verbatim context, and —
// only for undecided rows with a real pair — the verdict buttons.
func (p *LabelTicketPanel) render(t LabelTicket, id string) {
	p.rowID = id
	p.ticket = t
	if strings.TrimSpace(t.QuestionText()) == "" || (t.ContextA == "" && t.ContextB == "" && t.OptionA == "" && t.OptionB == "") {
		p.SetFinding("No label content to judge.", "", "")
		p.HidePremise()
		p.SetEvidence(nil)
		p.SetActions(nil)
		p.Repaint()
		return
	}
	p.SetLabelTicket(t)
	if p.actionsOpen(t) {
		classes := append([]string(nil), labelfeed.ClassNames...)
		p.SetLabelActions(func(class string) { p.pick(t, id, class) }, func() { p.drop(id) }, classes)
	} else {
		p.SetActions(nil)
	}
	p.Repaint()
}

// actionsOpen reports whether the ticket still awaits judgment: a real
// pair plus an empty state (pushed anchor, assumed actionable) or
// detected. Settled rows render read-only — the votes line already
// carries the workflow position.
func (p *LabelTicketPanel) actionsOpen(t LabelTicket) bool {
	if strings.TrimSpace(t.OptionA) == "" || strings.TrimSpace(t.OptionB) == "" {
		return false
	}
	st := strings.ToLower(strings.TrimSpace(t.State))
	return st == "" || st == labelfeed.StateDetected
}

// clear empties every face, so a hidden view never keeps a stale ticket
// (the View invariant the host relies on).
func (p *LabelTicketPanel) clear() {
	p.rowID = ""
	p.ticket = LabelTicket{}
	p.SetFinding("", "", "")
	p.HidePremise()
	p.SetEvidence(nil)
	p.SetActions(nil)
	if p.alert != nil {
		p.alert.Hide()
	}
	p.Repaint()
}

// fail surfaces a fetch or verdict error on the alert without touching
// the faces underneath.
func (p *LabelTicketPanel) fail(msg string) {
	if p.alert != nil {
		p.alert.ShowError(msg)
	}
	p.Repaint()
}

// pick maps a pressed class button to its verdict: the stored rival keeps,
// the model rival relabels, any other class relabels by index. Unknown
// classes never reach the feed.
func (p *LabelTicketPanel) pick(t LabelTicket, id, class string) {
	action, idx := verdictFor(t, class)
	if action == "" {
		p.fail(fmt.Sprintf("unknown class %q", class))
		return
	}
	p.act(id, func(feed labelfeed.Feed, ctx context.Context) error {
		if action == "relabel-index" {
			return feed.RelabelTo(ctx, id, idx)
		}
		return feed.Decide(ctx, id, action)
	})
}

// drop records a malformed verdict.
func (p *LabelTicketPanel) drop(id string) {
	p.act(id, func(feed labelfeed.Feed, ctx context.Context) error {
		return feed.Decide(ctx, id, "drop")
	})
}

// act runs one verdict off-thread, then re-fetches the row: the ticket
// left detected, so its faces (and buttons) must follow. Errors surface
// on the alert; the row underneath stays put.
func (p *LabelTicketPanel) act(id string, call func(labelfeed.Feed, context.Context) error) {
	feed := p.feed()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		if err := call(feed, ctx); err != nil {
			p.fail(err.Error())
			return
		}
		p.SetRecordID(id)
	}()
}

// verdictFor maps a pressed class to its feed call: "stored"/"model" name
// the rivals, anything else is a relabel by class index ("relabel-index").
// Empty means unknown — never call the feed.
func verdictFor(t LabelTicket, class string) (action string, idx int) {
	if class != "" && strings.EqualFold(class, t.OptionA) {
		return "stored", -1
	}
	if class != "" && strings.EqualFold(class, t.OptionB) {
		return "model", -1
	}
	if idx := labelfeed.ClassIndex(class); idx >= 0 {
		return "relabel-index", idx
	}
	return "", -1
}
