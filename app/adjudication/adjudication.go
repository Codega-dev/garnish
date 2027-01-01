package adjudication

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/ratelimited"
)

// QueueItem is one row of the adjudication queue.
type QueueItem struct {
	FindingID     string   `json:"finding_id"`
	Widget        string   `json:"widget"`
	Rule          string   `json:"rule"`
	Lens          string   `json:"lens"`
	Severity      string   `json:"severity"`
	Operator      string   `json:"operator"`
	Verdict       string   `json:"verdict"`
	OracleVerdict string   `json:"oracle_verdict"`
	Agree         bool     `json:"agree"`
	Decided       string   `json:"decided"`
	Shots         []string `json:"shots"`
	// Task is the human-readable subject of text rows (SFT tasks); empty
	// for audit rows, which the queue reads from Widget/Rule as before.
	Task string `json:"task"`
}

// Row is the review row subset the card renders.
type Row struct {
	FindingID     string   `json:"finding_id"`
	Widget        string   `json:"widget"`
	Rule          string   `json:"rule"`
	Lens          string   `json:"lens"`
	Severity      string   `json:"severity"`
	Operator      string   `json:"operator"`
	Verdict       string   `json:"verdict"`
	OracleVerdict string   `json:"oracle_verdict"`
	Agree         bool     `json:"agree"`
	Shots         []string `json:"shots"`
}

// Region is a fractional image box (x,y,w,h in 0..1) the finding is
// about. Nil when unknown — the card hides marks rather than guessing.
type Region struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
}

// Item is a full review row with PNG bytes inline (data URIs, native
// pixels) for a canvas that cannot read the checkouts. Task/Code/Rules
// carry text rows (SFT candidates); empty on audit rows.
type Item struct {
	Row       Row      `json:"row"`
	Desc      string   `json:"desc"`
	Rationale string   `json:"rationale"`
	Region    *Region  `json:"region,omitempty"`
	Images    []string `json:"images_inline,omitempty"`
	Task      string   `json:"task,omitempty"`
	Code      string   `json:"code,omitempty"`
	Rules     []string `json:"rules,omitempty"`
}

// Decision is what the server stored for one judgment.
type Decision struct {
	FindingID string `json:"finding_id"`
	Action    string `json:"action"`
}

// Bucket is one coverage row.
type Bucket struct {
	Name  string `json:"name"`
	N     int    `json:"n"`
	Real  int    `json:"real"`
	FP    int    `json:"false_positive"`
	Agree int    `json:"agree"`
}

// StrataCell is one grid cell: rows and oracle agreements in it. Acc is
// the holdout accuracy for the cell once a model is trained and measured
// (0 with no accuracy served — the Holdout tab renders the count alone
// until the holdout endpoint fills this in, one table per training
// dataset).
type StrataCell struct {
	N     int     `json:"n"`
	Agree int     `json:"agree"`
	Acc   float64 `json:"acc,omitempty"`
}

// Strata is the operator × lens grid plus the balance figures.
type Strata struct {
	Ops       []string                         `json:"ops"`
	Lenses    []string                         `json:"lenses"`
	Cells     map[string]map[string]StrataCell `json:"cells"`
	Micro     float64                          `json:"micro"`
	Macro     float64                          `json:"macro"`
	Gap       float64                          `json:"gap"`
	Empty     int                              `json:"empty"`
	Under     int                              `json:"under"`
	InBand    int                              `json:"in_band"`
	Over      int                              `json:"over"`
	Shortfall int                              `json:"shortfall"`
	Cullable  int                              `json:"cullable"`
}

// Coverage tallies the labeled set by operator and by widget.
func Coverage(ctx context.Context, cfg appsettings.Settings, set string) (byOp, byWidget []Bucket, total int, err error) {
	var resp struct {
		ByOp     []Bucket `json:"by_op"`
		ByWidget []Bucket `json:"by_widget"`
		Total    int      `json:"total"`
	}
	if err := call(ctx, cfg, "review.coverage", map[string]any{"set": set}, &resp); err != nil {
		return nil, nil, 0, err
	}
	return resp.ByOp, resp.ByWidget, resp.Total, nil
}

// FetchStrata fetches the operator × lens grid. Floor and ceiling default
// server-side (30/300) when non-positive.
func FetchStrata(ctx context.Context, cfg appsettings.Settings, set string, floor, ceiling int) (Strata, error) {
	var resp struct {
		Strata Strata `json:"strata"`
	}
	if err := call(ctx, cfg, "review.strata", map[string]any{
		"set": set, "floor": floor, "ceiling": ceiling,
	}, &resp); err != nil {
		return Strata{}, err
	}
	return resp.Strata, nil
}

// RateLimitedError reports an HTTP 429 from the server: the per-user
// query-time budget is spent, not a bad row or a dead backend. The
// bucket refills at 2s of budget per second, so waiting a few seconds
// and retrying (or hitting Reload) succeeds.
type RateLimitedError struct {
	Handler string
}

func (e *RateLimitedError) Error() string {
	return fmt.Sprintf("%s: server is busy (too many requests) — wait a few seconds, then reload to retry", e.Handler)
}

// IsRateLimited reports whether err is (or wraps) a 429: either the typed
// RateLimitedError or a raw "HTTP 429" from a server or proxy.
func IsRateLimited(err error) bool {
	var rl *RateLimitedError
	if errors.As(err, &rl) {
		return true
	}
	return err != nil && strings.Contains(err.Error(), "HTTP 429")
}

// call posts one review.* handler call and decodes the enveloped reply.
// A 429 is retried with backoff (1s, 2s, 4s) before surfacing as a
// RateLimitedError: short bursts (sets → queue → item on page open, fast
// row stepping) refill within seconds, while a deep deficit from a long
// review.ask loop still surfaces a friendly wait-and-retry instead of a
// raw "HTTP 429: rate limit exceeded".
func call(ctx context.Context, cfg appsettings.Settings, handler string, req, resp any) error {
	base := strings.TrimSuffix(cfg.ServerURL, "/query")
	body, err := json.Marshal(req)
	if err != nil {
		return err
	}
	var lastErr error
	for attempt := 0; attempt < 4; attempt++ {
		if attempt > 0 {
			wait := time.Duration(1<<uint(attempt-1)) * time.Second
			select {
			case <-ctx.Done():
				return fmt.Errorf("%s: %w", handler, ctx.Err())
			case <-time.After(wait):
			}
		}
		httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/plugin/"+handler, bytes.NewReader(body))
		if err != nil {
			return err
		}
		httpReq.Header.Set("Content-Type", "application/json")
		if tok := cfg.DataToken(); tok != "" {
			httpReq.Header.Set("Authorization", "Bearer "+tok)
		}
		res, err := http.DefaultClient.Do(httpReq)
		if err != nil {
			return fmt.Errorf("%s: %w (is mci serve running?)", handler, err)
		}
		raw, err := io.ReadAll(io.LimitReader(res.Body, 32<<20))
		res.Body.Close()
		if err != nil {
			return fmt.Errorf("%s: read response: %w", handler, err)
		}
		if res.StatusCode == http.StatusTooManyRequests {
			ratelimited.Refused(0)
			lastErr = &RateLimitedError{Handler: handler}
			continue
		}
		if res.StatusCode/100 != 2 {
			return fmt.Errorf("%s: HTTP %d: %s", handler, res.StatusCode, strings.TrimSpace(string(raw)))
		}
		if err := json.Unmarshal(raw, resp); err != nil {
			return fmt.Errorf("%s: decode response: %w", handler, err)
		}
		return nil
	}
	return lastErr
}

// Sets lists the named review sets (one per model under training).
func Sets(ctx context.Context, cfg appsettings.Settings) ([]string, error) {
	var resp struct {
		Sets []string `json:"sets"`
	}
	if err := call(ctx, cfg, "review.sets", map[string]any{}, &resp); err != nil {
		return nil, err
	}
	return resp.Sets, nil
}

// Queue lists rows for filter (disputes|verify-all|decided) in order
// (widget|operator) within one set.
func Queue(ctx context.Context, cfg appsettings.Settings, set, filter, order string) ([]QueueItem, error) {
	var resp struct {
		Items []QueueItem `json:"items"`
	}
	if err := call(ctx, cfg, "review.queue",
		map[string]any{"set": set, "filter": filter, "order": order}, &resp); err != nil {
		return nil, err
	}
	return resp.Items, nil
}

// FetchItem fetches one row with images inline.
func FetchItem(ctx context.Context, cfg appsettings.Settings, set, findingID string) (Item, error) {
	var resp struct {
		Item Item `json:"item"`
	}
	if err := call(ctx, cfg, "review.item",
		map[string]any{"set": set, "finding_id": findingID, "inline_images": true}, &resp); err != nil {
		return Item{}, err
	}
	return resp.Item, nil
}

// AskMsg is one prior turn of a row-scoped ask session.
type AskMsg struct {
	Role string `json:"role"` // user | assistant
	Text string `json:"text"`
}

// Ask answers one follow-up question about a row through the cloud oracle:
// the server reads the row, its shots, and its frozen contract. Stateless
// per turn — history rides the request.
func Ask(ctx context.Context, cfg appsettings.Settings, set, findingID, question string, hist []AskMsg) (string, error) {
	var resp struct {
		Answer string `json:"answer"`
	}
	if err := call(ctx, cfg, "review.ask", map[string]any{
		"set": set, "finding_id": findingID, "question": question, "history": hist,
	}, &resp); err != nil {
		return "", err
	}
	return resp.Answer, nil
}

// Decide records one judgment: keep|relabel|drop. Relabel needs newVerdict
// (real|false-positive); rationale stays optional.
func Decide(ctx context.Context, cfg appsettings.Settings, set, findingID, action, newVerdict, rationale string) (Decision, error) {
	var resp struct {
		Decision Decision `json:"decision"`
	}
	if err := call(ctx, cfg, "review.decide", map[string]any{
		"set": set, "finding_id": findingID, "action": action,
		"new_verdict": newVerdict, "rationale": rationale,
	}, &resp); err != nil {
		return Decision{}, err
	}
	return resp.Decision, nil
}
