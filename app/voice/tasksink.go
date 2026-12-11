package voice

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"example.com/garnish/app/bugintake"
	"example.com/garnish/app/taskintake"
)

// Executor is the narrow GraphQL surface the task sink needs; *gql.Client
// satisfies it, tests substitute a fake. It is also a taskintake.Executor, so
// the sink resolves and creates the Task ticket through taskintake — the one
// place the Task ticket shape (createTasks, the tasks workflow states) is
// spelled out, shared with the make-ticket button.
type Executor interface {
	Execute(ctx context.Context, document string, vars map[string]any) (json.RawMessage, error)
}

// Uploader stores one blob as an omni Files row and returns the row id;
// *omnifs.FilesFS satisfies it, tests substitute a fake.
type Uploader interface {
	UploadBytes(ctx context.Context, folder, filename, mimeType string, data []byte) (string, error)
}

// ExecutorFunc adapts a resolving closure to Executor, so a sink built
// once follows the current server across project switches instead of
// pinning the client it was constructed with.
type ExecutorFunc func(ctx context.Context, document string, vars map[string]any) (json.RawMessage, error)

// Execute runs f.
func (f ExecutorFunc) Execute(ctx context.Context, document string, vars map[string]any) (json.RawMessage, error) {
	return f(ctx, document, vars)
}

// UploaderFunc adapts a resolving closure to Uploader, for the same
// follow-the-server reason as ExecutorFunc.
type UploaderFunc func(ctx context.Context, folder, filename, mimeType string, data []byte) (string, error)

// UploadBytes runs f.
func (f UploaderFunc) UploadBytes(ctx context.Context, folder, filename, mimeType string, data []byte) (string, error) {
	return f(ctx, folder, filename, mimeType, data)
}

// audioSource is the capture surface the sink drives; *Recorder satisfies
// it, tests substitute a fake so no WASAPI session starts under `go test`.
type audioSource interface {
	Start() error
	Stop() ([]byte, error)
}

const (
	finalTitle = "Voice task"

	openStateName = "open"

	uploadFolder = "voice"
	attachKind   = "audio"

	downTimeout    = 15 * time.Second
	releaseTimeout = 60 * time.Second // upload of a long recording dominates
)

// downResult is what the press pipeline hands the release pipeline.
type downResult struct {
	refs      *taskintake.Refs
	recording bool // rec.Start succeeded; Stop/upload are meaningful
}

// TaskSink turns one press-and-hold of the global voice hotkey into an omni
// ticket: on press it resolves ids, cues, and starts capturing; on release
// it stops capture, uploads the WAV, creates the Task ticket in "open" with
// the audio attached. Every step is async off the caller's goroutine; any
// failure stops the pipeline — a failed session files a bug ticket in
// "detected" (triage decides retry-or-dismiss), so failure evidence is a
// trackable ticket, never a crash and never a silent log line.
//
// **invariant:** at most one session (press → release pipeline finished) is
// in flight — OnDown while one is active is ignored, and OnUp without a
// matching OnDown is ignored.
// **invariant:** every WAV this sink uploads satisfies ValidateWAV — audio in
// any other format is refused with a bug ticket naming the reason, never
// uploaded.
// **invariant:** state/group/owner ids are cached only after a
// fully successful resolution, so a not-yet-converged tasks workflow degrades to
// a logged no-op and is re-tried on the next press.
type TaskSink struct {
	exec Executor
	up   Uploader
	rec  audioSource

	// cue hooks default to StartCue/StopCue; tests silence them.
	cueStart, cueStop func()

	// OnRecordingStarted, when set, fires once per session at the moment
	// capture is actually rolling — the in-app "recording" affordance hangs
	// off it. Called from a background goroutine; the callback marshals to
	// the UI itself.
	OnRecordingStarted func()
	// OnRecordingStopped, when set, fires once per session that fired
	// OnRecordingStarted, as capture ends (hotkey released). Same goroutine
	// rules as OnRecordingStarted.
	OnRecordingStopped func()

	mu     sync.Mutex
	active bool
	down   chan downResult // non-nil exactly while a hold is active

	refsMu sync.Mutex
	refs   *taskintake.Refs

	wg sync.WaitGroup // tracks pipeline goroutines; tests Wait on it
}

// SetRecordingCue installs the recording started/stopped callbacks.
func (s *TaskSink) SetRecordingCue(started, stopped func()) {
	s.OnRecordingStarted = started
	s.OnRecordingStopped = stopped
}

// NewTaskSink returns a sink filing tickets through exec and audio through
// up, capturing with a fresh Recorder.
func NewTaskSink(exec Executor, up Uploader) *TaskSink {
	return &TaskSink{
		exec:     exec,
		up:       up,
		rec:      NewRecorder(),
		cueStart: StartCue,
		cueStop:  StopCue,
	}
}

// OnDown begins a session: resolve ids, cue, and start capture — all on a
// background goroutine so the hotkey thread returns immediately. A press
// while a session is active is ignored. No ticket exists yet: it is filed
// on release, once there is audio to attach.
func (s *TaskSink) OnDown() {
	s.mu.Lock()
	if s.active {
		s.mu.Unlock()
		log.Printf("voice: hotkey pressed while a session is active; ignored")
		return
	}
	s.active = true
	ch := make(chan downResult, 1)
	s.down = ch
	s.mu.Unlock()

	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		ch <- s.beginSession()
	}()
}

// OnUp ends the session: stop capture, upload, file, attach — again on a
// background goroutine, sequenced after the press pipeline via the
// session channel. A release without an active session is ignored.
func (s *TaskSink) OnUp() {
	s.mu.Lock()
	ch := s.down
	s.down = nil
	s.mu.Unlock()
	if ch == nil {
		return
	}
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		s.finishSession(<-ch)
		s.mu.Lock()
		s.active = false
		s.mu.Unlock()
	}()
}

func (s *TaskSink) beginSession() downResult {
	ctx, cancel := context.WithTimeout(context.Background(), downTimeout)
	defer cancel()

	refs, err := s.resolveRefs(ctx)
	if err != nil {
		log.Printf("voice: task not filed: %v", err)
		return downResult{}
	}
	s.cueStart()
	if err := s.rec.Start(); err != nil {
		s.fileFailure(refs, "Voice capture failed", err.Error())
		return downResult{}
	}
	if s.OnRecordingStarted != nil {
		s.OnRecordingStarted()
	}
	return downResult{refs: refs, recording: true}
}

func (s *TaskSink) finishSession(d downResult) {
	if !d.recording {
		return // press pipeline already logged why
	}
	s.cueStop()
	wav, err := s.rec.Stop()
	if s.OnRecordingStopped != nil {
		s.OnRecordingStopped()
	}
	if err != nil {
		s.fileFailure(d.refs, "Voice capture failed", err.Error())
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), releaseTimeout)
	defer cancel()

	// Converting to the transport format is the CLIENT's job (see wav.go), so
	// audio that does not conform is a defect on this side of the wire — and
	// this is the last boundary that can still say so. The ears model would
	// not reject mis-declared audio; it would transcribe it as noise, and a
	// plausible-looking wrong transcript is far harder to trace back than a
	// refused upload. The check earns its keep because the sink accepts any
	// audioSource, not only the Recorder that guarantees the format.
	if err := ValidateWAV(wav); err != nil {
		s.fileFailure(d.refs, "Voice recording discarded", err.Error())
		return
	}

	name := fmt.Sprintf("task-%d.wav", time.Now().UnixMilli())
	fileID, err := s.up.UploadBytes(ctx, uploadFolder, name, "audio/wav", wav)
	if err != nil {
		s.fileFailure(d.refs, "Voice recording upload failed",
			fmt.Sprintf("%v — %d bytes of audio were lost", err, len(wav)))
		return
	}
	ticketID, err := s.createTicket(ctx, d.refs, fileID)
	if err != nil {
		log.Printf("voice: create ticket (audio file %s orphaned): %v", fileID, err)
		s.fileFailure(d.refs, "Voice task could not be filed",
			fmt.Sprintf("%v — audio uploaded as file %s but no ticket exists for it", err, fileID))
		return
	}
	if err := s.attach(ctx, d.refs, ticketID, fileID); err != nil {
		log.Printf("voice: attach %s to ticket %s: %v", fileID, ticketID, err)
		s.comment(ctx, d.refs, ticketID,
			fmt.Sprintf("voice recording uploaded as file %s but attaching failed: %v", fileID, err))
		return
	}
	log.Printf("voice: filed ticket %s (%s)", ticketID, name)
}

// fileFailure files a failed session as a triageable bug: a human looks,
// retries or dismisses. A failed capture is evidence of an ops problem,
// not a defect in code — filing in detected (not confirmed) keeps AI
// fix-drafting away from microphones.
func (s *TaskSink) fileFailure(refs *taskintake.Refs, title, detail string) {
	if refs == nil {
		log.Printf("voice: %s: %s (no refs to file with)", title, detail)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), downTimeout)
	defer cancel()
	id, err := bugintake.FileDetected(ctx, s.exec, bugintake.Spec{
		Title:       title,
		Description: detail,
	})
	if err != nil {
		log.Printf("voice: file failure ticket: %v", err)
		return
	}
	log.Printf("voice: filed failure ticket %s", id)
}

// resolveRefs resolves the tasks workflow's open state and the
// attribution group/owner through taskintake — the shared source of truth
// for the Task ticket shape — once, cached on success. (Caching only on success
// matters because the tasks workflow may be converged after garnish boots, so a miss
// is retried on the next press.)
func (s *TaskSink) resolveRefs(ctx context.Context) (*taskintake.Refs, error) {
	s.refsMu.Lock()
	defer s.refsMu.Unlock()
	if s.refs != nil {
		return s.refs, nil
	}
	r, err := taskintake.Resolve(ctx, s.exec)
	if err != nil {
		return nil, err
	}
	if r.States[openStateName] == "" {
		return nil, fmt.Errorf("tasks workflow lacks %q state", openStateName)
	}
	s.refs = &r
	return s.refs, nil
}

// createTicket files the Task in "open" through taskintake, so the
// createTasks shape lives in exactly one place (shared with the
// make-ticket button). A voice task carries no scope/skill — it is a general
// agent task. Upload runs first, so the description names the audio file the
// ticket arrives with.
func (s *TaskSink) createTicket(ctx context.Context, refs *taskintake.Refs, fileID string) (string, error) {
	return taskintake.CreateWithRefs(ctx, s.exec, *refs, taskintake.Spec{
		Title:       finalTitle,
		Description: fmt.Sprintf("Voice task recorded. Audio attached as file %s; transcribe it to recover the request.", fileID),
	}, openStateName)
}

func (s *TaskSink) attach(ctx context.Context, refs *taskintake.Refs, ticketID, fileID string) error {
	_, err := s.exec.Execute(ctx,
		`mutation($in: TicketAttachmentsCreateInput!){ createTicketAttachments(input:$in){ id } }`,
		map[string]any{"in": map[string]any{
			"groupId":  refs.GroupID,
			"ticketId": ticketID,
			"fileId":   fileID,
			"kind":     attachKind,
		}})
	return err
}

// comment leaves failure evidence on the ticket, best-effort: the comments
// table may not exist on every server, so an error here is only logged.
// Author attribution mirrors the chat path: the first HUMAN user, since
// author_id is non-null.
func (s *TaskSink) comment(ctx context.Context, refs *taskintake.Refs, ticketID, body string) {
	authorID, err := firstHumanUserID(ctx, s.exec)
	if err != nil {
		log.Printf("voice: comment author on ticket %s (best-effort): %v", ticketID, err)
		return
	}
	_, err = s.exec.Execute(ctx,
		`mutation($in: TicketCommentsCreateInput!){ createTicketComments(input:$in){ id } }`,
		map[string]any{"in": map[string]any{
			"groupId":  refs.GroupID,
			"ticketId": ticketID,
			"authorId": authorID,
			"body":     body,
		}})
	if err != nil {
		log.Printf("voice: comment on ticket %s (best-effort): %v", ticketID, err)
	}
}

// firstHumanUserID returns the human user writes attribute to: the first
// HUMAN user visible to the key, mirroring intake's owner rule. Enum
// wire form varies by server, so the kind matches case-insensitively.
func firstHumanUserID(ctx context.Context, exec Executor) (string, error) {
	raw, err := exec.Execute(ctx, `{ users { id kind } }`, nil)
	if err != nil {
		return "", err
	}
	var resp struct {
		Users []struct {
			ID   string `json:"id"`
			Kind string `json:"kind"`
		} `json:"users"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return "", fmt.Errorf("decode users: %w", err)
	}
	for _, u := range resp.Users {
		if strings.EqualFold(u.Kind, "human") {
			return u.ID, nil
		}
	}
	return "", fmt.Errorf("no HUMAN user on the server to attribute the comment to")
}
