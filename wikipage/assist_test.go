package wikipage

import (
	"encoding/binary"
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/garnish/app/dictation"
	"example.com/garnish/app/notify"
	"example.com/garnish/app/voice"
	"example.com/garnish/internal/testwait"
	"example.com/garnish/wikipage/wikifake"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
)

// tone is a microphone that records a second of silence.
type tone struct{ stopped chan struct{} }

func (tone) Start() error { return nil }
func (m tone) Stop() ([]byte, error) {
	m.stopped <- struct{}{}
	wav := []byte("RIFF")
	le := binary.LittleEndian
	wav = append(le.AppendUint32(wav, 36+32000), "WAVEfmt "...)
	wav = le.AppendUint16(le.AppendUint16(le.AppendUint32(wav, 16), 1), voice.Channels)
	wav = le.AppendUint32(le.AppendUint32(wav, voice.SampleRate), voice.SampleRate*2)
	wav = append(le.AppendUint16(le.AppendUint16(wav, 2), voice.BitsPerSample), "data"...)
	return append(le.AppendUint32(wav, 32000), make([]byte, 32000)...), nil
}

// helped is a rig on a draft page of a server that has a model and hears "well done".
func helped(t *testing.T, change func(*wikifake.Server)) *rig {
	t.Helper()
	was, could := newMicrophone, canRecord
	newMicrophone = func() dictation.Recorder { return tone{make(chan struct{}, 9)} }
	canRecord = func() bool { return true }
	t.Cleanup(func() { newMicrophone, canRecord = was, could })
	r := open(t, setup{pages: site(), srv: func(s *wikifake.Server) {
		s.Models = map[string]any{"default": "m", "models": []any{map[string]any{"id": "m"}}, "voice": true}
		s.Access["improve"] = true
		s.Heard = func([]byte) string { return "well done" }
		if change != nil {
			change(s)
		}
	}})
	r.draft("d1")
	r.page("/guides/setup.md")
	return r
}

func (r *rig) offered() (labels []string) {
	bar := r.p.assist.open[r.ed()]
	if bar == nil {
		return nil
	}
	for _, c := range bar.PrefixCommands {
		if slices.Contains([]string{dictateLabel, improveLabel, autolinkLabel}, c.Label) {
			labels = append(labels, c.Label)
		}
	}
	return labels
}

func (r *rig) help(label string) {
	r.Helper()
	r.until(label, func() bool { return slices.Contains(r.offered(), label) })
	r.press("editor-/guides/setup.md-toolbar-" + label)
}

// selectText selects text, once the page with it is there. A sentence may be in several
// leaves.
func (r *rig) selectText(text string) {
	r.Helper()
	r.until("the text "+text, func() bool {
		var all strings.Builder
		var at []editors.Position // of each byte of all
		for _, l := range editors.LeavesInOrder(r.ed().Doc) {
			for i, c := range []rune(l.Text()) {
				all.WriteRune(c)
				for len(at) < all.Len() {
					at = append(at, editors.Position{NodeID: l.NodeID(), Offset: i})
				}
			}
		}
		i := strings.Index(all.String(), text)
		if i < 0 {
			return false
		}
		last := at[i+len(text)-1]
		last.Offset++
		r.ed().Selection = editors.Range{Anchor: at[i], Focus: last}
		return true
	})
}

func TestAssist_OffersOnlyWhatCanWork(t *testing.T) {
	for _, c := range []struct {
		name   string
		change func(*wikifake.Server)
		want   []string
	}{
		{"everything", nil, []string{dictateLabel, improveLabel, autolinkLabel}},
		{"no chat plugin", func(s *wikifake.Server) { s.Models = nil }, []string{autolinkLabel}},
		{"no transcription", func(s *wikifake.Server) { s.Models["voice"] = false }, []string{improveLabel, autolinkLabel}},
		{"no model", func(s *wikifake.Server) { s.Models["models"] = []any{} }, []string{dictateLabel, autolinkLabel}},
		{"improving is off", func(s *wikifake.Server) { s.Access["improve"] = false }, []string{dictateLabel, autolinkLabel}},
		{"a reader", func(s *wikifake.Server) { s.Access["edit"] = false }, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := helped(t, c.change)
			r.quiet(200 * time.Millisecond)
			if got := r.offered(); !slices.Equal(got, c.want) {
				t.Errorf("offered %q, want %q", got, c.want)
			}
		})
	}
}

func TestAssist_DictatesAtTheCaret(t *testing.T) {
	r := helped(t, nil)
	r.until("the microphone", func() bool { return slices.Contains(r.offered(), dictateLabel) })
	r.selectText("first")
	r.ed().Selection.Anchor = r.ed().Selection.Focus
	chord := func() {
		r.ed().OnKeyDown(&core.KeyEvent{Key: core.KeyV, Modifiers: core.PrimaryModifier() | core.ModShift})
	}
	chord()
	r.until("listening", func() bool { return r.p.assist.voice.State() == dictation.Listening })
	if n := r.note(dictateTopic); n.Kind != notify.Progress || !strings.HasPrefix(n.Text, "Listening") {
		t.Errorf("says %+v", n)
	}
	testwait.Stays(t, 350*time.Millisecond, "longer than a slip", func() bool { return r.p.assist.voice.State() == dictation.Listening })
	chord()
	r.until("the text", func() bool { return strings.Contains(r.ed().Source(), "Do this first well done.") })
	if n := r.note(dictateTopic); n.Text != "" {
		t.Errorf("still says %+v", n)
	}

	// Escape ends one without text.
	before := r.ed().Source()
	chord()
	r.until("listening again", func() bool { return r.p.assist.voice.State() == dictation.Listening })
	r.ed().OnKeyDown(&core.KeyEvent{Key: core.KeyEscape})
	if r.p.assist.voice.State() != dictation.Idle || r.ed().Source() != before {
		t.Error("Escape did not end it")
	}
}

func TestAssist_DictatesIntoAField(t *testing.T) {
	r := helped(t, nil)
	r.until("the microphone", func() bool { return r.p.assist.hears })
	press := func() {
		r.p.OnKeyDown(&core.KeyEvent{Key: core.KeyV, Modifiers: core.PrimaryModifier() | core.ModShift})
	}
	dispatch.SetFocus(nil)
	press()
	if n := r.note(dictateTopic); r.p.assist.voice.State() != dictation.Idle || !strings.Contains(n.Text, "first") {
		t.Errorf("without a field: %+v", n)
	}
	field := inputs.NewTextInput("field")
	dispatch.SetFocus(field)
	press()
	r.until("listening", func() bool { return r.p.assist.voice.State() == dictation.Listening })
	testwait.Stays(t, 350*time.Millisecond, "longer than a slip", func() bool { return r.p.assist.voice.State() == dictation.Listening })
	press()
	r.until("the text", func() bool { return field.Text() == "well done" })
}

func TestAssist_DictationEndsWithTheDraft(t *testing.T) {
	r := helped(t, nil)
	r.help(dictateLabel)
	r.until("listening", func() bool { return r.p.assist.voice.State() == dictation.Listening })
	r.p.OpenDraft("")
	if r.p.assist.voice.State() != dictation.Idle {
		t.Error("the microphone is still on")
	}
}

func TestAssist_ImproveSuggests(t *testing.T) {
	var asked string
	r := helped(t, func(s *wikifake.Server) {
		s.Improve = func(text string) string { asked = text; return "Do this before anything else." }
	})
	before := r.ed().Source()
	r.selectText("Do this first.")
	r.help(improveLabel)
	r.until("an answer", func() bool { return r.note(suggestTopic).Kind == notify.Success })
	if asked != "Do this first." {
		t.Errorf("asked about %q", asked)
	}
	if n := len(r.ed().Suggestions()); n == 0 || r.ed().Source() != before {
		t.Errorf("%d suggestions; the text is now\n%s", n, r.ed().Source())
	}
}

func TestAssist_ImproveFindsNothingOrFails(t *testing.T) {
	r := helped(t, func(s *wikifake.Server) { s.Improve = func(text string) string { return text } })
	r.selectText("Do this first.")
	r.help(improveLabel)
	r.until("an answer", func() bool { return r.note(suggestTopic).Kind == notify.Info })
	r.srv.With(func() {
		s := r.srv
		s.Answer = func(op string, _ map[string]any) (int, any, bool) {
			return 502, map[string]any{"code": "RATE_LIMITED", "message": "the model takes no more questions for now"}, op == "improve"
		}
	})
	r.help(improveLabel)
	r.until("a refusal", func() bool { return r.note(suggestTopic).Kind == notify.Warning })
	if n := r.note(suggestTopic); !strings.Contains(n.Text, "no more questions") || len(r.ed().Suggestions()) != 0 {
		t.Errorf("says %+v", n)
	}
}

// TestAssist_ImproveKeepsWhatWasTypedMeanwhile proves that an answer about a text that
// the person has changed since does not undo their change, and that one about a text
// that only moved lands on it.
func TestAssist_ImproveKeepsWhatWasTypedMeanwhile(t *testing.T) {
	for _, moved := range []bool{true, false} {
		wait := make(chan struct{})
		r := helped(t, func(s *wikifake.Server) {
			s.Improve = func(string) string { return "Do this before anything else." }
			s.Hold = func(op string, _ map[string]any) {
				if op == "improve" {
					<-wait
				}
			}
		})
		r.selectText("Do this first.")
		r.help(improveLabel)
		ed := r.ed()
		at := ed.Selection.Start(ed.Doc)
		if !moved {
			at.Offset += 3
		}
		ed.InsertText(at, "Now. ")
		close(wait)
		r.until("an answer", func() bool { k := r.note(suggestTopic).Kind; return k == notify.Success || k == notify.Warning })
		if n := len(ed.Suggestions()); (n > 0) != moved {
			t.Errorf("moved %v: %d suggestions, says %+v", moved, n, r.note(suggestTopic))
		}
	}
}

func TestAssist_AutolinkSuggests(t *testing.T) {
	r := helped(t, func(s *wikifake.Server) {
		s.Pages["d1"]["guides/setup.md"] = doc("Setup guide", "Fetch the Tools and start.")
	})
	r.selectText("Fetch the Tools and start.")
	r.help(autolinkLabel)
	r.until("an answer", func() bool { return r.note(suggestTopic).Kind == notify.Success })
	ed := r.ed()
	for _, s := range ed.Suggestions() {
		ed.AcceptSuggestion(s.IDs...)
	}
	if !strings.Contains(ed.Source(), "Fetch the [Tools](/guides/tools/) and start.") {
		t.Errorf("accepted, it reads\n%s", ed.Source())
	}
	r.selectText("start")
	r.help(autolinkLabel)
	r.until("an answer", func() bool { return r.note(suggestTopic).Kind == notify.Info })
}
