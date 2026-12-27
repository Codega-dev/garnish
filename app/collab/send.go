package collab

import (
	"cmp"
	"context"
	"errors"
	"log"
	"slices"
	"time"

	"github.com/ricochet2200/glimmer/editors"
)

const (
	// publishTimeout bounds one relay publish; the shared client default
	// is 30s, far too long to hold head-of-line behind a wedged server.
	publishTimeout = 15 * time.Second
	// batchOps and batchBytes bound one message of ops.
	batchOps, batchBytes = 500, 1 << 20
	// publishTries is how often a message is published before it is given up, with
	// firstPause between the first two and twice as much each time, up to mostPause.
	// What was in it others learn of by the next hello.
	publishTries          = 7
	firstPause, mostPause = time.Second, 15 * time.Second
	// closeWait is how long a closed session goes on publishing what was written.
	closeWait = 5 * time.Second
)

// outbox is what waits to be published. Under Session.mu.
type outbox struct {
	ops  []string  // edits made here, marshaled, for everybody
	rest []message // everything else, behind the edits made before it
}

// sendOp queues an edit made here. It never waits for the network.
func (s *Session) sendOp(op editors.Op) {
	data, err := editors.MarshalOp(op)
	if err != nil {
		log.Printf("collab: %s: marshal: %v", s.channel, err)
		return
	}
	s.mu.Lock()
	s.out.ops = append(s.out.ops, string(data))
	s.mu.Unlock()
	s.nudge(s.wake)
}

// send queues a message. A hello or an epoch takes the place of an older one that
// has not gone out.
func (s *Session) send(m message) {
	m.From = s.id
	s.mu.Lock()
	if m.Kind == kindHello || m.Kind == kindEpoch {
		s.out.rest = slices.DeleteFunc(s.out.rest, func(o message) bool {
			if o.Kind != m.Kind {
				return false
			}
			// What it asked for and what it told once goes along.
			m.Want = cmp.Or(m.Want, o.Want)
			if m.Left == "" {
				m.Left, m.Brought = o.Left, o.Brought
			}
			return true
		})
	}
	s.out.rest = append(s.out.rest, m)
	s.mu.Unlock()
	s.nudge(s.wake)
}

func (s *Session) nudge(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}

// next takes the next message out, if there is one and the server has accepted the
// session. Edits go first and as many as there are, so that what a hello or an epoch
// says the sender has is on its way before it.
func (s *Session) next() (message, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.live {
		return message{}, false
	}
	if n := batch(s.out.ops); n > 0 {
		m := message{Kind: kindOps, From: s.id, Ops: slices.Clone(s.out.ops[:n])}
		s.out.ops = slices.Delete(s.out.ops, 0, n)
		return m, true
	}
	if len(s.out.rest) > 0 {
		m := s.out.rest[0]
		s.out.rest = slices.Delete(s.out.rest, 0, 1)
		return m, true
	}
	return message{}, false
}

// batch is how many of ops go into one message.
func batch(ops []string) int {
	size := 0
	for i, op := range ops {
		if size += len(op); i > 0 && (i == batchOps || size > batchBytes) {
			return i
		}
	}
	return len(ops)
}

// putBack undoes next for a message that did not get out.
func (s *Session) putBack(m message) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case m.Kind == kindOps && m.To == "":
		s.out.ops = slices.Concat(m.Ops, s.out.ops)
	case (m.Kind == kindHello || m.Kind == kindEpoch) && slices.ContainsFunc(s.out.rest, func(o message) bool { return o.Kind == m.Kind }):
	default:
		s.out.rest = slices.Insert(s.out.rest, 0, m)
	}
}

// sendLoop publishes what is queued, in order, until the session closes. One that
// fails is tried again; what is queued while there is no connection waits for it. A
// refusal ends the session's co-editing.
func (s *Session) sendLoop() {
	defer s.cancel()
	tries, pause := 0, firstPause
	for {
		m, ok := s.next()
		if !ok {
			s.mu.Lock()
			closed := s.closed
			s.mu.Unlock()
			if closed {
				return
			}
			select {
			case <-s.ctx.Done():
				return
			case <-s.wake:
			}
			continue
		}
		ctx, cancel := context.WithTimeout(s.ctx, publishTimeout)
		err := s.cfg.Relay.Publish(ctx, s.channel, m.payload())
		cancel()
		if err == nil {
			tries, pause = 0, firstPause
			continue
		}
		if errors.Is(err, ErrRefused) {
			s.refuse(err)
			return
		}
		if tries++; tries == 1 {
			log.Printf("collab: %s: publish: %v", s.channel, err)
		}
		if tries >= publishTries {
			log.Printf("collab: %s: gave up on a message (%s) after %d tries: %v", s.channel, m.Kind, tries, err)
			tries, pause = 0, firstPause
			s.later(0, s.sendHello)
			continue
		}
		s.putBack(m)
		select {
		case <-s.ctx.Done():
			return
		case <-s.up:
			tries, pause = 0, firstPause
		case <-time.After(pause):
			pause = min(2*pause, mostPause)
		}
	}
}
