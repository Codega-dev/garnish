package collab

import (
	"cmp"
	"encoding/base64"
	"errors"
	"log"
	"maps"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
)

const (
	// answerGap is how long each of several who could answer waits for the one
	// ahead of it.
	answerGap = 400 * time.Millisecond
	// askGap is the least time between two hellos of one session.
	askGap = time.Second
	// treeFrom is how many missing ops are sent as the whole document instead,
	// which is packed.
	treeFrom = 400
	// treeMost bounds a tree message; the websocket takes 16 MiB.
	treeMost = 8 << 20
	// readAgain is how long a hash that the saved file did not prove is not looked
	// into again for a hello's sake.
	readAgain = 20 * time.Second
)

// peer is another session, as its last message said it is.
type peer struct {
	person string
	seen   time.Time
	origin uint64
	vv     map[string]uint64
	apart  bool
}

// syncState is what a session knows of the others.
type syncState struct {
	peers map[string]*peer
	// moves counts the documents taken over: in each the ops have an author of their own.
	moves int
	// since is when the document that the ops here count from was opened first, by
	// whomever.
	since int64
	// answers are the sessions that lack something, and when it is this session's
	// turn to send it.
	answers map[string]time.Time
	helloed time.Time // when the last hello went out
	asking  bool      // the next one is due
	greet   bool      // ... whether or not anything is missing
	askWait time.Duration
	want    uint64    // the document the next one asks for
	wanted  time.Time // when the last one did that
	apart   bool      // see message.Apart
	// left is the document this session had before, and took what was done in it that
	// is written into this one: said until nobody is there any more.
	left uint64
	took map[string]uint64
	// brought is what those who had the same document as this session have written
	// from it into another, by the origin of that.
	brought map[uint64]map[string]uint64

	// savedAs is the hash of the last save known, and saves counts those made here.
	savedAs string
	saves   int
	reading bool
	queued  map[string]inbound   // the saves to look into when the read is over, by hash
	unread  map[string]time.Time // hashes the file did not prove, and when
	// proven is a save the file has proven: it is adopted once the log covers it.
	proven *provenSave
}

// covers reports whether everything in b is in a.
func covers(a, b map[string]uint64) bool {
	for id, stamp := range b {
		if a[id] < stamp {
			return false
		}
	}
	return true
}

// union is what is in a, in b or in both.
func union(a, b map[string]uint64) map[string]uint64 {
	out := maps.Clone(a)
	if out == nil {
		out = map[string]uint64{}
	}
	for id, stamp := range b {
		out[id] = max(out[id], stamp)
	}
	return out
}

type provenSave struct {
	inbound
	data []byte
}

func newSyncState(now time.Time) syncState {
	return syncState{peers: map[string]*peer{}, answers: map[string]time.Time{}, brought: map[uint64]map[string]uint64{}, unread: map[string]time.Time{}, queued: map[string]inbound{}, since: now.UnixMilli()}
}

// receive takes in what has arrived. Runs on the UI thread, as everything below.
func (s *Session) receive() {
	s.mu.Lock()
	all := s.inbox
	s.inbox = nil
	s.mu.Unlock()
	var ops []editors.Op
	fold := func() {
		if len(ops) > 0 {
			s.log.Converge(ops)
			ops = nil
		}
	}
	for _, in := range all {
		// The sender is one of the actor's, and not this session, which hears
		// itself.
		if in.From == s.id || !s.acceptActor(in) {
			continue
		}
		if in.actor != "" && !writtenBy(in.From, in.actor) {
			log.Printf("collab: %s: drop message from %q, who is %q", s.channel, in.From, in.actor)
			continue
		}
		if in.Kind == kindOps {
			ops = append(ops, s.openOps(in)...)
			continue
		}
		fold()
		switch in.Kind {
		case kindBye:
			delete(s.peers, in.From)
			delete(s.answers, in.From)
		case kindHello, kindEpoch:
			s.hear(in)
		case kindTree:
			s.takeTree(in)
		}
	}
	fold()
	if s.log.Pending() > 0 {
		s.ask()
	}
	s.adoptSave()
	s.answer()
}

// openOps decodes the ops of a message. Those that somebody has just made are taken
// from their author only. What somebody else hands on to this session, because it said
// that it lacks it, is not: whoever may write here is trusted with that, as with a
// tree.
func (s *Session) openOps(in inbound) []editors.Op {
	if in.To != "" {
		delete(s.answers, in.To) // it has been answered
		if in.To != s.id {
			return nil
		}
	}
	var out []editors.Op
	for _, data := range in.Ops {
		op, err := editors.UnmarshalOp([]byte(data), s.cfg.Flavor, s.cfg.ResolveEmbed)
		if err != nil {
			log.Printf("collab: %s: drop undecodable op: %v", s.channel, err)
			continue
		}
		if in.To == "" && in.actor != "" && !writtenBy(op.Author(), in.actor) {
			log.Printf("collab: %s: drop op with author %q != actor %q", s.channel, op.Author(), in.actor)
			continue
		}
		out = append(out, op)
	}
	if p := s.peers[in.From]; p != nil {
		p.seen = s.now()
	}
	return out
}

// hear takes a hello or the announcement of a save.
func (s *Session) hear(in inbound) {
	known := s.notePeer(in)
	if in.origin != s.log.Origin() {
		s.meet(in, known)
		return
	}
	s.since = min(s.since, cmp.Or(in.Since, s.since))
	if !known {
		s.sendHello() // it does not know of this session either
	}
	if len(s.log.Missing(in.VV)) > 0 {
		s.owe(in.From)
	}
	if !s.log.Covers(in.VV) {
		s.ask()
	}
	s.considerSave(in)
}

// notePeer records what a session has said it has, and forgets those that have gone.
// It reports whether the session was known.
func (s *Session) notePeer(in inbound) bool {
	_, known := s.peers[in.From]
	person, _, _ := strings.Cut(in.From, "~")
	if in.actor != "" {
		person = in.actor
	}
	now := s.now()
	s.peers[in.From] = &peer{person: person, seen: now, origin: in.origin, vv: in.VV, apart: in.Apart}
	for id, p := range s.peers {
		if now.Sub(p.seen) > peerTimeout {
			delete(s.peers, id)
			delete(s.answers, id)
		}
	}
	return known
}

// meet deals with a session whose ops count from another document than those here.
// That is so when one has opened the file as the other had saved it, or with other
// suggestions in it. Neither can follow the other's ops, so one takes over the
// document of the other, and does there again what it has written. Which one, both
// find by themselves: the one that has an older state of the file, or see yields.
func (s *Session) meet(in inbound, known bool) {
	if in.Left != "" && in.left == s.log.Origin() {
		s.brought[in.origin] = union(s.brought[in.origin], in.Brought)
	}
	mine := s.baselineHash()
	switch {
	case in.Apart || s.apart:
	case in.want == s.log.Origin():
		s.owe(in.From)
	case in.Hash != mine:
		// One of them has a file that is no more. This one, if the saved file is
		// what the other says.
		s.considerSave(in)
	case s.yields(in):
		s.takeOver(in.origin)
	default:
		s.owe(in.From)
	}
	if !known {
		s.sendHello()
	}
}

// yields reports whether this session is the one to take over the document of the
// other: the one in which nothing has been written, or else the one that was opened
// later. Everybody whose ops count from the same document finds the same.
func (s *Session) yields(in inbound) bool {
	blank, theirs := len(s.log.VersionVector()) == 0, len(in.VV) == 0
	if blank != theirs {
		return blank
	}
	return cmp.Or(cmp.Compare(s.since, in.Since), cmp.Compare(s.log.Origin(), in.origin)) > 0
}

// mayLeave reports whether it is this session's turn to take over another document.
// Those who have the same one do it one by one, by their ids, once what each has
// written is with all the others: then each finds there what those before it have
// brought, and does not bring it again. Who could not leave (apart) keeps nobody back.
func (s *Session) mayLeave() bool {
	if s.rank("") > 0 {
		return false
	}
	for _, p := range s.peers {
		if p.origin == s.log.Origin() && !p.apart && (!s.log.Covers(p.vv) || !covers(p.vv, s.log.VersionVector())) {
			return false
		}
	}
	return true
}

// rank is how many sessions with the same document come before this one, but for one and those who cannot leave.
func (s *Session) rank(but string) int {
	n := 0
	for id, p := range s.peers {
		if id != but && id < s.id && p.origin == s.log.Origin() && !p.apart {
			n++
		}
	}
	return n
}

// takeOver asks for the document of origin.
func (s *Session) takeOver(origin uint64) {
	if !s.mayLeave() {
		return // its turn comes when the others say hello from there
	}
	s.want = origin
	if now := s.now(); now.Sub(s.wanted) >= 2*askGap {
		s.wanted = now
		s.hello()
		return
	}
	s.sendHello()
}

// owe notes that a session lacks something that this one has. The first of those who
// have it sends it, and the next when that has not happened.
func (s *Session) owe(to string) {
	if _, ok := s.answers[to]; ok {
		return
	}
	wait := time.Duration(s.rank(to)) * answerGap
	s.answers[to] = s.now().Add(wait)
	if wait > 0 {
		s.later(wait, s.answer)
	}
}

// answer sends what is due.
func (s *Session) answer() {
	now := s.now()
	for to, due := range s.answers {
		p := s.peers[to]
		if p != nil && now.Before(due) {
			continue
		}
		delete(s.answers, to)
		if p == nil || p.apart {
			continue
		}
		if p.origin == s.log.Origin() {
			missing := s.log.Missing(p.vv)
			if len(missing) == 0 || len(missing) >= treeFrom && s.sendTree(to) {
				continue
			}
			s.handOn(to, missing)
		} else {
			s.sendTree(to)
		}
	}
}

func (s *Session) handOn(to string, ops []editors.Op) {
	var all []string
	for _, op := range ops {
		data, err := editors.MarshalOp(op)
		if err != nil {
			log.Printf("collab: %s: marshal: %v", s.channel, err)
			continue
		}
		all = append(all, string(data))
	}
	for len(all) > 0 {
		n := batch(all)
		s.send(message{Kind: kindOps, To: to, Ops: all[:n]})
		all = all[n:]
	}
}

func (s *Session) sendTree(to string) bool {
	tree, err := s.ed.DocSnapshot()
	if err != nil {
		log.Printf("collab: %s: snapshot: %v", s.channel, err)
		return false
	}
	if base64.StdEncoding.EncodedLen(len(tree)) > treeMost {
		log.Printf("collab: %s: the document is too large to hand over (%d bytes)", s.channel, len(tree))
		return false
	}
	m := s.status(kindTree)
	m.To, m.Tree = to, base64.StdEncoding.EncodeToString(tree)
	s.send(m)
	return true
}

// status is a message of kind with what this session has.
func (s *Session) status(kind string) message {
	return message{Kind: kind, Origin: originName(s.log.Origin()), Since: s.since, Epoch: s.log.Epoch(), Hash: s.baselineHash(), VV: s.log.VersionVector()}
}

// sendHello tells the others what this session has, at most once in askGap.
func (s *Session) sendHello() {
	if !s.Live() {
		return // it does when it is
	}
	if s.now().Sub(s.helloed) < askGap {
		s.greet = true
		s.ask()
		return
	}
	s.hello()
}

func (s *Session) hello() {
	if !s.Live() {
		return
	}
	s.helloed, s.greet = s.now(), false
	m := s.status(kindHello)
	m.Apart = s.apart
	if s.want != 0 {
		m.Want = originName(s.want)
	}
	s.want = 0
	if s.left != 0 {
		m.Left, m.Brought = originName(s.left), s.took
		if !s.anybodyAt(s.left) {
			s.left, s.took = 0, nil
		}
	}
	s.send(m)
}

func (s *Session) anybodyAt(origin uint64) bool {
	for _, p := range s.peers {
		if p.origin == origin {
			return true
		}
	}
	return false
}

// ask says hello in a while, unless what is missing has come by then: most of the
// time it is on its way. It goes on asking, less and less often, until it has come.
func (s *Session) ask() {
	if s.asking {
		return
	}
	s.asking = true
	s.askWait = min(max(askGap, s.askWait), heartbeat)
	s.later(s.askWait, func() {
		s.asking = false
		if !s.behind() {
			s.askWait = 0
			if s.greet {
				s.hello()
			}
			return
		}
		s.hello()
		s.askWait *= 2 // it may never come
		s.ask()
	})
}

// behind reports whether a peer or a save has ops that are not here, or an op here
// waits for one.
func (s *Session) behind() bool {
	if s.log.Pending() > 0 || s.proven != nil && (s.proven.origin != s.log.Origin() || !s.log.Covers(s.proven.VV)) {
		return true
	}
	for _, p := range s.peers {
		if p.origin == s.log.Origin() && !s.log.Covers(p.vv) {
			return true
		}
	}
	return false
}

// beat says hello now and then, while there is anybody to hear it.
func (s *Session) beat() {
	if len(s.peers) > 0 {
		s.sendHello()
	}
}

// takeTree takes the document that somebody has sent this session: the ops it lacks,
// or another document in place of its own.
func (s *Session) takeTree(in inbound) {
	if in.To != s.id {
		delete(s.answers, in.To)
		return
	}
	s.notePeer(in)
	if in.origin == s.log.Origin() {
		s.since = min(s.since, cmp.Or(in.Since, s.since))
		if err := s.ed.AdoptSnapshot(in.tree, s.cfg.ResolveEmbed); err != nil {
			log.Printf("collab: %s: the tree of %q was not taken: %v", s.channel, in.From, err)
		}
		return
	}
	base, text := s.ed.SavedSource(), s.ed.Source()
	brought := s.brought[in.origin]
	if brought != nil {
		base = s.ed.SourceAt(brought)
	}
	replaced := s.proven != nil && s.proven.origin == in.origin && s.proven.Hash == in.Hash
	was, had := s.log.Origin(), s.log.VersionVector()
	if s.apart || !s.mayLeave() {
		return
	}
	if !replaced && (in.Hash != s.baselineHash() || !s.yields(in)) {
		s.sendHello() // things have changed since it was sent
		return
	}
	if err := s.move(in, base, text); err != nil {
		// Nothing has changed here.
		log.Printf("collab: %s: editing alone until the next save: the document of %q was not taken: %v", s.channel, in.From, err)
		s.apart, s.proven = true, nil
		if s.cfg.OnRefused != nil {
			s.cfg.OnRefused()
		}
		s.sendHello()
		return
	}
	log.Printf("collab: %s: took over the document of %q", s.channel, in.From)
	s.since = cmp.Or(in.Since, s.since)
	s.left, s.took, s.brought = was, union(had, brought), map[uint64]map[string]uint64{}
	if replaced {
		data := s.proven.data
		if s.cfg.OnAdopted != nil {
			s.cfg.OnAdopted(data)
		}
	}
	s.proven, s.want, s.savedAs = nil, 0, in.Hash
	s.sendHello()
}

// move takes over a peer's document, and does again there what was written here since
// base. When the two do not go together, it changes nothing.
func (s *Session) move(in inbound, base, text string) error {
	if text != base {
		if !s.ed.Editable() || core.EffectiveAccess(s.ed) == core.AccessRead {
			return errReadOnly
		}
		try := editors.NewEditorFromSource("collab-move", base, s.cfg.Flavor)
		defer try.Close()
		try.OpLog = editors.NewMergeOpLog(try.Doc)
		if err := try.AdoptSnapshot(in.tree, s.cfg.ResolveEmbed); err != nil {
			return err
		}
		if err := rewrite(try, base, text, s.ed.Author); err != nil {
			return err
		}
	}
	if err := s.ed.AdoptSnapshot(in.tree, s.cfg.ResolveEmbed); err != nil {
		return err
	}
	// It may be a document this session has written in before, and left. The others tell
	// by the latest op of an author what they have, and would take what was written then
	// and is not here for known.
	s.moves++
	s.log.SetReplica(s.id + "." + strconv.Itoa(s.moves))
	if text != base {
		return rewrite(s.ed, base, text, s.ed.Author)
	}
	return nil
}

// errReadOnly is why text written here cannot be done again in another document.
var errReadOnly = errors.New("collab: the editor is read-only")

// rewrite does what changed from base to text again in ed. What clashes is shown
// there as a suggestion of by's.
func rewrite(ed *editors.Editor, base, text, by string) error {
	res, err := ed.ApplyIncoming(base, text, by)
	if err == nil && len(res.MetaClashes) > 0 {
		err = errors.New("collab: the front matter was changed on both sides")
	}
	return err
}

// OnSaved announces a save made here, on the UI thread
// (hosts call it from any thread — typically the save-write callback), with
// the hash of the bytes that were saved and what they cover. Peers adopt it only when
// the saved file proves the hash.
func (s *Session) OnSaved(saved []byte) {
	hash := savedHash(saved)
	s.mu.Lock()
	s.told++
	s.mu.Unlock()
	s.ed.PostRemote(func() {
		s.log.BeginNewEpoch()
		s.savedAs, s.proven, s.apart = hash, nil, false
		s.saves++
		if s.Live() {
			m := s.status(kindEpoch)
			m.Hash = hash
			s.send(m)
		}
	})
}

// BaselineMoved tells the others that the text here counts as saved in another state
// of the file than before, for a host that has found that out by itself. Called on the
// UI thread.
func (s *Session) BaselineMoved() {
	if len(s.peers) > 0 {
		s.sendHello()
	}
}

// considerSave looks into a save that a message tells of and that is not known here:
// it starts the saved-file proof, or queues it behind the one read already running.
// A refusal leaves everything as it is.
func (s *Session) considerSave(in inbound) {
	if !s.isNews(in) {
		if in.Hash != "" && in.origin == s.log.Origin() {
			s.log.AdoptEpoch(max(in.Epoch, s.log.Epoch())) // saved again as it was
		}
		return
	}
	if s.proven != nil && s.proven.origin == in.origin && s.proven.Epoch == in.Epoch && s.proven.Hash == in.Hash {
		switch {
		case in.origin != s.log.Origin():
			s.takeOver(in.origin) // the first time it was not this session's turn, or got lost
		case s.log.Covers(in.VV):
			// Who saved it is gone, maybe, with ops nobody has got; but somebody else has
			// all of that file in what they have.
			s.proven.inbound = in
			s.adoptSave()
		}
		return
	}
	if s.cfg.ReadSaved == nil {
		s.refuseSave(in, "no saved-file reader")
		return
	}
	if in.Hash == "" {
		s.refuseSave(in, "no saved-file hash")
		return
	}
	if at, ok := s.unread[in.Hash]; ok && in.Kind == kindHello && s.now().Sub(at) < readAgain {
		return
	}
	if s.reading {
		if q, ok := s.queued[in.Hash]; !ok || in.Epoch >= q.Epoch {
			s.queued[in.Hash] = in
		}
		return
	}
	s.reading = true
	saves := s.saves
	s.cfg.ReadSaved(func(data []byte, err error) {
		s.ed.PostRemote(func() { s.readDone(in, saves, data, err) })
	})
}

// isNews reports whether in tells of a save that this session has not taken in. Two
// people who save at once count the same epoch for two files, of which one is there.
func (s *Session) isNews(in inbound) bool {
	return in.Hash != s.savedAs && in.Hash != s.baselineHash()
}

// readDone takes the saved file that was read to prove in. What was read before a
// save made here says nothing about the file now.
func (s *Session) readDone(in inbound, saves int, data []byte, err error) {
	s.mu.Lock()
	over := s.closed || s.refused
	s.mu.Unlock()
	if over {
		return
	}
	s.reading = false
	next := slices.Collect(maps.Values(s.queued))
	// Not slices.SortedFunc: a sort of its own for this type is 30 KB of a web app.
	sort.Slice(next, func(i, j int) bool { return next[i].Epoch > next[j].Epoch })
	clear(s.queued)
	if i := slices.IndexFunc(next, func(q inbound) bool { return err == nil && q.Hash == savedHash(data) }); i >= 0 && in.Hash != next[i].Hash {
		in, next[i] = next[i], in // it is what that one tells of
	}
	if err == nil && s.proven != nil && savedHash(data) != s.proven.Hash {
		s.proven = nil // the file has moved on
	}
	switch {
	case saves != s.saves:
		next = append(next, in)
	case !s.isNews(in):
	case err != nil:
		s.refuseSave(in, "read saved file: "+err.Error())
	case savedHash(data) != in.Hash:
		s.refuseSave(in, "saved-file hash mismatch")
	case in.origin == s.log.Origin():
		s.proven = &provenSave{in, data}
		s.adoptSave()
	default:
		s.proven = &provenSave{in, data}
		s.takeOver(in.origin)
	}
	for _, q := range next {
		s.considerSave(q)
	}
}

// adoptSave takes a proven save over once everything in it is here.
func (s *Session) adoptSave() {
	p := s.proven
	if p == nil || p.origin != s.log.Origin() {
		return
	}
	s.mu.Lock()
	older := s.told != s.saves // a save made here is about to be noted
	s.mu.Unlock()
	if older {
		s.proven = nil
		return
	}
	if !s.log.Covers(p.VV) {
		s.ask()
		return
	}
	s.proven = nil
	s.log.AdoptEpoch(p.Epoch)
	s.savedAs = p.Hash
	if s.cfg.OnAdopted != nil {
		s.cfg.OnAdopted(p.data)
	}
	s.sendHello()
}

// refuseSave notes that a save was not proven, and logs it once per hash.
func (s *Session) refuseSave(in inbound, reason string) {
	if _, ok := s.unread[in.Hash]; !ok {
		log.Printf("collab: %s: refuse epoch %d from %q: %s", s.channel, in.Epoch, in.From, reason)
	}
	s.unread[in.Hash] = s.now()
}
