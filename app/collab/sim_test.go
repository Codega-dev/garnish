package collab

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math/rand/v2"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ricochet2200/glimmer/editors"
)

// sim is people who have one file open over one relay, with a clock that the test
// turns. What they do, and when what they send arrives, is drawn from a seed.
type sim struct {
	rng    *rand.Rand
	now    time.Time
	timers []simTimer
	peers  []*simPeer
	file   string
	review editors.Review
	opened int
	words  int
	want   map[string]bool // what was typed and not taken back
	undone map[string]bool // what was taken back at some time, and maybe put in again
	// risky is what was typed by somebody who had not seen one of rewrites yet.
	risky    map[string]bool
	rewrites []simRewrite
	merges   int
	// lost and twice count the words of the kinds that can not be helped.
	lost, twice int
	trace       []string
}

// simRewrite is a version of the file worked into the text by one peer.
type simRewrite struct {
	by     *simPeer
	origin uint64
	vv     map[string]uint64
}

type simTimer struct {
	at time.Time
	fn func()
}

type simPeer struct {
	name, person string
	ed           *editors.Editor
	s            *Session
	inbox        []Event
	down, gone   bool
}

const simSource = "alpha beta gamma\n\ndelta epsilon\n\n- one\n- two\n\nlast words here"

func newSim(seed uint64) *sim {
	return &sim{rng: rand.New(rand.NewPCG(seed, 7)), now: time.UnixMilli(1_800_000_000_000), file: simSource, want: map[string]bool{}, undone: map[string]bool{}, risky: map[string]bool{}}
}

// Write takes the log: it belongs to what happened.
func (m *sim) Write(line []byte) (int, error) {
	m.note("    %s", strings.TrimSpace(string(line)))
	return len(line), nil
}

func (m *sim) note(format string, args ...any) {
	m.trace = append(m.trace, fmt.Sprintf(format, args...))
}

// open has person open the file as it is saved now, in a window of its own.
func (m *sim) open(person string) *simPeer {
	m.opened++
	p := &simPeer{name: fmt.Sprintf("%s%d", person, m.opened), person: person}
	fl := editors.MarkdownFlavor{}
	p.ed = editors.NewEditorFromSource(p.name, m.file, fl)
	p.ed.LoadReview(m.review)
	mlog := editors.NewMergeOpLog(p.ed.Doc)
	p.ed.OpLog = mlog
	p.s = New(Config{DocID: "n.md", Editor: p.ed, Log: mlog, Flavor: fl, ResolveEmbed: fl.EmbedFactory,
		ReadSaved: func(done func([]byte, error)) {
			data := []byte(m.file)
			if m.rng.IntN(8) == 0 {
				done(nil, io.ErrUnexpectedEOF)
				return
			}
			done(data, nil)
		},
		OnAdopted: func(saved []byte) { p.ed.MarkSavedAs(string(saved)) }})
	p.s.now = func() time.Time { return m.now }
	p.s.since = m.now.UnixMilli()
	p.s.after = func(d time.Duration, fn func()) { m.timers = append(m.timers, simTimer{m.now.Add(d), fn}) }
	p.s.ctx, p.s.cancel = context.WithCancel(context.Background())
	p.s.join(person, strconv.Itoa(m.opened))
	p.s.onConnect()
	m.peers = append(m.peers, p)
	m.note("%s opens %q", p.name, m.file)
	return p
}

func (m *sim) here() []*simPeer {
	return slices.DeleteFunc(slices.Clone(m.peers), func(p *simPeer) bool { return p.gone })
}

// publish takes the next message of p to the relay, which gives it to everybody who
// is connected, in the same order.
func (m *sim) publish(p *simPeer, may bool) bool {
	msg, ok := p.s.next()
	if !ok {
		return false
	}
	if may && m.rng.IntN(12) == 0 {
		p.s.putBack(msg)
		return true
	}
	if may && m.rng.IntN(60) == 0 {
		m.note("the relay loses %s of %s", msg.Kind, p.name)
		return true
	}
	raw, err := json.Marshal(msg.payload())
	if err != nil {
		panic(err)
	}
	if os.Getenv("GARNISH_COLLAB_TRACE") != "" {
		m.note("    %s %s to %q: %d ops, origin %.4s epoch %d hash %.4s want %.4s apart %v left %.4s vv %v", p.name, msg.Kind, msg.To, len(msg.Ops), msg.Origin, msg.Epoch, msg.Hash, msg.Want, msg.Apart, msg.Left, msg.VV)
	}
	for _, q := range m.here() {
		if !q.down {
			q.inbox = append(q.inbox, Event{Payload: raw, Actor: p.person})
		}
	}
	return true
}

func (m *sim) deliver(p *simPeer, n int) {
	n = min(n, len(p.inbox))
	was, before := p.s.log.Origin(), simText(p.ed.Doc)
	defer func() {
		if p.s.log.Origin() != was {
			m.note("%s has %s", p.name, shape(p.ed))
			var had map[string]uint64
			for _, op := range p.s.log.Missing(nil) {
				if strings.HasPrefix(op.Author(), p.s.id+".") && !strings.HasSuffix(op.Author(), "~review") { // the first since: more may have come after it
					had = op.Base()
					break
				}
			}
			m.rewrote(p, before, had)
		}
	}()
	for _, ev := range p.inbox[:n] {
		p.s.onEvent(ev)
	}
	p.inbox = p.inbox[n:]
	p.ed.Update()
	p.ed.Update()
}

func (m *sim) pass(d time.Duration) {
	m.now = m.now.Add(d)
	due := []simTimer{}
	m.timers = slices.DeleteFunc(m.timers, func(t simTimer) bool {
		if t.at.After(m.now) {
			return false
		}
		due = append(due, t)
		return true
	})
	for _, t := range due {
		t.fn()
	}
	for _, p := range m.here() {
		p.ed.Update()
	}
}

// simWord is the i-th thing typed: one letter, which nobody can write into.
func simWord(i int) string { return string(rune(0x4e00 + i)) }

func simText(doc editors.Node) string {
	var b strings.Builder
	for _, l := range editors.LeavesInOrder(doc) {
		b.WriteString(l.Text())
	}
	return b.String()
}

// act has p do one thing to the text.
func (m *sim) act(p *simPeer) {
	before := simText(p.ed.Doc)
	leaves := slices.DeleteFunc(editors.LeavesInOrder(p.ed.Doc), func(l editors.Node) bool { return l.Type() != "text" })
	l := leaves[m.rng.IntN(len(leaves))]
	at := editors.Position{NodeID: l.NodeID(), Offset: m.rng.IntN(l.RuneCount() + 1)}
	what := []string{"type", "type", "type", "type", "suggest", "split", "bold", "undo", "undo", "redo"}[m.rng.IntN(10)]
	switch what {
	case "type", "suggest":
		m.words++
		w := simWord(m.words)
		p.ed.Suggesting = what == "suggest"
		p.ed.InsertText(at, w)
		p.ed.Suggesting = false
		if strings.Contains(simText(p.ed.Doc), w) {
			m.want[w] = true
			m.risky[w] = slices.ContainsFunc(m.rewrites, func(r simRewrite) bool {
				return r.by != p && r.origin == p.s.log.Origin() && !p.s.log.Covers(r.vv)
			})
		}
	case "split":
		p.ed.SplitNode(at)
	case "bold":
		if n := l.RuneCount(); n > 0 {
			p.ed.ApplyMark(editors.Range{Anchor: editors.Position{NodeID: l.NodeID()}, Focus: editors.Position{NodeID: l.NodeID(), Offset: 1 + m.rng.IntN(n)}}, "bold", true)
		}
	case "undo":
		p.ed.Undo()
	case "redo":
		p.ed.Redo()
	}
	after := simText(p.ed.Doc)
	if what == "undo" || what == "redo" {
		for i := 1; i <= m.words; i++ {
			w := simWord(i)
			if a, b := strings.Contains(before, w), strings.Contains(after, w); a != b {
				m.want[w] = b
				m.undone[w] = m.undone[w] || a
			}
		}
	}
	m.note("%s %s: %q", p.name, what, after)
}

// known reports whether anybody here has the file as it is now.
func (m *sim) known() bool {
	return slices.ContainsFunc(m.here(), func(p *simPeer) bool { return p.ed.SavedSource() == m.file })
}

// rewrote notes that p, who had the text before, has worked another version into it. That
// may take out and put in again a piece of a paragraph, and what somebody writes into that
// piece before they have seen it goes, as with any deletion. What p knew of,
// from before and by had, has no excuse.
func (m *sim) rewrote(p *simPeer, before string, had map[string]uint64) {
	knew := before
	for _, op := range p.s.log.Missing(nil) {
		if data, err := editors.MarshalOp(op); err == nil && op.LTS() <= had[op.Author()] {
			knew += string(data)
		}
	}
	for w := range m.want {
		if !strings.Contains(knew, w) {
			m.risky[w] = true
		}
	}
	m.rewrites = append(m.rewrites, simRewrite{p, p.s.log.Origin(), p.s.log.VersionVector()})
}

// merge has p take the file as it is now into the text, as a host does that refuses the
// save of somebody who has not seen the last one.
func (m *sim) merge(p *simPeer) bool {
	before, had := simText(p.ed.Doc), p.s.log.VersionVector()
	if _, err := p.ed.ApplyIncoming(p.ed.SavedSource(), m.file, "the file"); err != nil {
		m.note("%s cannot merge the file: %v", p.name, err)
		return false
	}
	p.ed.MarkSavedAs(m.file)
	p.s.BaselineMoved()
	m.merges++
	m.rewrote(p, before, had)
	m.note("%s merges the file: %q", p.name, simText(p.ed.Doc))
	return true
}

// save writes the file, if what p takes for it is what is there.
func (m *sim) save(p *simPeer) {
	if p.ed.SavedSource() != m.file {
		if !m.known() {
			m.merge(p) // else it reaches p by co-editing
		}
		return
	}
	sp := p.ed.SavePoint()
	m.file, m.review = sp.Source, sp.Review
	p.ed.MarkSavedAt(sp)
	p.s.OnSaved([]byte(sp.Source))
	p.ed.Update()
	m.note("%s saves %q", p.name, sp.Source)
}

func (m *sim) leave(p *simPeer) {
	// What is not saved and has reached nobody yet may go with the window. So may the
	// news that a word whose undo did arrive has been put in again.
	left := m.file
	for _, q := range m.here() {
		if q != p {
			left += simText(q.ed.Doc)
		}
	}
	for w := range m.want {
		if !strings.Contains(left, w) || p.down && m.undone[w] {
			delete(m.want, w)
		}
	}
	p.s.Close()
	for !p.down && m.publish(p, false) {
	}
	p.gone = true
	m.note("%s leaves", p.name)
}

func (m *sim) step() {
	all := m.here()
	p := all[m.rng.IntN(len(all))]
	switch k := m.rng.IntN(100); {
	case k < 22:
		m.act(p)
	case k < 50:
		m.publish(p, true)
	case k < 78:
		m.deliver(p, 1+m.rng.IntN(6))
	case k < 88:
		m.pass(time.Duration(m.rng.IntN(1500)) * time.Millisecond)
	case k < 91:
		m.save(p)
	case k < 94:
		if p.down {
			p.down = false
			p.s.onConnect()
			m.note("%s is back", p.name)
		} else {
			p.down, p.inbox = true, nil
			p.s.onDisconnect()
			m.note("%s drops", p.name)
		}
		p.ed.Update()
	case k < 97:
		if len(all) < 4 {
			m.open([]string{"ana", "ben", "cy"}[m.rng.IntN(3)])
		}
	default:
		if len(all) > 2 {
			m.leave(p)
		}
	}
}

// settle lets everything arrive, with nobody doing anything any more.
func (m *sim) settle() {
	for _, p := range m.here() {
		if p.down {
			p.down = false
			p.s.onConnect()
		}
	}
	for round := range 400 {
		for _, p := range m.here() {
			for m.publish(p, false) {
			}
		}
		for _, p := range m.here() {
			m.deliver(p, len(p.inbox))
		}
		m.pass(time.Second)
		if round%30 == 29 {
			for _, p := range m.here() {
				p.s.beat()
			}
		}
	}
}

// Whatever happens on the way — typing, suggestions, undo, saves at the same time,
// lost messages, dropped connections, people who come later, go, or have the page open
// twice — everybody ends up with the same document, each word in it once, and with the
// saved file for what counts as saved.
func TestSessionsAgree(t *testing.T) {
	defer log.SetOutput(os.Stderr)
	from, to := uint64(0), uint64(300)
	if testing.Short() {
		to = 40
	}
	if v := os.Getenv("GARNISH_COLLAB_SEEDS"); v != "" { // from-to
		if _, err := fmt.Sscanf(v, "%d-%d", &from, &to); err != nil {
			t.Fatal(err)
		}
	}
	failed, lost, twice := 0, 0, 0
	for seed := from; seed < to; seed++ {
		why, m := runSim(seed)
		lost, twice = lost+m.lost, twice+m.twice
		if why != "" {
			if failed++; failed == 1 {
				t.Errorf("seed %d: %s\n%s", seed, why, strings.Join(m.trace, "\n"))
			} else {
				t.Errorf("seed %d: %.300s", seed, why)
			}
		}
	}
	t.Logf("%d words typed into a piece of text that somebody else was working another version into are gone, %d are there twice", lost, twice)
}

func runSim(seed uint64) (why string, m *sim) {
	m = newSim(seed)
	log.SetOutput(m)
	m.open("ana")
	m.open([]string{"ben", "ana"}[m.rng.IntN(2)])
	for range 40 + m.rng.IntN(160) {
		m.step()
	}
	m.settle()
	if !m.known() {
		// Whoever saved is gone, and had told nobody.
		if !slices.ContainsFunc(m.here(), m.merge) {
			return "", m // the host asks the person which of the two to keep
		}
		m.settle()
	}
	defer func() {
		for _, p := range m.peers {
			p.s.Close()
			p.ed.Close()
		}
	}()
	all := m.here()
	a := all[0]
	for _, p := range all {
		m.note("%s ends with %q\n   shape %s", p.name, simText(p.ed.Doc), shape(p.ed))
	}
	known := m.known()
	for _, p := range all {
		switch {
		case p.s.apart:
			return "", m // which they have been told
		case p.s.log.Origin() != a.s.log.Origin():
			return p.name + " has another document than " + a.name, m
		case shape(p.ed) != shape(a.ed) || p.ed.Source() != a.ed.Source():
			return p.name + " and " + a.name + " differ", m
		case known && p.ed.SavedSource() != m.file:
			return fmt.Sprintf("%s takes %q for the saved file, which is %q", p.name, p.ed.SavedSource(), m.file), m
		case p.s.log.Pending() > 0 && len(all) == len(m.peers) && len(m.rewrites) == 0: // else somebody took it with them
			return p.name + " still waits for ops", m
		}
	}
	text := simText(a.ed.Doc)
	// Where two have changed one paragraph apart from each other, both versions are
	// there, marked as a clash, and so are two versions of one suggestion: only what is
	// not pending may not be there twice.
	plain := ""
	for _, l := range editors.LeavesInOrder(a.ed.Doc) {
		if l.Attr("suggestClash") == nil && l.Attr("suggest") != "ins" {
			plain += l.Text()
		}
	}
	// A suggestion that lost its place there is kept with those that have none.
	kept := ""
	for _, p := range all {
		for _, s := range p.ed.SavePoint().Review.Suggestions {
			kept += s.Text
		}
	}
	for i := 1; i <= m.words; i++ {
		w := simWord(i)
		if !m.want[w] || !known && strings.Contains(m.file, w) {
			continue
		}
		if n := strings.Count(text, w); n == 0 && !strings.Contains(kept, w) || strings.Count(plain, w) > 1 {
			if n == 0 && m.risky[w] {
				m.lost++
				continue
			}
			// Two bring in the same words, each unaware of the other: a host that works in
			// a file whose words are still on their way as ops, or two who had one document
			// and take over another before either has heard that the other does.
			if n > 1 && (m.merges > 0 || len(m.rewrites) > 1) {
				m.twice++
				continue
			}
			return fmt.Sprintf("%s is there %d times: %q", w, n, text), m
		}
	}
	return "", m
}
