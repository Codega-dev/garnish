package chatpanel

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"example.com/garnish/app/chatbackend"
	"example.com/garnish/app/chatprofiles"
	"example.com/garnish/app/server/gql"
	"example.com/omni/omnichat"
	"github.com/ricochet2200/glimmer/browser"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/llmchat"
)

// Panel is one conversation with the assistant, under a chat profile. Its text and the
// answers are kept on the server as a conversation of the person's.
//
// **invariant:** posted is the only state another goroutine touches, and the widgets
// change on the UI goroutine only.
// **invariant:** after Close nothing is shown any more, and an answer under way stops.
type Panel struct {
	*core.BaseWidget
	chat    *inputs.Chat
	client  func() *gql.Client
	profile chatprofiles.Profile

	session string // the conversation on the server, "" before the first question
	reopen  string // the conversation a rebuilt service opens before it answers
	svc     *omnichat.Service
	loopOn  gql.Client // the server and the key loop has
	opened  core.Publisher[omnichat.Conversation]
	asked   int64 // approvals
	// says puts a call that needs the person's leave in words, "" for the tool's own.
	says func(tool, arguments string) string
	// open follows a link to a page. Nil leaves such links alone.
	open func(href string)

	ctx    context.Context // ends with Close
	stop   context.CancelFunc
	mu     sync.Mutex
	posted []func()
}

// NewPanel is a new conversation under the profile named (app/chatprofiles), with the
// server and as the person that client answers.
func NewPanel(id, profile string, client func() *gql.Client) *Panel {
	p := &Panel{BaseWidget: core.NewBaseWidget(id), client: client}
	p.profile, _ = chatprofiles.Get(profile)
	p.ctx, p.stop = context.WithCancel(context.Background())
	p.SetSelf(p)
	p.Build()
	p.chat = core.FindByID(p, id+".chat").(*inputs.Chat)
	ComposerTooltips(p.chat)
	if add := core.FindByID(p.chat, p.chat.ID()+".composer.plus"); add != nil {
		add.Base().SetVisible(false) // it would offer nothing
	}
	p.chat.SetService(p)
	return p
}

// Chat implements Tab.
func (p *Panel) Chat() *inputs.Chat { return p.chat }

// SubscribeBuiltinSessionOpened implements Tab.
func (p *Panel) SubscribeBuiltinSessionOpened(fn func(id, title string)) func() {
	return p.opened.Subscribe(func(s omnichat.Conversation) { fn(s.ID, s.Title) })
}

func (p *Panel) follow(to core.LinkTarget) {
	switch {
	case to.Kind == core.LinkExternal:
		_ = browser.OpenURL(to.Href)
	case to.Kind == core.LinkInternal && p.open != nil:
		p.open(to.Href)
	}
}

// Respond implements inputs.ChatService: it answers one question.
func (p *Panel) Respond(ctx context.Context, req inputs.ChatRequest, sink func(inputs.ChatChunk)) error {
	for _, a := range req.Attachments {
		if strings.HasPrefix(a.MIME, "image/") {
			return errors.New("pictures cannot be sent here")
		}
	}
	var svc *omnichat.Service
	reopen := ""
	ready := make(chan struct{})
	p.post(func() {
		svc = p.current()
		reopen, p.reopen = p.reopen, ""
		close(ready)
	})
	select {
	case <-ready:
		// A rebuilt service learns the conversation only through Open.
		if reopen != "" {
			if _, err := svc.Open(ctx, reopen); err != nil {
				return err
			}
		}
		ts := chatbackend.NewTurnSink(sink)
		err := svc.Respond(ctx, req, ts.Sink)
		if err == nil {
			ts.Finish()
		}
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

// current is the loop for the person's key as it is now. After another sign-in the
// conversation goes on in a loop with the new one.
func (p *Panel) current() *omnichat.Service {
	c := p.client()
	if p.svc != nil && p.loopOn.Endpoint == c.Endpoint && p.loopOn.APIKey == c.APIKey {
		return p.svc
	}
	p.loopOn = gql.Client{Endpoint: c.Endpoint, APIKey: c.APIKey}
	cfg := chatbackend.Config(c.Endpoint, c.APIKey)
	svc := omnichat.NewService(cfg)
	p.reopen = p.session // the conversation goes on in the new service
	system := p.profile.System
	if system == "" {
		system = chatbackend.SystemPrompt
	}
	svc.SetSystem(system)
	svc.SetMaxSteps(p.profile.MaxSteps)
	svc.SetDefaultModel(chatbackend.DefaultModel(p.profile.Tier))
	svc.SetTools(chatbackend.FiledTools(chatbackend.SortedTools(p.profile.Tools(omnichat.NewToolSource(cfg), nil))))
	svc.SetApprover(&Approver{Chat: p.chat, seq: &p.asked, says: p.says})
	chatbackend.WatchSessionOpened(svc, func(id, title string) {
		p.post(func() {
			p.session = id
			p.opened.Publish(omnichat.Conversation{ID: id, Title: title})
		})
	})
	p.svc = svc
	return p.svc
}

// OpenBuiltinSession implements Tab.
func (p *Panel) OpenBuiltinSession(id string) {
	p.chat.Clear()
	p.session, p.svc = id, nil
	svc := p.current()
	p.reopen = "" // opened below
	p.chat.SetBusy(true)
	go func() {
		ctx, cancel := context.WithTimeout(p.ctx, 30*time.Second)
		defer cancel()
		messages, err := svc.Open(ctx, id)
		p.post(func() {
			if p.svc != svc {
				return // another was opened meanwhile
			}
			p.chat.SetBusy(false)
			if err != nil {
				p.chat.AppendMessage(inputs.ChatRoleSystem, "This conversation could not be loaded: "+err.Error())
				return
			}
			for _, m := range chatbackend.NormalizeFiled(chatbackend.AugmentLoaded(messages)) {
				p.chat.SetMessage(p.chat.AppendMessage(m.Role, m.Text), m)
			}
		})
	}()
}

// Close implements Tab.
func (p *Panel) Close() {
	p.stop()
	p.chat.Clear() // it ends an answer under way
}

// Update implements core.Widget: it runs what background work left for the UI
// goroutine.
func (p *Panel) Update() {
	p.mu.Lock()
	q := p.posted
	p.posted = nil
	p.mu.Unlock()
	for _, fn := range q {
		if p.ctx.Err() == nil {
			fn()
		}
	}
	p.chat.Update()
}

func (p *Panel) post(fn func()) {
	p.mu.Lock()
	p.posted = append(p.posted, fn)
	p.mu.Unlock()
}

// Approver asks the person, on a card in Chat, whether the assistant may use a tool:
// one card carrying the tool's name, one line about the call and its arguments. The loop
// asks for writes, and for a tool that reads but whose owner is not omni, mci or search.
type Approver struct {
	Chat *inputs.Chat
	seq  *int64
	says func(tool, arguments string) string
}

var _ llmchat.Approver = (*Approver)(nil)

// NewApprover asks in chat. seq counts the cards of that chat.
func NewApprover(chat *inputs.Chat, seq *int64) *Approver { return &Approver{Chat: chat, seq: seq} }

// AwaitApproval implements llmchat.Approver.
func (a *Approver) AwaitApproval(ctx context.Context, p inputs.ChatToolProposal) (bool, error) {
	if a.seq != nil {
		p.ID = fmt.Sprintf("panel-approval-%d", atomic.AddInt64(a.seq, 1))
	}
	if a.says != nil {
		if words := a.says(p.Name, p.Detail); words != "" {
			p.Name, p.Summary, p.Detail = words, "", ""
		}
	}
	return a.Chat.AwaitApproval(ctx, p)
}

// ComposerTooltips names the icon buttons of chat's composer: they carry no text, so
// each needs a tooltip saying what it does.
func ComposerTooltips(chat *inputs.Chat) {
	for suffix, tip := range map[string]string{"plus": "Add", "compact": "Compact", "stop": "Stop", "send": "Send"} {
		if b, ok := core.FindByID(chat, chat.ID()+".composer."+suffix).(*inputs.Button); ok && b != nil {
			b.SetTooltip(tip)
		}
	}
}
