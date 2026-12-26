package chatloop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"example.com/garnish/app/chattickets"
	"github.com/ricochet2200/glimmer/inputs"
)

// DefaultMaxSteps bounds one Respond's turns: each StartTurn consumes
// one step, and a turn that still wants tools past the bound ends the
// turn with a step-limit error instead of starting another.
const DefaultMaxSteps = 12

// pollInterval paces the follow timer: while the assistant row streams,
// the loop refetches it this often, so a missed row event cannot stall
// a turn. A var so tests shrink the wait.
var pollInterval = 2 * time.Second

// Loop ties the seams into one turn loop. It implements glimmer's
// inputs.ChatService with no user-interface code: progress arrives as
// sunk chunks, approvals leave through the Approver seam. Use one Loop
// per session; turns run strictly in order.
type Loop struct {
	Store    Store
	Model    Model
	Tools    ToolSource
	Approver Approver
	// Uploader stores staged image files; nil means this chat cannot
	// send images.
	Uploader Uploader
	// System is the turn system prompt ("" falls back to the package
	// prompt). Model is read per Respond from the request context.
	System string
	// Tier asks the plugin for a seat ("strong") instead of a model:
	// when set, every turn sends it and no model, whatever the request
	// context names. Empty means the model from the request context.
	Tier string
	// MaxSteps bounds the turns one Respond may start (<=0 means
	// DefaultMaxSteps).
	MaxSteps int
	// SessionID is the conversation ticket; empty means create on first
	// use, titled from the first message.
	SessionID string
	// SessionOpened is called once, on the goroutine running Respond,
	// right after CreateSession succeeds, with the new session's id and
	// the title it was created with; nil is allowed.
	SessionOpened func(id, title string)

	// pending holds tool results produced but not yet sent, kept across
	// Respond calls so a step limit, cancel or error never loses them;
	// the next StartTurn sends them and clears them.
	pending []ToolResult
}

// maxSteps normalizes the bound.
func (l *Loop) maxSteps() int {
	if l.MaxSteps <= 0 {
		return DefaultMaxSteps
	}
	return l.MaxSteps
}

// system normalizes the prompt: the caller's own, else the package one.
func (l *Loop) system() string {
	if l.System != "" {
		return l.System
	}
	return SystemPrompt
}

// maxInlineFile caps a text attachment inlined into the message text:
// bigger files are refused rather than pasted.
const maxInlineFile = 256 << 10

// stage splits the request's attachments: images upload through the
// Uploader and become Attachments, while UTF-8 files of at most
// maxInlineFile bytes are appended to the text under a File <name>:
// line inside a code fence. It runs before the session is created, so
// a refused attachment writes nothing.
func (l *Loop) stage(ctx context.Context, req inputs.ChatRequest) (text string, atts []Attachment, err error) {
	text = req.Text
	for _, a := range req.Attachments {
		if strings.HasPrefix(a.MIME, "image/") {
			if l.Uploader == nil {
				return "", nil, errors.New("chatloop: this chat cannot send images")
			}
			fileID, err := l.Uploader.Upload(ctx, a.Name, a.MIME, a.Data)
			if err != nil {
				return "", nil, err
			}
			atts = append(atts, Attachment{FileID: fileID, Name: a.Name, MIME: a.MIME})
			continue
		}
		if !utf8.Valid(a.Data) {
			return "", nil, fmt.Errorf("chatloop: %s is not an image or a text file", a.Name)
		}
		if len(a.Data) > maxInlineFile {
			return "", nil, fmt.Errorf("chatloop: %s is larger than 256 KB", a.Name)
		}
		fence := inlineFence(string(a.Data))
		text += "\n\nFile " + a.Name + ":\n" + fence + "\n" + string(a.Data) + "\n" + fence
	}
	return text, atts, nil
}

// inlineFence returns a backtick fence one backtick longer than the
// longest run of backticks in content, and at least three.
func inlineFence(content string) string {
	run, longest := 0, 0
	for _, r := range content {
		if r == '`' {
			run++
			if run > longest {
				longest = run
			}
			continue
		}
		run = 0
	}
	n := longest + 1
	if n < 3 {
		n = 3
	}
	return strings.Repeat("`", n)
}

// Respond implements inputs.ChatService.
func (l *Loop) Respond(ctx context.Context, req inputs.ChatRequest, sink func(inputs.ChatChunk)) error {
	if l.Store == nil || l.Model == nil || l.Tools == nil || l.Approver == nil {
		return errors.New("chatloop: Loop is missing seams")
	}
	text, atts, err := l.stage(ctx, req)
	if err != nil {
		return err
	}
	if l.SessionID == "" {
		title := TitleOf(text)
		id, err := l.Store.CreateSession(ctx, title)
		if err != nil {
			return err
		}
		l.SessionID = id
		if l.SessionOpened != nil {
			l.SessionOpened(id, title)
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	content, attachments := text, atts
	model := req.Context.Get("model")
	if l.Tier != "" {
		model = ""
	}
	// The tool list is sorted by name once per message and the same
	// slice goes out on every turn of it: a provider's prompt cache
	// matches a request prefix byte for byte, and the tool list is part
	// of that prefix, so a source that lists in a different order each
	// call would otherwise miss the cache on every turn.
	tools := append([]Tool(nil), l.Tools.Tools(ctx)...)
	sort.SliceStable(tools, func(i, j int) bool { return tools[i].Name < tools[j].Name })
	defs := make([]ToolDef, 0, len(tools))
	byName := make(map[string]Tool, len(tools))
	for _, t := range tools {
		defs = append(defs, ToolDef{Name: t.Name, Description: t.Description, Parameters: t.InputSchema})
		byName[t.Name] = t
	}
	var results []string
	turns := 0
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if turns >= l.maxSteps() {
			return fmt.Errorf("chatloop: step limit of %d reached without an answer", l.maxSteps())
		}
		messageID, err := l.Model.StartTurn(ctx, TurnRequest{
			SessionID:   l.SessionID,
			Model:       model,
			Tier:        l.Tier,
			System:      l.system(),
			Tools:       defs,
			Content:     content,
			Attachments: attachments,
			ToolResults: append([]ToolResult(nil), l.pending...),
		})
		if err != nil {
			return err
		}
		l.pending = nil
		content, attachments = "", nil
		turns++
		row, err := l.follow(ctx, l.SessionID, messageID, sink)
		if err != nil {
			return err
		}
		switch row.Status {
		case "error":
			if row.Error == "" {
				return errors.New("chatloop: the turn failed")
			}
			return errors.New(row.Error)
		case "stopped":
			return nil
		}
		if len(row.ToolCalls) == 0 {
			if augmented := withSources(row.Content, results); augmented != row.Content {
				row.Content = augmented
				sink(inputs.ChatChunk{Rows: chunkRows(messageID, row, nil)})
			}
			return nil
		}
		outcomes := make(map[string]toolOutcome, len(row.ToolCalls))
		for _, call := range row.ToolCalls {
			if err := ctx.Err(); err != nil {
				return err
			}
			result, outcome, err := l.runTool(ctx, byName, call)
			if err != nil {
				return err
			}
			results = append(results, result)
			l.pending = append(l.pending, ToolResult{CallID: call.ID, Name: call.Name, Text: result, Outcome: outcome})
			o := toolOutcome{status: "done", detail: result}
			if outcome == OutcomeError {
				o.status = "error"
			} else {
				o.filed = filedIDs(call.Name, result)
			}
			outcomes[call.ID] = o
			sink(inputs.ChatChunk{Rows: chunkRows(messageID, row, outcomes)})
		}
	}
}

// toolOutcome is one executed call's sunk state: its tool row's status,
// the result text shown in the row's detail, and the ids a mutate created
// (see filedIDs).
type toolOutcome struct {
	status string
	detail string
	filed  []string
}

// runTool runs one assistant-requested call and reports its result as
// tool-row text plus how the call ended. Unknown names, invalid
// arguments, declines and error results all come back as data (the
// outcome says which); only approver breakage and context cancellation
// are Go errors. The outcome is set by the branch taken,
// never read back from the text.
func (l *Loop) runTool(ctx context.Context, byName map[string]Tool, call ToolCall) (string, Outcome, error) {
	def, ok := byName[call.Name]
	if !ok || strings.TrimSpace(call.Name) == "" {
		return fmt.Sprintf("unknown tool %q: it is not in this session's tool list", call.Name), OutcomeError, nil
	}
	args, ok := normalizeArgs(call.Arguments)
	if !ok {
		return fmt.Sprintf("invalid arguments for %q: not valid JSON", call.Name), OutcomeError, nil
	}
	if !mayRunWithoutAsking(def) {
		allow, err := l.Approver.Approve(ctx, call.Name, approveSummary(call), call.Arguments)
		if err != nil {
			return "", "", err
		}
		if !allow {
			return "The person declined this tool call.", OutcomeDeclined, nil
		}
	}
	text, isErr, err := l.Tools.Call(ctx, call.Name, args)
	if err != nil {
		if ctx.Err() != nil {
			return "", "", ctx.Err()
		}
		return fmt.Sprintf("tool %q failed: %s", call.Name, err), OutcomeError, nil
	}
	if isErr {
		return text, OutcomeError, nil
	}
	return text, OutcomeOK, nil
}

// follow sinks the turn's rows until the assistant row lands: one
// chunk per observed snapshot (thinking, assistant text, one tool row
// per call, all running until executed). Watch events carry refetched
// rows; the timer refetches too, so a missed event cannot stall the
// turn. On context cancellation it stops the in-flight turn and
// returns ctx.Err().
func (l *Loop) follow(ctx context.Context, sessionID, messageID string, sink func(inputs.ChatChunk)) (Row, error) {
	row, err := l.Store.Get(ctx, messageID)
	if err != nil {
		return Row{}, err
	}
	watchCtx, stopWatch := context.WithCancel(ctx)
	defer stopWatch()
	watch := l.Store.Watch(watchCtx, sessionID)
	timer := time.NewTimer(pollInterval)
	defer timer.Stop()
	sink(inputs.ChatChunk{Rows: chunkRows(messageID, row, nil)})
	if row.Terminal() {
		return row, nil
	}
	reset := func() {
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
		timer.Reset(pollInterval)
	}
	for {
		select {
		case <-ctx.Done():
			stopCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			_ = l.Model.StopTurn(stopCtx, sessionID, messageID)
			cancel()
			return Row{}, ctx.Err()
		case r, ok := <-watch:
			if !ok {
				watch = nil
				continue
			}
			if r.ID != messageID {
				continue
			}
			row = r
			sink(inputs.ChatChunk{Rows: chunkRows(messageID, row, nil)})
			if row.Terminal() {
				return row, nil
			}
			reset()
		case <-timer.C:
			timer.Reset(pollInterval)
			r, err := l.Store.Get(ctx, messageID)
			if err != nil {
				return Row{}, err
			}
			row = r
			sink(inputs.ChatChunk{Rows: chunkRows(messageID, row, nil)})
			if row.Terminal() {
				return row, nil
			}
		}
	}
}

// chunkRows builds one turn's sunk rows so far: the thinking row, the
// assistant text row, and one row per tool call (running until its
// outcome lands, then carrying the ids it created under
// Meta[chattickets.MetaFiled]). Ids are the transcript row ids — the assistant row
// id, the thinking suffix of it, and the model's call ids — so every
// chunk updates the same widget rows in place.
func chunkRows(messageID string, row Row, outcomes map[string]toolOutcome) []inputs.ChatMessage {
	rows := make([]inputs.ChatMessage, 0, 2+len(row.ToolCalls))
	if row.Thinking != "" {
		rows = append(rows, inputs.ChatMessage{
			ID:   messageID + "#thinking",
			Role: inputs.ChatRoleThinking,
			Text: row.Thinking,
		})
	}
	rows = append(rows, inputs.ChatMessage{
		ID:   messageID,
		Role: inputs.ChatRoleAssistant,
		Text: row.Content,
	})
	for i, call := range row.ToolCalls {
		id := call.ID
		if id == "" {
			id = fmt.Sprintf("%s#call-%d", messageID, i)
		}
		name := call.Name
		if strings.TrimSpace(name) == "" {
			name = "tool call"
		}
		meta := map[string]string{"status": "running"}
		detail := call.Arguments
		if o, ok := outcomes[call.ID]; ok {
			meta["status"], detail = o.status, o.detail
			// Every chunk rebuilds the row's Meta whole, so the filed key
			// rides each one after the call, not only the first.
			if len(o.filed) > 0 {
				meta[chattickets.MetaFiled] = strings.Join(o.filed, ",")
			}
		}
		rows = append(rows, inputs.ChatMessage{
			ID:     id,
			Role:   inputs.ChatRoleTool,
			Text:   name,
			Detail: detail,
			Meta:   meta,
		})
	}
	return rows
}

// normalizeArgs validates one call's raw arguments: empty means {},
// anything else must be valid JSON.
func normalizeArgs(raw string) (json.RawMessage, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return json.RawMessage("{}"), true
	}
	if !json.Valid([]byte(trimmed)) {
		return nil, false
	}
	return json.RawMessage(trimmed), true
}

// approveSummary renders one proposal as a line: name plus compact
// single-line arguments, truncated past 160 runes.
func approveSummary(call ToolCall) string {
	if strings.TrimSpace(call.Name) == "" {
		return "Tool call"
	}
	args := strings.Join(strings.Fields(call.Arguments), " ")
	if args == "" || args == "{}" {
		return call.Name
	}
	if runes := []rune(args); len(runes) > 160 {
		args = string(runes[:160]) + "…"
	}
	return call.Name + " " + args
}

// TitleOf titles a new session from the first message: its first line,
// trimmed, cut at 80 runes. Empty stays empty — the server files its
// own default.
func TitleOf(text string) string {
	line := text
	if i := strings.IndexByte(line, '\n'); i >= 0 {
		line = line[:i]
	}
	line = strings.TrimSpace(line)
	if runes := []rune(line); len(runes) > 80 {
		line = string(runes[:80])
	}
	return line
}
