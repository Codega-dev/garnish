package pagedesign

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// PluginCaller is the narrow half of gql.Client the page service needs:
// POST /plugin/<handler> with the user's bearer, returning the raw reply.
// *gql.Client satisfies it; tests substitute a fake.
type PluginCaller interface {
	PluginCall(ctx context.Context, handler string, body any) (json.RawMessage, error)
}

// Client wraps the five mci.page.* handlers over the shared plugin
// transport. Every method posts one handler call and decodes the
// {"ok": bool, ...} envelope the service answers with.
type Client struct {
	Caller PluginCaller
}

// New builds a Client over caller. A nil caller fails every call
// truthfully instead of panicking.
func New(caller PluginCaller) *Client { return &Client{Caller: caller} }

// GenerateRequest files a page design: exactly one of Brief, Transcript
// or Text must be set (the service summarises the transcript or text).
type GenerateRequest struct {
	Brief      *Brief `json:"brief,omitempty"`
	Transcript string `json:"transcript,omitempty"`
	Text       string `json:"text,omitempty"`
	Title      string `json:"title,omitempty"`
	Project    string `json:"project,omitempty"`
}

// Generate files the Designs ticket and runs round 1 inside the filing
// request: mci.page.generate.
func (c *Client) Generate(ctx context.Context, req GenerateRequest) (ticketID string, round int, err error) {
	if c == nil || c.Caller == nil {
		return "", 0, fmt.Errorf("pagedesign: no plugin transport")
	}
	raw, err := c.Caller.PluginCall(ctx, "mci.page.generate", req)
	if err != nil {
		return "", 0, err
	}
	var resp struct {
		OK       bool   `json:"ok"`
		Error    string `json:"error"`
		TicketID string `json:"ticketId"`
		Round    int    `json:"round"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return "", 0, fmt.Errorf("pagedesign: mci.page.generate: %w", err)
	}
	if !resp.OK {
		return "", 0, fmt.Errorf("pagedesign: mci.page.generate refused: %s", strings.TrimSpace(resp.Error))
	}
	return resp.TicketID, resp.Round, nil
}

// Bundle fetches the stored round for a ticket: mci.page.bundle. A round
// of 0 means the latest. The reply also carries the round count, the
// project and the ticket's annotations.
func (c *Client) Bundle(ctx context.Context, ticketID string, round int) (Bundle, error) {
	if c == nil || c.Caller == nil {
		return Bundle{}, fmt.Errorf("pagedesign: no plugin transport")
	}
	body := map[string]any{"ticketId": ticketID}
	if round > 0 {
		body["round"] = round
	}
	raw, err := c.Caller.PluginCall(ctx, "mci.page.bundle", body)
	if err != nil {
		return Bundle{}, err
	}
	var resp struct {
		OK          bool            `json:"ok"`
		Error       string          `json:"error"`
		Bundle      json.RawMessage `json:"bundle"`
		Round       json.RawMessage `json:"round"`
		Rounds      int             `json:"rounds"`
		Project     string          `json:"project"`
		Annotations []Annotation    `json:"annotations"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return Bundle{}, fmt.Errorf("pagedesign: mci.page.bundle: %w", err)
	}
	if !resp.OK {
		return Bundle{}, fmt.Errorf("pagedesign: mci.page.bundle refused: %s", strings.TrimSpace(resp.Error))
	}
	payload := resp.Bundle
	if len(payload) == 0 {
		payload = resp.Round
	}
	if len(payload) == 0 {
		payload = raw
	}
	var b Bundle
	if err := json.Unmarshal(payload, &b); err != nil {
		return Bundle{}, fmt.Errorf("pagedesign: mci.page.bundle: %w", err)
	}
	b.Rounds = resp.Rounds
	b.Project = resp.Project
	b.Annotations = resp.Annotations
	return b, nil
}

// UpdateBrief validates the edited brief against the brief v3 schema and
// runs a new round with no other constraints: mci.page.brief.
func (c *Client) UpdateBrief(ctx context.Context, ticketID string, brief Brief) (Bundle, error) {
	if c == nil || c.Caller == nil {
		return Bundle{}, fmt.Errorf("pagedesign: no plugin transport")
	}
	raw, err := c.Caller.PluginCall(ctx, "mci.page.brief", map[string]any{"ticketId": ticketID, "brief": brief})
	if err != nil {
		return Bundle{}, err
	}
	return decodeBundleReply(raw, "mci.page.brief")
}

// Revise stores the feedback on round n and runs round n+1:
// mci.page.revise.
func (c *Client) Revise(ctx context.Context, ticketID string, fb Feedback) (Bundle, error) {
	if c == nil || c.Caller == nil {
		return Bundle{}, fmt.Errorf("pagedesign: no plugin transport")
	}
	raw, err := c.Caller.PluginCall(ctx, "mci.page.revise", map[string]any{"ticketId": ticketID, "feedback": fb})
	if err != nil {
		return Bundle{}, err
	}
	return decodeBundleReply(raw, "mci.page.revise")
}

// ApproveResult is what mci.page.approve hands back: the build folder the
// picked alternative was written to, like any design build.
type ApproveResult struct {
	Build string `json:"build"`
	Path  string `json:"path"`
}

// Approve runs the Approve edge with the chosen alternative and reaches
// handoff in the same request: mci.page.approve. There is no building
// step for pages — the picked source is written into the build folder
// with no model call.
func (c *Client) Approve(ctx context.Context, ticketID, alt string) (ApproveResult, error) {
	if c == nil || c.Caller == nil {
		return ApproveResult{}, fmt.Errorf("pagedesign: no plugin transport")
	}
	raw, err := c.Caller.PluginCall(ctx, "mci.page.approve", map[string]any{"ticketId": ticketID, "alt": alt})
	if err != nil {
		return ApproveResult{}, err
	}
	var resp struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
		ApproveResult
		Bundle json.RawMessage `json:"bundle"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return ApproveResult{}, fmt.Errorf("pagedesign: mci.page.approve: %w", err)
	}
	if !resp.OK {
		return ApproveResult{}, fmt.Errorf("pagedesign: mci.page.approve refused: %s", strings.TrimSpace(resp.Error))
	}
	return resp.ApproveResult, nil
}

func decodeBundleReply(raw json.RawMessage, handler string) (Bundle, error) {
	var resp struct {
		OK     bool            `json:"ok"`
		Error  string          `json:"error"`
		Bundle json.RawMessage `json:"bundle"`
		Round  json.RawMessage `json:"round"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return Bundle{}, fmt.Errorf("pagedesign: %s: %w", handler, err)
	}
	if !resp.OK {
		return Bundle{}, fmt.Errorf("pagedesign: %s refused: %s", handler, strings.TrimSpace(resp.Error))
	}
	payload := resp.Bundle
	if len(payload) == 0 {
		payload = resp.Round
	}
	if len(payload) == 0 {
		payload = raw
	}
	var b Bundle
	if err := json.Unmarshal(payload, &b); err != nil {
		return Bundle{}, fmt.Errorf("pagedesign: %s: %w", handler, err)
	}
	return b, nil
}
