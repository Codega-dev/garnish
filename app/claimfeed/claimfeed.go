package claimfeed

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/authstate"
)

// Names are the stored-label vocabulary, index-addressed like claimlet's
// NAMES: relabel buttons send the index, not the word.
var Names = []string{"entailment", "neutral", "contradiction"}

// Modes mirror claimlet's queue selector.
const (
	ModeMisfits = "misfits"
	ModeAll     = "all"
	ModeAgree   = "agree"
)

// SetInfo is one claimlet set: rows, disagreements, and queue position.
type SetInfo struct {
	Name          string `json:"name"`
	Set           string `json:"set"`
	Model         string `json:"model"`
	N             int    `json:"n"`
	Disagreements int    `json:"disagreements"`
	Queued        int    `json:"queued"`
	Reviewed      int    `json:"reviewed"`
}

// Claim is one queue row: evidence, claim, stored label, model prediction.
type Claim struct {
	ID         int       `json:"id"`
	Key        string    `json:"key"`
	Premise    string    `json:"premise"`
	Hypothesis string    `json:"hypothesis"`
	Label      int       `json:"label"`
	Kind       string    `json:"kind"`
	Tier       string    `json:"tier"`
	Note       string    `json:"note"`
	Op         string    `json:"op"`
	Source     string    `json:"source"`
	Probs      []float64 `json:"probs"`
	Pred       int       `json:"pred"`
	Conf       float64   `json:"conf"`
	PLabel     int       `json:"p_label"`
	Decision   *Decision `json:"decision,omitempty"`
}

// Decision is a recorded judgment on a claim.
type Decision struct {
	Action string `json:"action"`
	Label  int    `json:"label"`
}

// Queue is one items response: the rows plus the set stats.
type Queue struct {
	Items         []Claim `json:"items"`
	Disagreements int     `json:"disagreements"`
	Dropped       int     `json:"dropped"`
	Kept          int     `json:"kept"`
	Relabelled    int     `json:"relabelled"`
	Reviewed      int     `json:"reviewed"`
	Total         int     `json:"total"`
	Name          string  `json:"name"`
	Model         string  `json:"model"`
}

// defaultBase is claimlet's address when the settings leave it empty.
const defaultBase = "http://127.0.0.1:8420"

// base is claimlet's address: the settings file's claimletURL with a
// trailing '/' trimmed, else the local default. A silent server reads as
// an error, never an empty queue.
func base() string {
	if u := appsettings.Load().ClaimletURL; u != "" {
		return strings.TrimSuffix(u, "/")
	}
	return defaultBase
}

// requestTimeout bounds one claimlet request so a stalled server cannot hang
// the caller's goroutine.
const requestTimeout = 30 * time.Second

// httpClient is the package's HTTP client; tests replace it to exercise
// short timeouts. authFail is the shared sign-out hook, injected so tests
// can observe it without touching settings.
var (
	httpClient = &http.Client{Timeout: requestTimeout}
	authFail   = authstate.Fail
)

// authGuard remembers the endpoint and key that drew a 401 so repeated
// polls stop hitting the server until the key changes.
var authGuard struct {
	mu     sync.Mutex
	failed bool
	scope  string
}

var errAuth = errors.New("HTTP 401: authentication failed; sign in again")

func currentAuthScope() string {
	return base() + "\x00" + appsettings.Load().DataToken()
}

func authBlocked(scope string) bool {
	authGuard.mu.Lock()
	defer authGuard.mu.Unlock()
	if authGuard.failed && authGuard.scope != scope {
		authGuard.failed = false
	}
	return authGuard.failed
}

// noteAuthFail records a 401 for scope and calls the auth hook once for
// that credential; later calls with the same scope stay blocked.
func noteAuthFail(scope string) {
	authGuard.mu.Lock()
	if authGuard.failed && authGuard.scope == scope {
		authGuard.mu.Unlock()
		return
	}
	authGuard.failed, authGuard.scope = true, scope
	authGuard.mu.Unlock()
	if fn := authFail; fn != nil {
		fn()
	}
}

func get(ctx context.Context, path string, query map[string]string, out any) error {
	scope := currentAuthScope()
	if authBlocked(scope) {
		return fmt.Errorf("claimlet %s: %w", path, errAuth)
	}
	u := base() + path
	if len(query) > 0 {
		q := url.Values{}
		for k, v := range query {
			q.Set(k, v)
		}
		u += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	res, err := httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("claimlet %s: %w (is claimlet serving on %s?)", path, err, base())
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 64<<20))
	if err != nil {
		return err
	}
	if res.StatusCode == http.StatusUnauthorized {
		noteAuthFail(scope)
		return fmt.Errorf("claimlet %s: HTTP 401: %s", path, strings.TrimSpace(string(raw)))
	}
	if res.StatusCode/100 != 2 {
		return fmt.Errorf("claimlet %s: HTTP %d: %s", path, res.StatusCode, strings.TrimSpace(string(raw)))
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("claimlet %s: decode: %w", path, err)
	}
	return nil
}

// Sets lists the claim sets with queue positions.
func Sets(ctx context.Context, minConf float64) ([]SetInfo, error) {
	var out []SetInfo
	if err := get(ctx, "/api/sets", map[string]string{"min": fmt.Sprintf("%g", minConf)}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// Items loads the queue: set, min confidence, mode (misfits|all|agree),
// done (include reviewed), sort (evidence|conf).
func Items(ctx context.Context, set string, minConf float64, mode string, done bool, sort string) (Queue, error) {
	doneStr := "0"
	if done {
		doneStr = "1"
	}
	var out Queue
	if err := get(ctx, "/api/items", map[string]string{
		"set": set, "min": fmt.Sprintf("%g", minConf),
		"mode": mode, "done": doneStr, "sort": sort,
	}, &out); err != nil {
		return Queue{}, err
	}
	if out.Items == nil {
		out.Items = []Claim{}
	}
	return out, nil
}

// Decide records one judgment: keep|relabel|drop. Relabel carries the new
// label index; keep and drop carry the current one, matching claimlet's UI.
func Decide(ctx context.Context, set string, minConf float64, key, action string, label int) error {
	scope := currentAuthScope()
	if authBlocked(scope) {
		return fmt.Errorf("claimlet decide: %w", errAuth)
	}
	body, _ := json.Marshal(map[string]any{"key": key, "action": action, "label": label})
	u := fmt.Sprintf("%s/api/decide?set=%s&min=%g", base(), url.QueryEscape(set), minConf)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("claimlet decide: %w", err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode == http.StatusUnauthorized {
		noteAuthFail(scope)
		return fmt.Errorf("claimlet decide: HTTP 401: %s", strings.TrimSpace(string(raw)))
	}
	if res.StatusCode/100 != 2 {
		return fmt.Errorf("claimlet decide: HTTP %d: %s", res.StatusCode, strings.TrimSpace(string(raw)))
	}
	return nil
}

// Undo retracts the last decision by key.
func Undo(ctx context.Context, set string, minConf float64, key string) error {
	scope := currentAuthScope()
	if authBlocked(scope) {
		return fmt.Errorf("claimlet undo: %w", errAuth)
	}
	body, _ := json.Marshal(map[string]any{"key": key, "action": "undo"})
	u := fmt.Sprintf("%s/api/decide?set=%s&min=%g", base(), url.QueryEscape(set), minConf)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("claimlet undo: %w", err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode == http.StatusUnauthorized {
		noteAuthFail(scope)
		return fmt.Errorf("claimlet undo: HTTP 401: %s", strings.TrimSpace(string(raw)))
	}
	if res.StatusCode/100 != 2 {
		return fmt.Errorf("claimlet undo: HTTP %d", res.StatusCode)
	}
	return nil
}

var wordRe = regexp.MustCompile(`[a-z0-9_']+`)

// NewWords lists the hypothesis words its premise does not have, in first
// appearance order, capped: the inserted qualifier a judgment usually turns
// on (must, always, only), without a rich-text diff. Case-insensitive;
// markup-agnostic by construction, since it never touches rendering.
func NewWords(hypothesis, premise string) []string {
	known := map[string]bool{}
	for _, w := range wordRe.FindAllString(strings.ToLower(premise), -1) {
		known[w] = true
	}
	var out []string
	seen := map[string]bool{}
	for _, w := range wordRe.FindAllString(strings.ToLower(hypothesis), -1) {
		if known[w] || seen[w] {
			continue
		}
		seen[w] = true
		out = append(out, w)
		if len(out) >= 12 {
			break
		}
	}
	return out
}

// LabelName renders a label index in its vocabulary, or "?" when the row
// carries what the vocabulary cannot name.
func LabelName(i int) string {
	if i >= 0 && i < len(Names) {
		return Names[i]
	}
	return "?"
}
