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
	Head  string              `json:"head"`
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
	// Anew: what is here now did not come from this version. The file was lost and somebody
	// made another one of the name (anew), or the server's took its place (replaced).
	Anew bool `json:"anew,omitempty"`
}

// mostSends is how many unanswered sends are remembered. There is more than one only
// while the server answers other calls and not this one.
const mostSends = 20

// asked notes that s goes out now, and gives the message of its commit.
//
// **Ensures:** the state says so before the request does anything. The same request
// asked again is one send: only one of them can get through.
func (e *Engine) asked(ctx context.Context, s *send, message string) (string, error) {
	i := slices.IndexFunc(e.st.Sends, func(o *send) bool {
		return o.Draft == s.Draft && o.Head == s.Head && maps.Equal(o.Files, s.Files) &&
			maps.Equal(o.Merge, s.Merge) && slices.Equal(o.Remove, s.Remove)
	})
	if i >= 0 {
		s.ID = e.st.Sends[i].ID
	} else {
		var b [4]byte
		_, _ = rand.Read(b[:]) // never fails
		s.ID = hex.EncodeToString(b[:])
		e.st.Sends = append(e.st.Sends[max(0, len(e.st.Sends)+1-mostSends):], s)
	}
	if err := e.save(); err != nil {
		return "", err
	}
	e.stored(ctx)
	return message + " " + s.mark(), ctx.Err()
}

// mark is what the subject of the send's commit ends with.
func (s *send) mark() string { return "[" + s.ID + "]" }

// answered forgets the send with that id, unless err leaves open whether it was carried
// out.
func (e *Engine) answered(s *send, err error) {
	var re *RemoteError
	if err != nil && (!errors.As(err, &re) || errors.Is(err, ErrOffline)) {
		return
	}
	e.st.Sends = slices.DeleteFunc(e.st.Sends, func(o *send) bool { return o.ID == s.ID })
}

// landing says whether a send was carried out.
type landing int

const (
	landedNot     landing = iota
	landedYes             // the commit is there
	landedUnknown         // nobody can tell any more
)

// logLimit is the most commits the plugin tells of in one answer.
const logLimit = 100

// landings finds out what became of sends, from the history of draft. "" is the main
// version, for sends to a draft that is not there: it has their commits if the draft was
// published.
//
// The history proves that a send did not get through when it goes back to a commit from
// before the send and does not have it. The plugin answers with the newest commits only,
// and leaves some merges out. Where it does not go back so far, the file's own history
// may still have the send; and a content that the server has never seen did not get
// there. After that it is landedUnknown.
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
	for i, s := range sends {
		if has(all, s) {
			out[i] = landedYes
			continue
		}
		// A new draft starts from the main version, so there its beginning says
		// nothing about the draft.
		elsewhere := s.New && draft == ""
		if !elsewhere && s.Head != "" && slices.ContainsFunc(all, func(c LoggedCommit) bool { return c.ID == s.Head }) {
			continue
		}
		out[i] = landedUnknown
		for n, p := range s.paths() {
			if n == 3 {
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
			if v := s.Files[p].Version; v != "" && len(versions) < 5 {
				versions = append(versions, v)
			}
		}
		if len(versions) == 0 {
			if elsewhere {
				out[i] = landedNot // a known limit, see the package comment
			}
			continue
		}
		got, err := e.cfg.Remote.ReadMany(ctx, versions)
		if err != nil {
			return nil, err
		}
		if len(got.Unknown) > 0 {
			out[i] = landedNot
		}
	}
	return out, nil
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
// While the draft has not moved since a send, that one may arrive yet.
// **On error:** errMovedOn when the answers are about another commit than head, or the
// Remote's. Then nothing was settled.
func (e *Engine) learnSends(ctx context.Context, draft, head string) error {
	var open, later []*send
	for _, s := range e.st.Sends {
		if s.Draft == draft && s.Head != head {
			open = append(open, s)
		} else {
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
			if v, known := e.disk.version(p); known && v == "" && e.disk.scope.has(p) && e.fileOf(p).Base == "" {
				*e.fileOf(p) = fileState{Base: back, Unsure: true}
			}
		}
	}
	if l != landedNot {
		for _, p := range s.Remove {
			delete(e.st.Removals, p) // if it is not known: the file that is there stays
		}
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
