package expert

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Defaults for the frontier MoE backend.
const (
	DefaultEndpoint = "https://api.moonshot.ai/v1"
	DefaultModel    = "kimi-k3"
	// MaxRequests caps metered K3 calls per process, keeping the eval
	// harness and the assistant's nominate-then-verify path well under the
	// 50-request budget for this experiment.
	MaxRequests = 50
)

// Config parameterizes one nomination call.
type Config struct {
	Endpoint string
	Model    string
	APIKey   string
	HTTP     *http.Client
}

// Nomination is one MoE answer: standard features plus the sources that
// back them. URLs are dynamic per-request — no static allowlist survives
// accounting vs LIS vs manufacturing breadth.
type Nomination struct {
	Features []string `json:"features"`
	Sources  []string `json:"sources"`
	Raw      string   `json:"-"`
}

// Budget counts metered K3 requests for the process.
//
// **invariant:** Count never exceeds Max, and Nominate refuses once the cap
// is reached, so a runaway loop cannot burn the request budget.
type Budget struct {
	mu    sync.Mutex
	Count int
	Max   int
}

// Allow reserves one request, reporting false when the cap is hit.
func (b *Budget) Allow() bool {
	if b == nil {
		return true
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	max := b.Max
	if max <= 0 {
		max = MaxRequests
	}
	if b.Count >= max {
		return false
	}
	b.Count++
	return true
}

// Shared process budget used by the assistant path.
var processBudget = &Budget{Max: MaxRequests}

// nominateSystem asks for a machine-readable checklist plus sources.
const nominateSystem = "You nominate standard features for one UI widget or domain view. " +
	"Reply as JSON only: {\"features\": [\"...\"], \"sources\": [\"https://...\"]}. " +
	"List 5-10 standard features a builder would expect; list 3-5 authoritative doc URLs " +
	"(docs, HIG, vendor guides) backing them. When unsure, return fewer items rather than inventing URLs."

// Nominate asks K3 for features+sources once, charging budget when non-nil.
func Nominate(ctx context.Context, cfg Config, budget *Budget, brief string) (Nomination, error) {
	if strings.TrimSpace(brief) == "" {
		return Nomination{}, fmt.Errorf("expert: empty brief")
	}
	if !budget.Allow() {
		return Nomination{}, fmt.Errorf("expert: request budget exhausted (max %d)", MaxRequests)
	}
	endpoint := strings.TrimRight(strings.TrimSpace(cfg.Endpoint), "/")
	if endpoint == "" {
		endpoint = DefaultEndpoint
	}
	model := strings.TrimSpace(cfg.Model)
	if model == "" {
		model = DefaultModel
	}
	payload := map[string]any{
		"model": model,
		"messages": []map[string]string{
			{"role": "system", "content": nominateSystem},
			{"role": "user", "content": brief},
		},
		"stream": false,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return Nomination{}, fmt.Errorf("expert: encode request: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return Nomination{}, fmt.Errorf("expert: build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if cfg.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+cfg.APIKey)
	}
	client := cfg.HTTP
	if client == nil {
		client = &http.Client{Timeout: 2 * time.Minute}
	}
	resp, err := client.Do(req)
	if err != nil {
		return Nomination{}, fmt.Errorf("expert: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return Nomination{}, fmt.Errorf("expert: read response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return Nomination{}, fmt.Errorf("expert: K3 returned HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return Nomination{}, fmt.Errorf("expert: decode response: %w", err)
	}
	if len(parsed.Choices) == 0 {
		return Nomination{}, fmt.Errorf("expert: response has no choices")
	}
	text := strings.TrimSpace(parsed.Choices[0].Message.Content)
	nom := Nomination{Raw: text}
	if err := json.Unmarshal([]byte(extractJSON(text)), &nom); err != nil {
		return Nomination{}, fmt.Errorf("expert: decode nomination: %w", err)
	}
	nom.Features = cleanStrings(nom.Features)
	nom.Sources = cleanURLs(nom.Sources)
	if len(nom.Features) == 0 {
		return Nomination{}, fmt.Errorf("expert: nomination has no features")
	}
	return nom, nil
}

// extractJSON tolerates fences around the JSON payload.
func extractJSON(text string) string {
	t := strings.TrimSpace(text)
	t = strings.TrimPrefix(t, "```json")
	t = strings.TrimPrefix(t, "```")
	t = strings.TrimSuffix(t, "```")
	start := strings.Index(t, "{")
	end := strings.LastIndex(t, "}")
	if start >= 0 && end > start {
		return t[start : end+1]
	}
	return t
}

func cleanStrings(in []string) []string {
	out := make([]string, 0, len(in))
	for _, s := range in {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// cleanURLs keeps http(s) URLs only, deduplicated, capped at five.
func cleanURLs(in []string) []string {
	out := make([]string, 0, len(in))
	seen := map[string]bool{}
	for _, s := range in {
		s = strings.TrimSpace(s)
		if !strings.HasPrefix(s, "https://") && !strings.HasPrefix(s, "http://") {
			continue
		}
		if seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
		if len(out) >= 5 {
			break
		}
	}
	return out
}

// RenderClarify renders a nomination for the clarify thread: features with
// sources, ending in an include/exclude question.
func RenderClarify(n Nomination) string {
	var b strings.Builder
	b.WriteString("Standard features worth considering:\n")
	for _, f := range n.Features {
		b.WriteString("- " + f + "\n")
	}
	if len(n.Sources) > 0 {
		b.WriteString("\nSources:\n")
		for i, u := range n.Sources {
			b.WriteString(fmt.Sprintf("%d. %s\n", i+1, u))
		}
	}
	b.WriteString("\nWhich of these should the build include or exclude?")
	return b.String()
}
