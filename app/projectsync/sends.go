package projectsync

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"maps"
	"slices"
	"strings"
)

// send is a commit that was asked for and whose answer did not come. It may be in the
// draft, it may arrive yet, or never. Its id is at the end of the commit's subject, so
// the draft's history tells (landings), also when others have changed or deleted since
// what it wrote.
type send struct {
	ID string `json:"id"`
	// Draft is the draft it went to. New: the send was to start that draft.
	Draft string `json:"draft"`
	New   bool   `json:"new,omitempty"`
	// Head is a commit of the draft from before the send (of the main version for a new
	// one).
	Head string `json:"head"`
	// Tip is set for a new draft: a commit that the main version's history told of before the
	// send. That history leaves out Head when it is a merge that git does not list.
	Tip string `json:"tip,omitempty"`
	// Own: Head is known to be no commit of the main version, as the draft had changed
	// something by then.
	Own bool `json:"own,omitempty"`
	// Absent: the draft was looked at after the send, and it was not there. It may arrive
	// yet, which the next look finds out, but nobody waits for that.
	Absent bool `json:"absent,omitempty"`
	// Again: the commit was asked for more than once, and nobody knows what became of the
	// earlier tries. The answer to one try is about that one alone.
	Again bool `json:"again,omitempty"`
	was   bool // Absent, before the present try

	Files map[string]sentFile `json:"files,omitempty"`
	// Merge is set for a merge of the main version: the Removals it makes.
	Merge map[string]string `json:"merge,omitempty"`
	// Remove is set for the commit that carries out these Removals.
	Remove []string `json:"remove,omitempty"`
}

// sentFile is a file as it was sent, and the version that was to be replaced.
type sentFile struct {
	Base    string `json:"base,omitempty"`
	Version string `json:"version,omitempty"`
	// Old: the server had this content in some file before the send, as with one that was
	// renamed. That it has it proves nothing then.
	Old bool `json:"old,omitempty"`
	// Anew: what is here now did not come from this version. The file was lost and somebody
	// made another one of the name (anew), or the server's took its place (replaced).
	Anew bool `json:"anew,omitempty"`
}

// mostSends is how many unanswered sends are remembered. There is more than one only
// while the server answers other calls and not this one. The person is asked about the files
// of those that are too many.
const mostSends = 50

// asked notes that s goes out now, and gives the message of its commit.
//
// **Ensures:** the state says so before the request does anything. The same request
// asked again is one send with one id: only one of the tries can get through.
// **On error:** nothing went out and nothing was noted. The server cannot be reached, or the
// disk's.
func (e *Engine) asked(ctx context.Context, s *send, message string) (string, error) {
	i := slices.IndexFunc(e.st.Sends, func(o *send) bool {
		return o.Draft == s.Draft && o.Head == s.Head && maps.Equal(o.Files, s.Files) &&
			maps.Equal(o.Merge, s.Merge) && slices.Equal(o.Remove, s.Remove)
	})
	if i >= 0 {
		o := e.st.Sends[i]
		s.ID, o.was, o.Absent, o.Again = o.ID, o.Absent, false, true
	} else {
		if s.New {
			h, err := e.cfg.Remote.Log(ctx, "", ".", 1)
			var re *RemoteError
			if err != nil && (!errors.As(err, &re) || errors.Is(err, ErrOffline)) {
				return "", err
			}
			if len(h) > 0 {
				s.Tip = h[0].ID
			}
		}
		var b [4]byte
		_, _ = rand.Read(b[:]) // never fails
		s.ID = hex.EncodeToString(b[:])
		for len(e.st.Sends) >= mostSends {
			o := e.st.Sends[0]
			e.st.Sends = e.st.Sends[1:]
			e.learnSend(o, landedUnknown)
		}
		e.st.Sends = append(e.st.Sends, s)
	}
	e.st.Listed = ""
	if err := e.save(); err != nil {
		return "", err
	}
	e.stored(ctx)
	return message + " " + s.mark(), ctx.Err()
}

// mark is what the subject of the send's commit ends with.
func (s *send) mark() string { return "[" + s.ID + "]" }

// answered takes the answer to the last try of s: the send is forgotten if that settles
// what became of all its tries.
//
// A commit settles it, as no two tries can get through. Any other answer is about this try
// alone: an earlier one may be why it came too late, or may arrive yet. Then the send is
// what it was before this try, and the next look at the draft finds out. A new draft is
// settled by made, for it may be another one than was asked for.
func (e *Engine) answered(s *send, ans CommitAnswer, err error) {
	var re *RemoteError
	if err != nil && (!errors.As(err, &re) || errors.Is(err, ErrOffline)) {
		return
	}
	i := slices.IndexFunc(e.st.Sends, func(o *send) bool { return o.ID == s.ID })
	if i < 0 {
		return
	}
	committed := err == nil && ans.Status == Committed
	switch o := e.st.Sends[i]; {
	case committed && s.New:
	case committed || !o.Again:
		e.st.Sends = slices.Delete(e.st.Sends, i, i+1)
	default:
		o.Absent = o.was
	}
}

// asksAgain reports whether a send without an answer, to the draft that is followed, was
// about a file of part.
func (e *Engine) asksAgain(part []change) bool {
	return e.st.Draft != "" && slices.ContainsFunc(e.st.Sends, func(s *send) bool {
		return s.Draft == e.st.Draft && slices.ContainsFunc(part, func(c change) bool { return slices.Contains(s.paths(), c.path) })
	})
}

// landing says whether a send was carried out.
type landing int

const (
	landedNot     landing = iota
	landedYes             // the commit is there
	landedUnknown         // nobody can tell any more
	landedGone            // for a new draft: it was not published, and nothing tells that it was there
)

// logLimit is the most commits the plugin tells of in one answer.
const logLimit = 100

// landings finds out what became of sends, from the history of draft. "" is the main
// version, for sends to a draft that is not there: it has their commits if the draft was
// published.
//
// The history proves that a send did not get through when it goes back to a commit from
// before the send and does not have it. A commit of the main version proves nothing: when
// a merge makes the draft what the main version is, git follows only that side, and leaves
// out what the draft had done. The plugin answers with the newest commits only. Where it
// does not go back so far, the file's own history may still have the send; and a content
// that the server has never seen did not get there. After that it is landedUnknown.
//
// A send that was to make a draft and is not in the main version's history, which goes back to
// before it, was never published. (If the main version had the same change from elsewhere, git
// leaves the published one out. Then it had no effect.) That is landedGone if it had no
// content that was new to the server; else the content is there by now, so it seems that the
// draft was discarded.
//
// Of the sends that were to make draft exactly one has, as nobody else knows its name. But
// the state may not know of that one: a damaged state file is replaced by the one before,
// and a folder comes back from a backup. So this goes only for a send whose contents are
// all known to the server; if there is none, those sends are landedUnknown.
//
// **On error:** the Remote's; ask again another time. A server that refuses to tell is no
// error.
func (e *Engine) landings(ctx context.Context, draft string, sends []*send) ([]landing, error) {
	history := func(path string) ([]LoggedCommit, error) {
		h, err := e.cfg.Remote.Log(ctx, draft, path, logLimit)
		if errors.Is(err, ErrTooOld) || errors.Is(err, ErrDenied) || errors.Is(err, ErrRefused) {
			return nil, nil
		}
		return h, err
	}
	has := func(h []LoggedCommit, s *send) bool {
		return slices.ContainsFunc(h, func(c LoggedCommit) bool { return strings.HasSuffix(c.Subject, s.mark()) })
	}
	all, err := history(".")
	if err != nil {
		return nil, err
	}
	out := make([]landing, len(sends))
	var makers []int
	for i, s := range sends {
		if s.New && draft != "" {
			makers = append(makers, i)
		}
	}
	for i, s := range sends {
		if has(all, s) {
			out[i] = landedYes
			continue
		}
		reached := func(id string) bool {
			return id != "" && slices.ContainsFunc(all, func(c LoggedCommit) bool { return c.ID == id })
		}
		unpublished := s.New && draft == "" && (reached(s.Tip) || reached(s.Head))
		if unpublished && !s.tells() {
			out[i] = landedGone
			continue
		}
		if s.Own && slices.ContainsFunc(all, func(c LoggedCommit) bool { return c.ID == s.Head }) {
			continue
		}
		out[i] = landedUnknown
		for n, p := range s.paths() {
			if n == 3 || unpublished {
				break
			}
			h, err := history(p)
			if err != nil {
				return nil, err
			}
			if has(h, s) {
				out[i] = landedYes
				break
			}
		}
		if out[i] == landedYes {
			continue
		}
		var versions []string
		for _, p := range sortedKeys(s.Files) {
			// All of them when s may be held to have made the draft on the strength of it.
			if v := s.Files[p].Version; v != "" && (len(versions) < 5 || slices.Contains(makers, i)) {
				versions = append(versions, v)
			}
		}
		for len(versions) > 0 {
			got, err := e.cfg.Remote.ReadMany(ctx, versions[:min(5, len(versions))])
			if err != nil {
				return nil, err
			}
			if len(got.Unknown) > 0 {
				out[i] = landedNot
				break
			}
			rest := append(got.Rest, versions[min(5, len(versions)):]...)
			if len(rest) >= len(versions) {
				break
			}
			versions = rest
		}
	}
	made := func(l landing) []int {
		return slices.DeleteFunc(slices.Clone(makers), func(i int) bool { return out[i] != l })
	}
	switch yes, open := made(landedYes), made(landedUnknown); {
	case len(yes) > 0:
		for _, i := range open {
			out[i] = landedNot
		}
	case len(open) == 1:
		out[open[0]] = landedYes
	case len(open) == 0:
		// Either the server stores another content than was sent, line ends perhaps, or a
		// send that this state does not know of made the draft.
		for _, i := range makers {
			out[i] = landedUnknown
		}
	}
	return out, nil
}

// tells reports whether s had a content that the server did not have before.
func (s *send) tells() bool {
	for _, f := range s.Files {
		if f.Version != "" && !f.Old {
			return true
		}
	}
	return false
}

// paths are the files the send's commit changes.
func (s *send) paths() []string {
	return slices.Concat(sortedKeys(s.Files), sortedKeys(s.Merge), s.Remove)
}

// errMovedOn: the draft moved while its history was looked at.
var errMovedOn = errors.New("projectsync: the draft moved")

// learnSends settles what became of the sends to draft, which was at head a moment ago.
//
// **Ensures:** a file whose send got through goes on from the version that was sent
// (Base), so what others made of that one is a change of theirs. If nobody can tell, and
// the file is still another than the server's, the person is asked (fileState.Unsure).
// While the draft has not moved since a send, that one is not there (send.Absent).
// **On error:** errMovedOn when the answers are about another commit than head, or the
// Remote's. Then nothing was settled.
func (e *Engine) learnSends(ctx context.Context, draft, head string) error {
	var open, later []*send
	for _, s := range e.st.Sends {
		switch {
		case s.Draft == draft && (s.New || s.Head != head):
			open = append(open, s)
		case s.Draft == draft:
			s.Absent = true
			fallthrough
		default:
			later = append(later, s)
		}
	}
	if len(open) == 0 {
		return nil
	}
	found, err := e.landings(ctx, draft, open)
	if err != nil {
		return err
	}
	now, err := e.cfg.Remote.List(ctx, draft, "go.")
	if err != nil {
		return err
	}
	if now.Head != head {
		return errMovedOn
	}
	e.st.Sends = later
	for i, s := range open {
		e.learnSend(s, found[i])
	}
	return e.save()
}

// learnSend takes over what became of one send.
func (e *Engine) learnSend(s *send, l landing) {
	if l == landedGone {
		l = landedNot // or it is gone again, for good
	}
	if l != landedNot {
		e.st.Head = "" // to be compared anew
	}
	for p, sent := range s.Files {
		f := e.fileOf(p)
		if l == landedNot {
			f.Sent = slices.DeleteFunc(f.Sent, func(v string) bool { return v == sent.Version })
		}
		if f.Base != sent.Base || f.Large || sent.Anew {
			continue // it has gone on since
		}
		switch l {
		case landedYes:
			f.Base, f.Alias, f.Sent, f.Unsure = sent.Version, "", nil, false
		case landedUnknown:
			f.Unsure = true
		}
	}
	switch l {
	case landedYes:
		maps.Copy(e.st.Removals, s.Merge)
	case landedUnknown:
		// A merge that made the draft what the main version is leaves no trace of its
		// own. What it brought back, if it did, was perhaps left there by somebody else.
		for p, back := range s.Merge {
			e.askAbout(p, back)
		}
	}
	if l != landedNot {
		for _, p := range s.Remove {
			if back, ok := e.st.Removals[p]; ok && l == landedUnknown {
				e.askAbout(p, back)
			}
			delete(e.st.Removals, p)
		}
	}
}

// askAbout has the person asked about a file that a merge brought back, or may have, should
// the server have it.
func (e *Engine) askAbout(p, back string) {
	if e.removeHere(p, back) {
		e.fileOf(p).Gone, e.fileOf(p).Unsure = false, true
	}
}

// anew forgets all about the file at p: what is there now was made by somebody who had
// neither the server's version nor one that was sent from here.
func (e *Engine) anew(p string) {
	e.st.Files[p] = &fileState{}
	e.replaced(p)
}

// replaced notes that what is at p now does not come from what was sent of it: should a
// send turn out to have landed, its version is not the base of this.
func (e *Engine) replaced(p string) {
	for _, s := range e.st.Sends {
		if sent, ok := s.Files[p]; ok {
			sent.Anew = true
			s.Files[p] = sent
		}
	}
}

// fresh reports whether something waits here that none of sends had.
func (c *changeSet) fresh(e *Engine, sends []*send) bool {
	return slices.ContainsFunc(c.waiting, func(p string) bool {
		if slices.Contains(c.missing, p) {
			return false
		}
		v, known := e.disk.version(p)
		return !known || !slices.ContainsFunc(sends, func(s *send) bool {
			sent, ok := s.Files[p]
			return ok && sent.Version == v
		})
	})
}
