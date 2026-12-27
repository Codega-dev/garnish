package conformance

import (
	"testing"
)

// fourMethodTarget declares four of the five DropTarget methods — the shape
// that compiles and is simply never a target.
func TestCheckDndContract_FourMethodsFlagged(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Framework, map[string]string{
		"four.go": `package w
import "github.com/ricochet2200/glimmer/core"
type Half struct{}
func (h *Half) AcceptedTypes() []string { return nil }
func (h *Half) OnDragEnter(ev *core.DragEvent) {}
func (h *Half) OnDragOver(ev *core.DragEvent) {}
func (h *Half) OnDragLeave(ev *core.DragEvent) {}
`,
	})
	got := CheckDndContract(cfg)
	if n := len(byRule(got, ruleDndContract)); n == 0 {
		t.Fatalf("want dnd-contract findings for a four-method target, got none: %+v", got)
	}
}

// fullTargetWithProof is the compliant shape: all five methods plus the
// compile-time proof.
func TestCheckDndContract_FullTargetWithProofClean(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Framework, map[string]string{
		"full.go": `package w
import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dnd"
)
type Full struct{}
func (h *Full) AcceptedTypes() []string { return nil }
func (h *Full) OnDragEnter(ev *core.DragEvent) {}
func (h *Full) OnDragOver(ev *core.DragEvent) {}
func (h *Full) OnDragLeave(ev *core.DragEvent) {}
func (h *Full) OnDrop(ev *core.DropEvent) bool { return false }
var _ dnd.DropTarget = (*Full)(nil)
`,
	})
	if got := CheckDndContract(cfg); len(got) != 0 {
		t.Fatalf("want no findings for a complete proved target, got %+v", got)
	}
}

// startDragWithoutProof must carry the DragSource proof.
func TestCheckDndContract_StartDragNeedsProof(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Framework, map[string]string{
		"src.go": `package w
import (
	"github.com/ricochet2200/glimmer/dnd"
	"github.com/ricochet2200/glimmer/render"
)
type Src struct{}
func (s *Src) StartDrag(at render.Point) *dnd.Payload { return nil }
`,
		"ok.go": `package w
import (
	"github.com/ricochet2200/glimmer/dnd"
	"github.com/ricochet2200/glimmer/render"
)
type Ok struct{}
func (s *Ok) StartDrag(at render.Point) *dnd.Payload { return nil }
var _ dnd.DragSource = (*Ok)(nil)
`,
	})
	got := CheckDndContract(cfg)
	if n := len(findingsIn(got, "src.go")); n == 0 {
		t.Errorf("want a DragSource-proof finding in src.go, got %+v", got)
	}
	if n := len(findingsIn(got, "ok.go")); n != 0 {
		t.Errorf("proved source must be clean, got %+v", findingsIn(got, "ok.go"))
	}
}

// hoverObserverNeedsProof covers the OnDragHover half.
func TestCheckDndContract_HoverObserverNeedsProof(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Framework, map[string]string{
		"h.go": `package w
import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/render"
)
type H struct{}
func (h *H) OnDragHover(pos render.Point, typ string, when int64) {}
var _ = core.MouseButtonLeft
`,
	})
	got := CheckDndContract(cfg)
	if n := len(findingsIn(got, "h.go")); n == 0 {
		t.Errorf("want a DragHoverObserver-proof finding in h.go, got %+v", got)
	}
}

// deadTargetMIME: a target whose MIME no source produces is advisory-flagged;
// a shared const (or literal) between acceptor and producer is clean.
func TestCheckDndDeadTarget_UnproducedMimeFlagged(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Framework, map[string]string{
		"dead.go": `package w
type Dead struct{}
func (d *Dead) AcceptedTypes() []string { return []string{"application/x-glimmer-dead-panel"} }
`,
		"live.go": `package w
import "github.com/ricochet2200/glimmer/dnd"
const LiveMime = "application/x-glimmer-live-panel"
type Live struct{}
func (l *Live) AcceptedTypes() []string { return []string{LiveMime} }
func (l *Live) StartDrag() *dnd.Payload { return &dnd.Payload{Type: LiveMime} }
`,
	})
	got := CheckDndDeadTarget(cfg)
	if n := len(findingsIn(got, "dead.go")); n == 0 {
		t.Errorf("want a dnd-dead-target finding for the unproduced MIME, got %+v", got)
	}
	if n := len(findingsIn(got, "live.go")); n != 0 {
		t.Errorf("shared-const flow must be clean, got %+v", findingsIn(got, "live.go"))
	}
	for _, f := range got {
		if f.Severity != Blocking {
			t.Errorf("dnd-dead-target must be blocking, got %v", f.Severity)
		}
	}
}
