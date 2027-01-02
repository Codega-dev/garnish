package designs

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"strings"
	"time"

	"example.com/garnish/app/pagedesign"
	"github.com/ricochet2200/glimmer/canvas"
)

// Handler names of the design-ticket handlers.
const (
	HandlerBundle  = "mci.design.bundle"
	HandlerRevise  = "mci.design.revise"
	HandlerApprove = "mci.design.approve"
	HandlerFile    = "mci.design.file"
	// HandlerSaveDraft stores a draft that a person edited.
	HandlerSaveDraft = "mci.design.draft.save"
	// HandlerStopDraft ends a running draft round.
	HandlerStopDraft = "mci.design.draft.stop"
	// HandlerReopenDraft takes a draft back to review without a round.
	HandlerReopenDraft = "mci.design.draft.reopen"
)

// Kinds a design can be filed as.
const (
	KindPage   = "page"
	KindWidget = "widget"
	KindCard   = "card"
)

// GraphQLRunner runs one GraphQL document and returns its "data"
// payload; *gql.Client satisfies it.
type GraphQLRunner interface {
	Execute(ctx context.Context, document string, vars map[string]any) (json.RawMessage, error)
}

// Client wraps the mci.design.* handlers over the shared plugin transport,
// and writes the Designs row itself (the brief) over GraphQL.
type Client struct {
	Caller  pagedesign.PluginCaller
	GraphQL GraphQLRunner
}

// New builds a Client over caller; a nil caller fails every plugin call,
// and with no GraphQL runner (WithGraphQL) SaveBrief fails.
func New(caller pagedesign.PluginCaller) *Client { return &Client{Caller: caller} }

// WithGraphQL sets the runner SaveBrief writes through and returns c.
func (c *Client) WithGraphQL(g GraphQLRunner) *Client {
	c.GraphQL = g
	return c
}

// Board is one artboard of a round. PNG holds the decoded export bytes,
// empty (with Reason) when the board has none.
type Board struct {
	ID     string
	Title  string
	W, H   int
	PNG    []byte
	Reason string
}

// Image decodes the board's PNG; nil when there is none or it is corrupt.
func (b Board) Image() image.Image {
	if len(b.PNG) == 0 {
		return nil
	}
	img, err := canvas.DecodeImage(b.PNG)
	if err != nil {
		return nil
	}
	return img
}

// Running is the progress of a round or build in flight.
type Running struct {
	State string `json:"state"`
	Since string `json:"since,omitempty"`
	Step  string `json:"step"`
}

// Bundle is the mci.design.bundle reply: one widget or card design as the
// view renders it.
type Bundle struct {
	TicketID      string
	Name          string
	Kind          string
	Repo          string
	File          string
	State         string
	CanvasURL     string
	Boards        []Board
	Anatomy       json.RawMessage
	Questions     []string
	Decisions     []string
	Gaps          []string
	Exports       []string
	Annotations   []pagedesign.Annotation
	Description   string
	ChangeRequest string
	Picked        string
	Running       *Running
	// BriefChanged reports that the brief differs from the one the last
	// round ran with: the next Revise sends it, even with no text.
	BriefChanged bool
	// Draft is the draft's file, "" when the design has none; DraftSamples are
	// its sample rows, and DraftBefore is the draft as the last round found it.
	// DraftLost are the lines of a person's edits that it changed anyway.
	Draft        string
	DraftSamples json.RawMessage
	DraftBefore  string
	DraftLost    []string
}

// BoardByID returns the board with id, or nil.
func (b Bundle) BoardByID(id string) *Board {
	for i := range b.Boards {
		if b.Boards[i].ID == id {
			return &b.Boards[i]
		}
	}
	return nil
}

// HasBoards reports whether any board is listed.
func (b Bundle) HasBoards() bool { return len(b.Boards) > 0 }

type wireBoard struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	W      int    `json:"w"`
	H      int    `json:"h"`
	PNG    string `json:"png"`
	Reason string `json:"reason"`
}

type wireBundle struct {
	OK            bool                    `json:"ok"`
	Error         string                  `json:"error"`
	TicketID      string                  `json:"ticketId"`
	Name          string                  `json:"name"`
	Kind          string                  `json:"kind"`
	Repo          string                  `json:"repo"`
	File          string                  `json:"file"`
	State         string                  `json:"state"`
	CanvasURL     string                  `json:"canvas_url"`
	Boards        []wireBoard             `json:"boards"`
	Anatomy       json.RawMessage         `json:"anatomy"`
	Questions     any                     `json:"questions"`
	Decisions     any                     `json:"decisions"`
	Gaps          any                     `json:"gaps"`
	Exports       any                     `json:"exports"`
	Annotations   []pagedesign.Annotation `json:"annotations"`
	Description   string                  `json:"description"`
	ChangeRequest string                  `json:"change_request"`
	Picked        string                  `json:"picked"`
	Running       *Running                `json:"running"`
	BriefChanged  bool                    `json:"brief_changed"`
	Draft         string                  `json:"draft"`
	DraftSamples  json.RawMessage         `json:"draft_samples"`
	DraftBefore   string                  `json:"draft_before"`
	DraftLost     []string                `json:"draft_lost"`
}

func (c *Client) call(ctx context.Context, handler string, body any) (json.RawMessage, error) {
	if c == nil || c.Caller == nil {
		return nil, fmt.Errorf("designs: no plugin transport")
	}
	return c.Caller.PluginCall(ctx, handler, body)
}

func envelope(raw json.RawMessage, handler string) error {
	var resp struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return fmt.Errorf("designs: %s: %w", handler, err)
	}
	if !resp.OK {
		return fmt.Errorf("designs: %s refused: %s", handler, strings.TrimSpace(resp.Error))
	}
	return nil
}

// Bundle fetches the design under ticketID: mci.design.bundle.
func (c *Client) Bundle(ctx context.Context, ticketID string) (Bundle, error) {
	raw, err := c.call(ctx, HandlerBundle, map[string]any{"ticketId": ticketID})
	if err != nil {
		return Bundle{}, err
	}
	if err := envelope(raw, HandlerBundle); err != nil {
		return Bundle{}, err
	}
	return DecodeBundle(raw)
}

// DecodeBundle reads a mci.design.bundle reply, decoding every board PNG.
func DecodeBundle(raw json.RawMessage) (Bundle, error) {
	var w wireBundle
	if err := json.Unmarshal(raw, &w); err != nil {
		return Bundle{}, fmt.Errorf("designs: %s: %w", HandlerBundle, err)
	}
	b := Bundle{
		TicketID: w.TicketID, Name: w.Name, Kind: w.Kind, Repo: w.Repo, File: w.File, State: w.State,
		CanvasURL: w.CanvasURL, Anatomy: w.Anatomy,
		Questions: Lines(w.Questions), Decisions: Lines(w.Decisions), Gaps: Lines(w.Gaps),
		Exports: Lines(w.Exports), Annotations: w.Annotations, Description: w.Description,
		ChangeRequest: w.ChangeRequest, Picked: w.Picked, Running: w.Running,
		BriefChanged: w.BriefChanged, Draft: w.Draft, DraftSamples: w.DraftSamples, DraftBefore: w.DraftBefore, DraftLost: w.DraftLost,
	}
	for _, wb := range w.Boards {
		bd := Board{ID: wb.ID, Title: wb.Title, W: wb.W, H: wb.H, Reason: wb.Reason}
		if wb.PNG != "" {
			data, err := base64.StdEncoding.DecodeString(wb.PNG)
			if err != nil {
				bd.Reason = "png is not valid base64"
			} else {
				bd.PNG = data
			}
		}
		b.Boards = append(b.Boards, bd)
	}
	return b, nil
}

// Revise posts text as the change request and, when picked is not empty,
// the picked board; the ticket takes the Revise edge: mci.design.revise.
// The text may be empty when the brief changed or the ticket has an open
// board note: the round then receives every open board note. It returns
// the ticket's new state.
func (c *Client) Revise(ctx context.Context, ticketID, text, picked string) (string, error) {
	body := map[string]any{"ticketId": ticketID, "text": text}
	if strings.TrimSpace(picked) != "" {
		body["picked"] = picked
	}
	return c.stateReply(ctx, HandlerRevise, body)
}

// ReviseFile posts a file design's change request with the file's saved
// source and the canvas picture (the PNG as base64) to mci.design.revise.
// It returns the ticket's new state, as Revise does.
func (c *Client) ReviseFile(ctx context.Context, ticketID, text, source string, picture []byte) (string, error) {
	body := map[string]any{
		"ticketId": ticketID,
		"text":     text,
		"source":   source,
		"picture":  base64.StdEncoding.EncodeToString(picture),
	}
	return c.stateReply(ctx, HandlerRevise, body)
}

// SaveDraft makes source the draft of a design in review: mci.design.draft.save. from is
// the draft that the person started from; it is refused when the stored one is another by
// now, and when source does not open and draw.
func (c *Client) SaveDraft(ctx context.Context, ticketID, from, source string) error {
	raw, err := c.call(ctx, HandlerSaveDraft, map[string]any{"ticketId": ticketID, "from": from, "source": source})
	if err != nil {
		return err
	}
	return envelope(raw, HandlerSaveDraft)
}

// StopDraft ends the running draft round: mci.design.draft.stop. The design goes back to
// review with the draft and the notes as they were.
func (c *Client) StopDraft(ctx context.Context, ticketID string) error {
	raw, err := c.call(ctx, HandlerStopDraft, map[string]any{"ticketId": ticketID})
	if err != nil {
		return err
	}
	return envelope(raw, HandlerStopDraft)
}

// ReopenDraft takes a draft that was handed off, or whose round failed, back to review so
// a person can go on with it: mci.design.draft.reopen. No round runs.
func (c *Client) ReopenDraft(ctx context.Context, ticketID string) error {
	raw, err := c.call(ctx, HandlerReopenDraft, map[string]any{"ticketId": ticketID})
	if err != nil {
		return err
	}
	return envelope(raw, HandlerReopenDraft)
}

// Approve takes the Approve edge: mci.design.approve. It returns the
// ticket's new state.
func (c *Client) Approve(ctx context.Context, ticketID string) (string, error) {
	return c.stateReply(ctx, HandlerApprove, map[string]any{"ticketId": ticketID})
}

// FileRequest files a design for an existing file: mci.design.file.
type FileRequest struct {
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Repo    string `json:"repo"`
	Brief   string `json:"brief"`
	Project string `json:"project"`
	File    string `json:"file"`
	Source  string `json:"source"`
}

// File files a design for an existing file, in review, with no round: it
// returns the new ticket id. A reply with ok false returns its error text.
func (c *Client) File(ctx context.Context, req FileRequest) (ticketID string, err error) {
	raw, err := c.call(ctx, HandlerFile, req)
	if err != nil {
		return "", err
	}
	var resp struct {
		OK       bool   `json:"ok"`
		Error    string `json:"error"`
		TicketID string `json:"ticketId"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return "", fmt.Errorf("designs: %s: %w", HandlerFile, err)
	}
	if !resp.OK {
		return "", fmt.Errorf("%s", strings.TrimSpace(resp.Error))
	}
	return resp.TicketID, nil
}

// FileDesign is one Designs ticket as the file link bar reads it.
type FileDesign struct {
	ID    string
	Name  string
	Kind  string
	State string
	Repo  string
	File  string
	// Executor is what draws its rounds: ExecutorDraft for a glimmer file.
	Executor  string
	UpdatedAt time.Time
}

// ExecutorDraft is the executor of a design whose rounds are drafts of its file.
const ExecutorDraft = "draft"

const QueryForFile = `query($repo:String!, $file:String!){ designs(filter:{repo:{_eq:$repo}, file:{_eq:$file}}, orderBy:[{field:UPDATED_AT, direction:DESC}]) { id name designKind executor repo file updatedAt state { name } } }`

const QueryByID = `query($id:ID!){ designs(filter:{id:{_eq:$id}}) { id name designKind executor repo file updatedAt state { name } } }`

type fileDesignRow struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Kind      string `json:"designKind"`
	Executor  string `json:"executor"`
	Repo      string `json:"repo"`
	File      string `json:"file"`
	UpdatedAt string `json:"updatedAt"`
	State     *struct {
		Name string `json:"name"`
	} `json:"state"`
}

func decodeFileDesigns(raw json.RawMessage, key string) ([]FileDesign, error) {
	var resp struct {
		Designs []fileDesignRow `json:"designs"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("designs: %s: %w", key, err)
	}
	out := make([]FileDesign, 0, len(resp.Designs))
	for _, r := range resp.Designs {
		d := FileDesign{ID: r.ID, Name: r.Name, Kind: r.Kind, Executor: r.Executor, Repo: r.Repo, File: r.File}
		if r.State != nil {
			d.State = r.State.Name
		}
		if r.UpdatedAt != "" {
			if t, err := time.Parse(time.RFC3339, r.UpdatedAt); err == nil {
				d.UpdatedAt = t
			}
		}
		out = append(out, d)
	}
	return out, nil
}

// ForFile reads the Designs tickets whose repo and file equal the arguments,
// newest updatedAt first, with the state's name. A client with no GraphQL
// runner fails instead of panicking.
func (c *Client) ForFile(ctx context.Context, repo, file string) ([]FileDesign, error) {
	if c == nil || c.GraphQL == nil {
		return nil, fmt.Errorf("designs: no GraphQL transport")
	}
	raw, err := c.GraphQL.Execute(ctx, QueryForFile, map[string]any{"repo": repo, "file": file})
	if err != nil {
		return nil, fmt.Errorf("designs: designs: %w", err)
	}
	return decodeFileDesigns(raw, "designs")
}

// ByID reads one design by ticket id, with the state's name. A client with
// no GraphQL runner fails instead of panicking.
func (c *Client) ByID(ctx context.Context, ticketID string) (FileDesign, error) {
	if c == nil || c.GraphQL == nil {
		return FileDesign{}, fmt.Errorf("designs: no GraphQL transport")
	}
	raw, err := c.GraphQL.Execute(ctx, QueryByID, map[string]any{"id": ticketID})
	if err != nil {
		return FileDesign{}, fmt.Errorf("designs: designs: %w", err)
	}
	rows, err := decodeFileDesigns(raw, "designs")
	if err != nil {
		return FileDesign{}, err
	}
	if len(rows) == 0 {
		return FileDesign{}, fmt.Errorf("designs: no design %s", ticketID)
	}
	return rows[0], nil
}

// MutationSaveBrief writes a Designs row's description: the design's brief.
const MutationSaveBrief = `mutation($id: ID!, $in: DesignsUpdateInput!){ updateDesigns(id:$id, input:$in){ id } }`

// SaveBrief writes text as the Designs row's description (the brief mci
// sends the designer on every round) through updateDesigns. A client with
// no GraphQL runner fails instead of panicking.
func (c *Client) SaveBrief(ctx context.Context, ticketID, text string) error {
	if c == nil || c.GraphQL == nil {
		return fmt.Errorf("designs: no GraphQL transport")
	}
	raw, err := c.GraphQL.Execute(ctx, MutationSaveBrief, map[string]any{
		"id": ticketID,
		"in": map[string]any{"description": text},
	})
	if err != nil {
		return fmt.Errorf("designs: updateDesigns: %w", err)
	}
	var resp struct {
		UpdateDesigns *struct {
			ID string `json:"id"`
		} `json:"updateDesigns"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return fmt.Errorf("designs: updateDesigns: %w", err)
	}
	if resp.UpdateDesigns == nil {
		return fmt.Errorf("designs: updateDesigns returned no row for %s", ticketID)
	}
	return nil
}

func (c *Client) stateReply(ctx context.Context, handler string, body any) (string, error) {
	raw, err := c.call(ctx, handler, body)
	if err != nil {
		return "", err
	}
	if err := envelope(raw, handler); err != nil {
		return "", err
	}
	var resp struct {
		State string `json:"state"`
	}
	_ = json.Unmarshal(raw, &resp)
	return resp.State, nil
}

// Lines flattens a loosely typed list (strings, or objects carrying
// text/title/question/decision/summary/name/id) into one line per entry.
func Lines(v any) []string {
	list, ok := v.([]any)
	if !ok {
		if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
			return []string{strings.TrimSpace(s)}
		}
		return nil
	}
	var out []string
	for _, e := range list {
		if s := line(e); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func line(e any) string {
	switch t := e.(type) {
	case string:
		return strings.TrimSpace(t)
	case map[string]any:
		var parts []string
		for _, k := range []string{"question", "decision", "title", "name", "text", "summary", "gap", "answer", "ruling", "reason"} {
			if s, ok := t[k].(string); ok && strings.TrimSpace(s) != "" {
				parts = append(parts, strings.TrimSpace(s))
			}
		}
		if len(parts) == 0 {
			if s, ok := t["id"].(string); ok {
				return s
			}
			return ""
		}
		return strings.Join(parts, " — ")
	}
	return ""
}
