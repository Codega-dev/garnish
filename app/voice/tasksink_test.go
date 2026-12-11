package voice

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
)

const (
	openStID  = "st-open"
	groupID   = "g-1"
	humanID   = "u-human"
	ticketID  = "tick-0001-aaaa"
	bugID     = "bug-0001-bbbb"
	fileRowID = "file-77"
)

// fakeExec answers the sink's queries with canned rows and records every
// document + vars for payload-shape assertions.
type fakeExec struct {
	mu         sync.Mutex
	docs       []string
	vars       []map[string]any
	noTasks    bool // the tasks workflow is not converged yet
	taskStates int  // tasks-workflow lookups, to pin the cache
	attachErr  error
	createErr  error
}

func (f *fakeExec) Execute(_ context.Context, doc string, vars map[string]any) (json.RawMessage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.docs = append(f.docs, doc)
	f.vars = append(f.vars, vars)
	switch {
	case strings.Contains(doc, "workflowStates"):
		if k, _ := vars["k"].(string); k != "tasks" {
			return json.RawMessage(`{"workflowStates":[{"id":"st-detected","name":"detected"},{"id":"st-confirmed","name":"confirmed"}]}`), nil
		}
		f.taskStates++
		if f.noTasks {
			return json.RawMessage(`{"workflowStates":[]}`), nil
		}
		return json.RawMessage(`{"workflowStates":[{"id":"` + openStID + `","name":"open"},{"id":"st-done","name":"done"}]}`), nil
	case strings.Contains(doc, "groups"):
		return json.RawMessage(`{"groups":[{"id":"` + groupID + `"}]}`), nil
	case strings.Contains(doc, "users"):
		return json.RawMessage(`{"users":[{"id":"u-agent","kind":"agent"},{"id":"` + humanID + `","kind":"human"}]}`), nil
	case strings.Contains(doc, "createTicketAttachments"):
		if f.attachErr != nil {
			return nil, f.attachErr
		}
		return json.RawMessage(`{"createTicketAttachments":{"id":"att-1"}}`), nil
	case strings.Contains(doc, "createTicketComments"):
		return json.RawMessage(`{"createTicketComments":{"id":"c-1"}}`), nil
	case strings.Contains(doc, "createTasks"):
		if f.createErr != nil {
			return nil, f.createErr
		}
		return json.RawMessage(`{"createTasks":{"id":"` + ticketID + `"}}`), nil
	case strings.Contains(doc, "createBugs"):
		return json.RawMessage(`{"createBugs":{"id":"` + bugID + `"}}`), nil
	}
	return nil, fmt.Errorf("fakeExec: unexpected document: %s", doc)
}

// varsFor returns the vars of the first executed document containing marker,
// or nil.
func (f *fakeExec) varsFor(marker string) map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i, d := range f.docs {
		if strings.Contains(d, marker) {
			return f.vars[i]
		}
	}
	return nil
}

func (f *fakeExec) countDocs(marker string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, d := range f.docs {
		if strings.Contains(d, marker) {
			n++
		}
	}
	return n
}

// fakeUp records the upload and returns a fixed Files row id.
type fakeUp struct {
	mu       sync.Mutex
	folder   string
	filename string
	mime     string
	size     int
	calls    int
	upErr    error
}

func (f *fakeUp) UploadBytes(_ context.Context, folder, filename, mimeType string, data []byte) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if f.upErr != nil {
		return "", f.upErr
	}
	f.folder, f.filename, f.mime, f.size = folder, filename, mimeType, len(data)
	return fileRowID, nil
}

// fakeRec hands back a canned WAV so no real capture backend runs in tests.
// It must be the transport format: the sink refuses to upload anything else,
// so a fake in the device's mix format would be testing the reject path.
type fakeRec struct {
	mu       sync.Mutex
	started  int
	stopped  int
	startErr error
	stopErr  error
	wav      []byte // nil = a valid 10ms silent recording
}

func (f *fakeRec) Start() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.started++
	return f.startErr
}

func (f *fakeRec) Stop() ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stopped++
	if f.stopErr != nil {
		return nil, f.stopErr
	}
	if f.wav != nil {
		return f.wav, nil
	}
	return wavFile(SampleRate, BitsPerSample, Channels, make([]byte, SampleRate/100*2)), nil
}

func newTestSink(exec *fakeExec, up *fakeUp, rec *fakeRec) *TaskSink {
	s := NewTaskSink(exec, up)
	s.rec = rec
	s.cueStart, s.cueStop = func() {}, func() {} // no Beep under go test
	return s
}

// press runs one full press-and-release session and waits for both
// pipelines to finish.
func press(s *TaskSink) {
	s.OnDown()
	s.OnUp()
	s.wg.Wait()
}

func TestSessionCreatesTicketInOpenState(t *testing.T) {
	exec, up, rec := &fakeExec{}, &fakeUp{}, &fakeRec{}
	press(newTestSink(exec, up, rec))

	in, ok := exec.varsFor("createTasks(")["in"].(map[string]any)
	if !ok {
		t.Fatalf("createTasks was not executed with an input object; docs: %v", exec.docs)
	}
	want := map[string]any{
		"title":       finalTitle,
		"groupId":     groupID,
		"stateId":     openStID,
		"ownerUserId": humanID,
	}
	for k, v := range want {
		if in[k] != v {
			t.Errorf("createTasks input %s = %v, want %v", k, in[k], v)
		}
	}
	if rec.started != 1 {
		t.Errorf("recorder started %d times, want 1", rec.started)
	}
}

func TestSessionUploadsAndAttachesRecording(t *testing.T) {
	exec, up, rec := &fakeExec{}, &fakeUp{}, &fakeRec{}
	press(newTestSink(exec, up, rec))

	if up.calls != 1 {
		t.Fatalf("upload calls = %d, want 1", up.calls)
	}
	if up.folder != uploadFolder || up.mime != "audio/wav" || up.size == 0 {
		t.Errorf("upload = folder %q mime %q size %d, want folder %q mime audio/wav non-empty",
			up.folder, up.mime, up.size, uploadFolder)
	}
	wantPrefix := "task-"
	if !strings.HasPrefix(up.filename, wantPrefix) || !strings.HasSuffix(up.filename, ".wav") {
		t.Errorf("upload filename = %q, want task-<unixms>.wav", up.filename)
	}

	in, ok := exec.varsFor("createTicketAttachments(")["in"].(map[string]any)
	if !ok {
		t.Fatalf("createTicketAttachments was not executed; docs: %v", exec.docs)
	}
	want := map[string]any{
		"groupId":  groupID,
		"ticketId": ticketID,
		"fileId":   fileRowID,
		"kind":     attachKind,
	}
	for k, v := range want {
		if in[k] != v {
			t.Errorf("attachment input %s = %v, want %v", k, in[k], v)
		}
	}
}

// A failed session files a triageable bug instead of leaving a recording
// ticket behind: capture, validation, upload, and create failures each
// land a bug the human triages, so failure evidence is trackable.
func TestSessionFailuresFileBugs(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(exec *fakeExec, up *fakeUp, rec *fakeRec)
	}{
		{"capture", func(_ *fakeExec, _ *fakeUp, rec *fakeRec) { rec.startErr = errors.New("no mic") }},
		{"stop", func(_ *fakeExec, _ *fakeUp, rec *fakeRec) {
			rec.stopErr = errors.New("device lost")
		}},
		{"upload", func(_ *fakeExec, up *fakeUp, _ *fakeRec) { up.upErr = errors.New("disk full") }},
		{"create", func(exec *fakeExec, _ *fakeUp, _ *fakeRec) { exec.createErr = errors.New("db down") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			exec, up, rec := &fakeExec{}, &fakeUp{}, &fakeRec{}
			tc.setup(exec, up, rec)
			press(newTestSink(exec, up, rec))

			in, ok := exec.varsFor("createBugs(")["in"].(map[string]any)
			if !ok {
				t.Fatalf("no bug filed for %s failure; docs: %v", tc.name, exec.docs)
			}
			if in["title"] == "" || in["description"] == "" {
				t.Errorf("bug input = %v, want titled failure evidence", in)
			}
		})
	}
}

func TestSecondPressWhileActiveIsIgnored(t *testing.T) {
	exec, up, rec := &fakeExec{}, &fakeUp{}, &fakeRec{}
	s := newTestSink(exec, up, rec)
	s.OnDown()
	s.OnDown() // overlap: must not start a second session
	s.OnUp()
	s.wg.Wait()

	if n := exec.countDocs("createTasks("); n != 1 {
		t.Errorf("createTasks executed %d times, want 1", n)
	}
	if rec.started != 1 {
		t.Errorf("recorder started %d times, want 1", rec.started)
	}
}

func TestReleaseWithoutPressIsIgnored(t *testing.T) {
	exec, up, rec := &fakeExec{}, &fakeUp{}, &fakeRec{}
	s := newTestSink(exec, up, rec)
	s.OnUp()
	s.wg.Wait()
	if len(exec.docs) != 0 || up.calls != 0 || rec.stopped != 0 {
		t.Errorf("stray release ran work: docs %v, uploads %d, stops %d", exec.docs, up.calls, rec.stopped)
	}
}

func TestUnconvergedTasksWorkflowDegradesAndRetries(t *testing.T) {
	exec, up, rec := &fakeExec{}, &fakeUp{}, &fakeRec{}
	exec.noTasks = true
	s := newTestSink(exec, up, rec)
	press(s)

	if n := exec.countDocs("createTasks("); n != 0 {
		t.Fatalf("createTasks executed %d times with no tasks workflow, want 0", n)
	}
	if rec.started != 0 || up.calls != 0 {
		t.Errorf("recording/upload ran without a tasks workflow: starts %d, uploads %d", rec.started, up.calls)
	}

	// Workflow converged later (mci seeds it): the next press
	// must re-resolve rather than serve a cached miss.
	exec.mu.Lock()
	exec.noTasks = false
	exec.mu.Unlock()
	press(s)
	if n := exec.countDocs("createTasks("); n != 1 {
		t.Errorf("createTasks executed %d times after the tasks workflow appeared, want 1", n)
	}
}

func TestAttachFailureCommentsOnTask(t *testing.T) {
	exec, up, rec := &fakeExec{}, &fakeUp{}, &fakeRec{}
	exec.attachErr = errors.New("boom")
	press(newTestSink(exec, up, rec))

	in, ok := exec.varsFor("createTicketComments(")["in"].(map[string]any)
	if !ok {
		t.Fatalf("no best-effort comment after attach failure; docs: %v", exec.docs)
	}
	if in["ticketId"] != ticketID || in["groupId"] != groupID {
		t.Errorf("comment input = %v, want ticketId %s groupId %s", in, ticketID, groupID)
	}
	if in["authorId"] != humanID {
		t.Errorf("comment authorId = %v, want the HUMAN user %s", in["authorId"], humanID)
	}
	if body, _ := in["body"].(string); !strings.Contains(body, fileRowID) {
		t.Errorf("comment body %q does not reference uploaded file %s", in["body"], fileRowID)
	}
}

// TestSessionRefusesNonTransportFormatRecording pins the upload gate. Format
// conversion is the client's job, so audio that skipped it must not reach the
// store — the ears model would transcribe a mis-declared recording as noise
// rather than reject it, and the ticket would carry a plausible wrong
// transcript with nothing to trace it back to.
func TestSessionRefusesNonTransportFormatRecording(t *testing.T) {
	exec, up := &fakeExec{}, &fakeUp{}
	// Unconverted device audio, differing from the transport format in the
	// sample rate alone, so the refusal names that one cause.
	rec := &fakeRec{wav: wavFile(48000, BitsPerSample, Channels, make([]byte, 960))}
	press(newTestSink(exec, up, rec))

	if up.calls != 0 {
		t.Errorf("upload calls = %d, want 0 — a 48 kHz recording must never be uploaded", up.calls)
	}
	if n := exec.countDocs("createTicketAttachments("); n != 0 {
		t.Errorf("attachment executed %d times, want 0", n)
	}
	if n := exec.countDocs("createTasks("); n != 0 {
		t.Errorf("task created from refused audio (%d createTasks), want 0", n)
	}
	in, ok := exec.varsFor("createBugs(")["in"].(map[string]any)
	if !ok {
		t.Fatalf("no bug filed for refused audio; docs: %v", exec.docs)
	}
	if body, _ := in["description"].(string); !strings.Contains(body, "48000 Hz") {
		t.Errorf("bug description %q does not name the offending sample rate", in["body"])
	}
}

func TestRefsResolvedOnceAcrossSessions(t *testing.T) {
	exec, up, rec := &fakeExec{}, &fakeUp{}, &fakeRec{}
	s := newTestSink(exec, up, rec)
	press(s)
	press(s)
	exec.mu.Lock()
	n := exec.taskStates
	exec.mu.Unlock()
	if n != 1 {
		t.Errorf("tasks workflow resolved %d times across two sessions, want 1 (cached)", n)
	}
	if n := exec.countDocs("createTasks("); n != 2 {
		t.Errorf("createTasks executed %d times, want 2", n)
	}
}
