//go:build js

package docpage

import (
	"strings"
	"syscall/js"

	"github.com/ricochet2200/glimmer/slides"
)

// silence is how long, in milliseconds, a slide without text stays when a deck is read.
const silence = 3000

// speaker reads with the browser's speech synthesis.
//
// **invariant:** turn names the reading that counts. What the browser says about an
// earlier one does nothing, whenever it comes.
type speaker struct {
	synth js.Value
	post  func(func()) // to the UI goroutine
	turn  int
	ended func() // drops what the reading listens to
}

// newSpeaker is nil in a browser that cannot read aloud. post runs its argument on the
// UI goroutine.
func newSpeaker(post func(func())) slides.Speaker {
	synth := js.Global().Get("speechSynthesis")
	if !synth.Truthy() {
		return nil
	}
	return &speaker{synth: synth, post: post, ended: func() {}}
}

// Stop implements slides.Speaker.
func (s *speaker) Stop() {
	s.turn++
	s.ended()
	s.ended = func() {}
	s.synth.Call("cancel")
}

// once has event of target run fn on the UI goroutine, the first time and while this
// reading lasts.
func (s *speaker) once(target js.Value, event string, fn func()) {
	turn, before, heard := s.turn, s.ended, false
	hear := js.FuncOf(func(js.Value, []js.Value) any {
		s.post(func() {
			if s.turn == turn && !heard {
				heard = true
				fn()
			}
		})
		return nil
	})
	target.Call("addEventListener", event, hear)
	s.ended = func() {
		before()
		target.Call("removeEventListener", event, hear)
		hear.Release()
	}
}

// Speak implements slides.Speaker. Without lang it is the browser's language.
func (s *speaker) Speak(text, lang string, done func()) {
	s.Stop()
	nav := js.Global().Get("navigator")
	if lang == "" {
		lang = nav.Get("language").String()
	}
	lang = strings.ReplaceAll(lang, "_", "-")
	if strings.TrimSpace(text) == "" {
		turn := s.turn
		var later js.Func
		later = js.FuncOf(func(js.Value, []js.Value) any {
			later.Release()
			s.post(func() {
				if s.turn == turn {
					done()
				}
			})
			return nil
		})
		js.Global().Call("setTimeout", later, silence)
		return
	}
	say := js.Global().Get("SpeechSynthesisUtterance").New(text)
	say.Set("lang", lang)
	speak := func() {
		list := s.synth.Call("getVoices")
		voices := make([]voice, list.Length())
		for i := range voices {
			voices[i] = voice{list.Index(i).Get("name").String(), list.Index(i).Get("lang").String()}
		}
		edge := strings.Contains(nav.Get("userAgent").String(), "Edg/")
		if i := bestVoice(voices, lang, edge); i >= 0 {
			say.Set("voice", list.Index(i))
		}
		s.synth.Call("speak", say)
	}
	s.once(say, "end", done)
	if s.synth.Call("getVoices").Length() > 0 {
		speak()
		return
	}
	// The browser is still looking for its voices.
	s.once(s.synth, "voiceschanged", speak)
}
