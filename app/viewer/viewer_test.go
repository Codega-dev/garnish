package viewer

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
)

// fakeExec answers the viewer query with a canned payload, or fails.
type fakeExec struct {
	resp json.RawMessage
	err  error
	docs []string
}

func (f *fakeExec) Execute(_ context.Context, doc string, _ map[string]any) (json.RawMessage, error) {
	f.docs = append(f.docs, doc)
	return f.resp, f.err
}

// TestViewerID pins the one identity lookup: the viewer's id comes back;
// a null viewer or an empty id is ErrNoViewer (never a guessed id); an
// executor failure passes through.
func TestViewerID(t *testing.T) {
	id, err := ID(context.Background(), &fakeExec{resp: json.RawMessage(`{"viewer":{"id":"u-b"}}`)})
	if err != nil || id != "u-b" {
		t.Fatalf("ID = %q, %v; want u-b, nil", id, err)
	}
	if _, err := ID(context.Background(), &fakeExec{resp: json.RawMessage(`{"viewer":null}`)}); !errors.Is(err, ErrNoViewer) {
		t.Fatalf("null viewer = %v, want ErrNoViewer", err)
	}
	if _, err := ID(context.Background(), &fakeExec{resp: json.RawMessage(`{"viewer":{"id":""}}`)}); !errors.Is(err, ErrNoViewer) {
		t.Fatalf("empty id = %v, want ErrNoViewer", err)
	}
	if _, err := ID(context.Background(), &fakeExec{resp: json.RawMessage(`{}`)}); !errors.Is(err, ErrNoViewer) {
		t.Fatalf("missing viewer = %v, want ErrNoViewer", err)
	}
	boom := errors.New("server unreachable")
	if _, err := ID(context.Background(), &fakeExec{err: boom}); !errors.Is(err, boom) {
		t.Fatalf("executor error = %v, want it to pass through", err)
	}
	f := &fakeExec{resp: json.RawMessage(`{"viewer":{"id":"u-b"}}`)}
	if _, err := ID(context.Background(), f); err != nil {
		t.Fatalf("ID = %v", err)
	}
	if len(f.docs) != 1 || f.docs[0] != Query {
		t.Errorf("queries = %v, want exactly [%s]", f.docs, Query)
	}
}
