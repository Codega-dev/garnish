package cards

import (
	"strings"

	"example.com/garnish/app/databinding"
	"example.com/garnish/app/server/gqlsource"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// LabelTicket is a Labels ticket reduced to what the review panel renders:
// the question, the rival answers, and the verbatim context. It is the
// v2-generalized shape from mci/train/specs/labels-tickets.md — every
// training family fills Question/ContextA/ContextB/Options, and the panel
// never learns what a family is.
//
// v1 fallback: rows filed before the v2 columns existed carry the same
// matter under premise/hypothesis/storedLabel/modelLabel, and every reader
// here prefers v2 with fallback to v1, never the reverse.
type LabelTicket struct {
	ID       string
	State    string
	Question string
	ContextA string
	ContextB string
	OptionA  string
	OptionB  string
	OptionC  string
	Stratum  string
	Scorer   string
	Conf     string
}

// QuestionText is the headline: the stored question, or the derived
// rival-naming question when the filer left it empty. Either way the first
// line a reviewer reads names both options.
func (t LabelTicket) QuestionText() string {
	if q := strings.TrimSpace(t.Question); q != "" {
		return q
	}
	a, b := strings.TrimSpace(t.OptionA), strings.TrimSpace(t.OptionB)
	if a == "" {
		a = "?"
	}
	if b == "" {
		b = "?"
	}
	return "Which is right: " + a + " or " + b + "?"
}

// RivalLine is the sub-line: what each side says, with confidence when the
// scorer reported one. It answers "says who" under the question.
func (t LabelTicket) RivalLine() string {
	a, b := strings.TrimSpace(t.OptionA), strings.TrimSpace(t.OptionB)
	line := "Stored says " + orUnknown(a) + " · model says " + orUnknown(b)
	if c := strings.TrimSpace(t.Conf); c != "" {
		line += " (" + c + ")"
	}
	return line
}

func orUnknown(s string) string {
	if s == "" {
		return "?"
	}
	return s
}

// LabelTicketFromRow reads a labels-ticket row off the record: v2 columns
// first, v1 premise/hypothesis/storedLabel/modelLabel as fallback. A stale
// copy of a typed column inside data never wins — the columns are the
// record.
func LabelTicketFromRow(row map[string]any) LabelTicket {
	str := func(key, fallback string) string {
		if s := databinding.AsString(gqlsource.RecordValue(row, key)); s != "" {
			return s
		}
		return databinding.AsString(gqlsource.RecordValue(row, fallback))
	}
	return LabelTicket{
		ID:       databinding.AsString(gqlsource.RecordValue(row, "id")),
		State:    databinding.AsString(gqlsource.RecordValue(row, "state.name")),
		Question: databinding.AsString(gqlsource.RecordValue(row, "question")),
		ContextA: str("contextA", "premise"),
		ContextB: str("contextB", "hypothesis"),
		OptionA:  str("optionA", "storedLabel"),
		OptionB:  str("optionB", "modelLabel"),
		OptionC:  databinding.AsString(gqlsource.RecordValue(row, "optionC")),
		Stratum:  databinding.AsString(gqlsource.RecordValue(row, "stratum")),
		Scorer:   databinding.AsString(gqlsource.RecordValue(row, "scorer")),
		Conf:     databinding.AsString(gqlsource.RecordValue(row, "confidence")),
	}
}

// SetLabelTicket fills every panel face from a Labels ticket: headline gets
// the question, sub-line the rivals, status the workflow position, premise
// label the primary context, and the evidence slot the secondary context as
// staged text. Hosts staging images or live widgets there instead (png/live
// tiers) call ShowStagedEvidence themselves afterwards — this covers the
// text tier with no host code at all.
func (panel *ReviewPanel) SetLabelTicket(t LabelTicket) {
	panel.SetFinding(t.QuestionText(), t.RivalLine(), labelVotes(t))
	panel.SetPremise(t.ContextA)
	panel.SetEvidence(labelContextWidget(t.ContextB))
}

// SetLabelActions installs the verdict row for a Labels ticket: one button
// per class, named exactly the class, plus Drop for malformed pairs. No
// hotkeys, arrows, or ordinals in the labels — the buttons always name the
// verdict itself, so every family shows the same shape and nobody decodes
// "stored" before answering. The question above already names the rivals;
// the data line says what stored and the model claim.
func (panel *ReviewPanel) SetLabelActions(pick func(class string), drop func(), classes []string) {
	out := []ReviewAction{}
	for i, name := range classes {
		class := name
		out = append(out, ReviewAction{
			ID:      "review-claim-" + itoa(i),
			Label:   class,
			OnPress: func() { pick(class) },
		})
	}
	out = append(out, ReviewAction{ID: ActionDrop, Label: "Drop", OnPress: drop})
	panel.SetActions(out)
}

func labelVotes(t LabelTicket) string {
	var line []string
	if t.State != "" {
		line = append(line, gqlsource.StateLabel(t.State))
	}
	if t.Stratum != "" {
		line = append(line, t.Stratum)
	}
	if t.Scorer != "" {
		line = append(line, t.Scorer)
	}
	return strings.Join(line, " · ")
}

// labelContextWidget stages secondary context as wrapped text. A blank
// context stages nothing: without text there is nothing to show and the
// slot stays hidden rather than showing an empty box.
func labelContextWidget(contextB string) core.Widget {
	if strings.TrimSpace(contextB) == "" {
		return nil
	}
	lbl := inputs.NewLabel("review-label-context", contextB)
	lbl.Wrap = true
	return lbl
}
