package views

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strconv"
	"sync"

	"github.com/ricochet2200/glimmer/action"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
)

// CommandFunc is one view command behavior: what running a named command
// does. Args arrive as resolved scalars (strings) in wire order.
type CommandFunc func(args []any)

// Scope is one mounted view's sealed command scope on the application's
// action registry: the view's own commands bound as handlers at the view's
// root, plus an optional fallback (usually the plugin proxy), with
// resolution sealed at that root so nothing outside the view —
// application actions included — can resolve from a wire inside the view.
//
// A Scope is built from the registry and the view's root widget. Mounting
// seals the root; every remove func (the seal, the handlers, the fallback)
// is kept so unmounting the view via Close removes them all.
//
// View commands need no declaration: Bind declares the bare id (ignored
// when the application already declared it) and binds a handler at the
// root that reads its arguments positionally. Handlers run before the
// fallback, mirroring the old first-registration-wins-then-fallbacks
// layering without a separate controller object.
//
// A nil registry means a private one: the scope still seals and binds,
// but on a registry only the view sees — the standalone and test shape.
// A nil root binds and seals nothing and every Fire is a no-op, so a view
// that never mounted cannot reach anything. All methods are safe on a nil
// receiver.
//
// **invariant:** Fire never panics — a nil receiver, nil root, nil sender,
// empty id, a sender outside the view, or an unresolved id reports an
// UnresolvedError and runs nothing.
// **invariant:** Close is idempotent — the second call removes nothing.
type Scope struct {
	mu      sync.Mutex
	reg     *action.Registry
	root    core.Widget
	removes []func()
	warned  map[string]bool
}

// NewScope seals root on reg and returns the view scope bound there. A nil
// reg builds a private registry for the view; a nil root seals nothing.
func NewScope(reg *action.Registry, root core.Widget) *Scope {
	if reg == nil {
		reg = action.New()
	}
	s := &Scope{reg: reg, root: root, warned: map[string]bool{}}
	if root != nil {
		s.removes = append(s.removes, reg.Seal(root))
	}
	return s
}

// Bind answers id inside the view with fn: the bare id is declared (a
// duplicate declaration — the application already owning the id — is
// fine) and a handler is bound at the view's root that replays the run's
// positional arguments to fn. Handlers always run before the scope's
// fallback. Empty ids and nil handlers bind nothing.
func (s *Scope) Bind(id string, fn CommandFunc) {
	if s == nil || s.root == nil || id == "" || fn == nil {
		return
	}
	// The declaration exists so Handle can bind and so surfaces can list
	// the command; wire arguments travel positionally outside of it (see
	// Fire), so the declaration carries no parameters.
	_ = s.reg.Declare(action.Action{ID: id, Label: id})
	remove, err := s.reg.Handle(s.root, id, action.Handler{
		Run: func(_ context.Context, args action.Args) (action.Result, error) {
			fn(positionalValues(args))
			return action.Result{}, nil
		},
	})
	if err != nil {
		return
	}
	s.mu.Lock()
	s.removes = append(s.removes, remove)
	s.mu.Unlock()
}

// Fallback answers ids no handler bound with fn, declared or not: the
// plugin proxy's shape. Fallbacks run after handlers at the same scope. A
// nil fn installs nothing.
func (s *Scope) Fallback(fn action.FallbackFunc) {
	if s == nil || s.root == nil || fn == nil {
		return
	}
	remove := s.reg.HandleFallback(s.root, fn)
	s.mu.Lock()
	s.removes = append(s.removes, remove)
	s.mu.Unlock()
}

// Fire runs id from sender with args in order through the registry. The
// sender must sit at or below the sealed root; anything else — including
// an id that resolves nowhere inside the view — is a no-op reporting an
// UnresolvedError, logged once per id at debug level.
func (s *Scope) Fire(sender core.Widget, id string, args []any) (action.Result, error) {
	if s == nil || s.root == nil || sender == nil || id == "" || !underRoot(sender, s.root) {
		return action.Result{}, action.UnresolvedError{ID: id}
	}
	res, err := s.reg.Run(context.Background(), sender, id, positionalArgs(id, args))
	if err != nil {
		var unresolved action.UnresolvedError
		if errors.As(err, &unresolved) {
			s.logOnce(id)
		}
		return res, err
	}
	return res, nil
}

// Close unmounts the view's scope: the seal lifts and the bound handlers
// and fallback are removed from the registry. Idempotent.
func (s *Scope) Close() {
	if s == nil {
		return
	}
	s.mu.Lock()
	removes := s.removes
	s.removes = nil
	s.mu.Unlock()
	for _, remove := range removes {
		if remove != nil {
			remove()
		}
	}
}

// underRoot reports whether sender sits at or below root.
func underRoot(sender, root core.Widget) bool {
	for w := sender; w != nil; w = w.Parent() {
		if w == root {
			return true
		}
	}
	return false
}

// positionalArgs packs ordered wire values into the positional Args a view
// handler or proxy fallback reads with At. The action shape is built per
// call with one optional string parameter per value, so firing never
// depends on — and never disturbs — whatever the registry declared for
// the id. Strings pass through verbatim; anything else stringifies (a nil
// reads as empty), mirroring the resolved-scalar contract of DocArg.
func positionalArgs(id string, args []any) action.Args {
	if len(args) == 0 {
		return action.EmptyArgs()
	}
	decl := action.Action{ID: id}
	values := make(map[string]any, len(args))
	for i, v := range args {
		name := "arg" + strconv.Itoa(i)
		decl.Params = append(decl.Params, action.Param{Name: name, Type: catalog.FieldString})
		switch t := v.(type) {
		case nil:
			values[name] = ""
		case string:
			values[name] = t
		default:
			values[name] = fmt.Sprint(t)
		}
	}
	built, err := action.NewArgs(decl, values)
	if err != nil {
		return action.EmptyArgs()
	}
	return built
}

// positionalValues unpacks a run's Args back into ordered values.
func positionalValues(args action.Args) []any {
	out := make([]any, 0, args.Len())
	for i := 0; i < args.Len(); i++ {
		v, _ := args.At(i)
		out = append(out, v)
	}
	return out
}

// logOnce records one debug line per unresolved command id: a doc can name
// anything, so a repeated unknown id must not spam.
func (s *Scope) logOnce(id string) {
	s.mu.Lock()
	if s.warned[id] {
		s.mu.Unlock()
		return
	}
	s.warned[id] = true
	s.mu.Unlock()
	log.Printf("views: wire command %q did not resolve inside its view (no-op)", id)
}
