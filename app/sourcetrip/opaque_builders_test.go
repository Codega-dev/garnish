package sourcetrip

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

func TestBuildOpaque_HitMissAndFreshMap(t *testing.T) {
	calls := 0
	RegisterGlimmerFileBuilders("example.com/test/a", func() map[string]func(recvID string) core.Widget {
		calls++
		return map[string]func(recvID string) core.Widget{
			"mk()":  func(recvID string) core.Widget { return inputs.NewLabel("a", "a") },
			"nil()": func(recvID string) core.Widget { return nil },
		}
	})
	if w, ok := BuildOpaque("mk()", "root"); !ok || w.ID() != "a" {
		t.Fatalf("hit: got %v, %v", w, ok)
	}
	if w, ok := BuildOpaque("missing()", "root"); ok || w != nil {
		t.Fatalf("miss: got %v, %v", w, ok)
	}
	if _, ok := BuildOpaque("nil()", "root"); ok {
		t.Error("a builder returning nil counts as a miss")
	}
	if calls == 0 {
		t.Error("the table function was never called")
	}
	if ConstructOpaque(map[string]interface{}{}, "root") != nil {
		t.Error("no call key must yield nil")
	}
}

// TestBuildOpaque_ReceiverIDSubstitution pins the parameterised shape:
// a receiver-id builder substitutes the passed root id, while a literal-only
// builder ignores it.
func TestBuildOpaque_ReceiverIDSubstitution(t *testing.T) {
	RegisterGlimmerFileBuilders("example.com/test/recv", func() map[string]func(recvID string) core.Widget {
		return map[string]func(recvID string) core.Widget{
			`newBox(r.ID()+".a")`: func(recvID string) core.Widget { return inputs.NewLabel(recvID+".a", "x") },
			`newBox("lit")`:       func(recvID string) core.Widget { return inputs.NewLabel("lit", "x") },
		}
	})
	if w, ok := BuildOpaque(`newBox(r.ID()+".a")`, "chat"); !ok || w.ID() != "chat.a" {
		t.Fatalf("receiver-id: got %v, %v", w, ok)
	}
	if w, ok := BuildOpaque(`newBox("lit")`, "chat"); !ok || w.ID() != "lit" {
		t.Fatalf("literal: got %v, %v", w, ok)
	}
	if w := ConstructOpaque(map[string]interface{}{OpaqueCallKey: `newBox(r.ID()+".a")`}, "chat"); w == nil || w.ID() != "chat.a" {
		t.Fatalf("ConstructOpaque did not substitute recvID: %v", w)
	}
}
