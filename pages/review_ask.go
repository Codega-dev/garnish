package pages

import (
	"context"
	"errors"
	"time"

	"example.com/garnish/app/adjudication"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"

	"example.com/garnish/cards"
)

// The inline Ask chat answers follow-up questions about the row on screen —
// "why is the baseline correct?", "what would make this real?" — through
// review.ask, which runs the mci tool loop over the row, its shots, and its
// frozen contract. The glimmer Chat owns the transcript, busy state, and
// failure lines; this file only binds its service seam and scopes the
// session to the row: switching rows clears the transcript (Clear also
// cancels any in-flight turn, so a late answer can never land on the
// wrong row).
//
// **invariant:** asking never writes — no decisions, no labels, no
// training rows. The chat is read-only against the loop.

// askService fulfills one Ask turn: prior user/assistant transcript rows
// become the request history, the answer sinks once, in full. The row is
// resolved at turn time, so the transcript always questions what is on
// screen.
type askService struct {
	review *Models
	chat   *inputs.Chat
}

func (s *askService) Respond(ctx context.Context, req inputs.ChatRequest, sink func(inputs.ChatChunk)) error {
	if s.review.isMutants() || len(s.review.items) == 0 {
		return errors.New("no row on screen")
	}
	it := s.review.items[s.review.at]
	var hist []adjudication.AskMsg
	for _, m := range s.chat.Messages() {
		var role string
		switch m.Role {
		case inputs.ChatRoleUser:
			role = "user"
		case inputs.ChatRoleAssistant:
			role = "assistant"
		default:
			continue
		}
		if m.Text == "" {
			continue
		}
		hist = append(hist, adjudication.AskMsg{Role: role, Text: m.Text})
	}
	// Drop the just-submitted question from the history tail: the service
	// already echoes it, and the server takes the question separately.
	if n := len(hist); n > 0 && hist[n-1].Role == "user" && hist[n-1].Text == req.Text {
		hist = hist[:n-1]
	}
	callCtx, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	ans, err := adjudication.Ask(callCtx, s.review.cfg, s.review.set, it.FindingID, req.Text, hist)
	if err != nil {
		if adjudication.IsRateLimited(err) {
			return errors.New("server is busy (too many requests) — wait a few seconds and ask again")
		}
		return err
	}
	sink(inputs.ChatChunk{Text: ans})
	return nil
}

// wireAskChat binds the Ask service to the review card's declared chat.
// Idempotent.
func (r *Models) wireAskChat() {
	panel, ok := core.FindByID(r, "review-card").(*cards.ReviewPanel)
	if !ok {
		return
	}
	if chat := panel.Chat(); chat != nil {
		chat.SetService(&askService{review: r, chat: chat})
	}
}

// clearAskFor scopes the transcript to the row on screen through the panel.
func (r *Models) clearAskFor(findingID string) {
	if r.askRow == findingID {
		return
	}
	r.askRow = findingID
	if panel, ok := core.FindByID(r, "review-card").(*cards.ReviewPanel); ok {
		panel.ClearChat()
		return
	}
	if chat, ok := core.FindByID(r, "review-chat").(*inputs.Chat); ok {
		chat.Clear()
	}
}
