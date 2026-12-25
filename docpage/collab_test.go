package docpage

import (
	"context"
	"encoding/json"
	"example.com/garnish/internal/testwait"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/garnish/app/collab"
	"example.com/garnish/app/localfs"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// fakeCollabRelay is a synchronous in-memory collab.Relay for Files tests.
type fakeCollabRelay struct {
	mu        sync.Mutex
	subs      map[string][]func(collab.Event)
	published []map[string]any
}

func (f *fakeCollabRelay) Publish(_ context.Context, channel string, payload map[string]any) error {
	return f.publishAs("", channel, payload)
}

func (f *fakeCollabRelay) publishAs(actor, channel string, payload map[string]any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	f.mu.Lock()
	f.published = append(f.published, payload)
	handlers := append([]func(collab.Event){}, f.subs[channel]...)
	f.mu.Unlock()
	for _, h := range handlers {
		h(collab.Event{Channel: channel, Payload: raw, Actor: actor})
	}
	return nil
}

func (f *fakeCollabRelay) Watch(ctx context.Context, channel string, onEvent func(collab.Event), onConnect func(), onDisconnect func()) {
	f.mu.Lock()
	f.subs[channel] = append(f.subs[channel], onEvent)
	f.mu.Unlock()
	onConnect()
	<-ctx.Done()
}

func (f *fakeCollabRelay) publishedCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.published)
}

// stubCollabExec answers the peer-identity viewer query.
type stubCollabExec struct{}

func (stubCollabExec) Execute(_ context.Context, doc string, _ map[string]any) (json.RawMessage, error) {
	if strings.Contains(doc, "viewer") {
		return json.Marshal(map[string]any{"viewer": map[string]any{"id": "u9"}})
	}
	return nil, fmt.Errorf("unexpected query %q", doc)
}

// TestFiles_CollabAttachSaveEpoch opens a file with collab enabled and
// walks the session lifecycle: attach swaps in a MergeOpLog under the
// vouched author, edits publish, save compacts into epoch 1, close tears
// the session down.
func TestFiles_CollabAttachSaveEpoch(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "note.md"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	prev, _ := os.Getwd()
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(prev) })

	f := New()
	f.UseFS(localfs.New(), filepath.ToSlash(root))
	relay := &fakeCollabRelay{subs: map[string][]func(collab.Event){}}
	f.UseCollab(relay, stubCollabExec{})
	f.Wire(nil)
	fe, ok := core.FindByID(f, "files-page-explorer").(*files.FileExplorer)
	if !ok {
		t.Fatalf("files-page-explorer not found / wrong type")
	}
	tabs := core.FindByID(f, "files-editors-tabs").(*inputs.TabView)
	f.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})

	rowIdx := -1
	for i, n := range fe.VisibleNodes() {
		if n.Label == "note.md" {
			rowIdx = i
			break
		}
	}
	if rowIdx < 0 {
		t.Fatalf("note.md not in visible rows")
	}
	pos := render.Point{
		X: fe.Bounds().X + 100,
		Y: fe.Bounds().Y + fe.RowOffset + rowIdx*fe.RowHeightPx() + 5,
	}
	fe.OnDoubleClick(&core.MouseEvent{Pos: pos, Button: core.MouseButtonLeft})
	if got := tabs.Stack().Count(); got != 1 {
		t.Fatalf("expected 1 tab; got %d", got)
	}
	if len(f.collabSessions) != 1 {
		t.Fatalf("sessions = %d, want 1", len(f.collabSessions))
	}
	var path string
	var sess *collab.Session
	for p, s := range f.collabSessions {
		path, sess = p, s
	}
	ed := f.editorByPath[path]
	if ed == nil {
		t.Fatalf("no editor for %q", path)
	}
	mlog, ok := ed.OpLog.(*editors.MergeOpLog)
	if !ok {
		t.Fatalf("OpLog = %T, want *MergeOpLog", ed.OpLog)
	}
	if !sess.Live() {
		t.Fatalf("session not live")
	}
	if ed.Author != "u9" {
		t.Fatalf("author = %q, want vouched u9", ed.Author)
	}

	// Edit publishes (sender loop is async — poll).
	leaf := editors.LeavesInOrder(ed.Doc)[0]
	base := relay.publishedCount()
	ed.InsertText(editors.Position{NodeID: leaf.NodeID(), Offset: 5}, "!")
	testwait.Until(t, 10*time.Second, "the edit to be published", func() bool {
		return relay.publishedCount() > base
	})

	// Save compacts into epoch 1 (OnSaved runs on the UI thread drain).
	ed.OnSave(path, ed.Source())
	ed.Update()
	if got := mlog.Epoch(); got != 1 {
		t.Fatalf("epoch = %d, want 1 after save", got)
	}
	if ed.IsDirty() {
		t.Fatalf("editor dirty after save")
	}

	// Close tears the session down with the tab.
	f.removeEditorTab(0)
	if len(f.collabSessions) != 0 {
		t.Fatalf("session survived tab close")
	}
}
