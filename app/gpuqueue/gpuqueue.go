package gpuqueue

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/authstate"
	"example.com/garnish/app/ratelimited"
)

// GPUInfo is one card as the server's nvidia-smi probe reports it, plus
// the placement readout the queue handler adds: which rules route work
// here and which running training or eval job holds the whole card.
type GPUInfo struct {
	Index      int     `json:"index"`
	UUID       string  `json:"uuid"`
	Name       string  `json:"name"`
	UtilPct    int     `json:"util_pct"`
	MemUsedMB  int     `json:"mem_used_mb"`
	MemTotalMB int     `json:"mem_total_mb"`
	TempC      float64 `json:"temp_c"`
	PowerW     float64 `json:"power_w"`
	// Accepts indexes View.Rules: the rules whose target is this card
	// (UUID rules naming it, plus lane-default rules whose lane lands
	// here). Indexes, not copies — View.AcceptedRules resolves them.
	Accepts []int `json:"accepts"`
	// HeldBy is the key of the running training or eval job that owns the
	// whole card; empty when none does.
	HeldBy string `json:"held_by"`
}

// Rule is one placement rule: the first rule whose kind, skill glob and
// lane match an unpinned job names the resource it runs on. Kind and Skill
// empty match everything; Lane always matches exactly (it is the resource
// class, so there is no any-lane); GPUUUID empty means the lane's default
// card. A nil Tier leaves the job's own tier alone.
//
// **invariant:** Rule mirrors mci's sched.Rule field for field — the page
// edits the whole list and posts it back, so a field dropped here would be
// silently erased from every rule on save.
type Rule struct {
	Kind    string `json:"kind"`
	Skill   string `json:"skill"`
	Lane    int    `json:"lane"`
	GPUUUID string `json:"gpu_uuid"`
	Tier    *int   `json:"tier,omitempty"`
	VRAMMB  int    `json:"vram_mb,omitempty"`
}

// Fit is one resource's answer to one queued job: does it fit there, and
// if not, why. One per inventoried card plus "cpu" and "cloud". The server
// recomputes the same rows on retarget, so a drop offered from these is a
// drop the server accepts.
type Fit struct {
	Resource string `json:"resource"` // gpu<N> per card, "cpu", "cloud"
	GPU      int    `json:"gpu"`      // card index; -1 for cpu and cloud
	GPUUUID  string `json:"gpu_uuid"`
	Lane     int    `json:"lane"`
	OK       bool   `json:"ok"`
	Why      string `json:"why"` // empty when OK
}

// RunningJob is one in-flight job: what holds a resource right now.
// Lane separates GPU work from CPU scans and cloud calls sharing the
// same flight registry.
type RunningJob struct {
	Key      string `json:"key"`
	Label    string `json:"label"`
	Tier     int    `json:"tier"`
	TierName string `json:"tier_name"`
	Lane     int    `json:"lane"`
	LaneName string `json:"lane_name"`
	Kind     string `json:"kind"`
	// Skill is the work the job holds the card for — the tab renders the
	// row under its skill's card.
	Skill      string  `json:"skill"`
	GPU        int     `json:"gpu"`
	ElapsedSec float64 `json:"elapsed_sec"`
	// Ticket and TicketKind name the ticket the job works for ("" when it
	// serves none). mci names them: it owns the job key formats, so the
	// page never parses a key.
	Ticket     string `json:"ticket,omitempty"`
	TicketKind string `json:"ticket_kind,omitempty"`
}

// QueuedJob is one waiting job in drain order.
type QueuedJob struct {
	Key      string `json:"key"`
	Label    string `json:"label"`
	Tier     int    `json:"tier"`
	TierName string `json:"tier_name"`
	Lane     int    `json:"lane"`
	LaneName string `json:"lane_name"`
	Kind     string `json:"kind"`
	// Skill is the work the job waits for: its model, or the base a
	// training job builds. The tab groups unpinned rows under the card
	// whose resident skill matches; the rest read unassigned.
	Skill     string `json:"skill"`
	GPU       int    `json:"gpu"`
	PinnedGPU bool   `json:"pinned_gpu"`
	// GPUUUID disambiguates index pins from UUID pins for drop
	// validation: the server groups those pools separately, so the pane
	// must too or it will offer drops the server refuses.
	GPUUUID string  `json:"gpu_uuid"`
	Order   int64   `json:"order"`
	WaitSec float64 `json:"wait_sec"`
	// Ticket and TicketKind name the ticket the job works for, as on
	// RunningJob.
	Ticket     string `json:"ticket,omitempty"`
	TicketKind string `json:"ticket_kind,omitempty"`
	// Fits is every resource's answer for this job; the page offers a
	// drop only on a resource whose row says OK.
	Fits []Fit `json:"fits"`
	// Rule names what placed the job: "pin", the placing rule's rendering
	// (Rule.String), or "unassigned" when no rule matches.
	Rule string `json:"rule"`
}

// ResidentSkill is one skill the queue keeps loaded on one card: the
// work the card can do without an evict-and-reload. Titles show it even
// at zero depth; backlogs group beneath it by skill match.
type ResidentSkill struct {
	Skill   string `json:"skill"`
	Lane    int    `json:"lane"`
	GPU     int    `json:"gpu"`
	GPUUUID string `json:"gpu_uuid"`
}

// ParkedJob is one key waiting on remote work: visible but unclaimable.
// It holds no worker and sits in no card queue — the tab renders it in
// its own Waiting group with the reason and the wait since parking.
type ParkedJob struct {
	Key      string  `json:"key"`
	Label    string  `json:"label"`
	Tier     int     `json:"tier"`
	TierName string  `json:"tier_name"`
	Lane     int     `json:"lane"`
	LaneName string  `json:"lane_name"`
	Kind     string  `json:"kind"`
	Skill    string  `json:"skill"`
	Reason   string  `json:"reason"`
	SinceSec float64 `json:"since_sec"`
}

// Lane numbers mirror sched's Lane iota (LaneCPU=0, LaneGPU=1,
// LaneCloud=2, LaneSmall=3 in mci/internal/sched/job.go) — the authority;
// these exist so the pane can group without importing the scheduler.
const (
	LaneCPU   = 0
	LaneGPU   = 1
	LaneCloud = 2
	LaneSmall = 3
)

// GPUSample is one card's reading at one instant, oldest-first from the
// server's ring. At rides RFC3339; unparseable rows are skipped by the
// pane, never fatal to the fetch.
type GPUSample struct {
	At         string  `json:"at"`
	Index      int     `json:"index"`
	UUID       string  `json:"uuid"`
	Name       string  `json:"name"`
	UtilPct    int     `json:"util"`
	MemUsedMB  int     `json:"mem_used"`
	MemTotalMB int     `json:"mem_total"`
	TempC      float64 `json:"temp"`
	PowerW     float64 `json:"power"`
}

// SpillSample is one resident model's VRAM spill at one instant: weights
// outside VRAM in MB. Zero is fully resident and recorded as such, so
// the chart shows spill starting, not just its size.
type SpillSample struct {
	At        string  `json:"at"`
	Model     string  `json:"model"`
	SpilledMB float64 `json:"spilled_mb"`
	SizeMB    float64 `json:"size_mb"`
}

// Tenant is one compute process holding VRAM on one card right now.
// UsedMB is negative when the driver would not say (WDDM); the pane
// shows the name without a size rather than guessing.
type Tenant struct {
	GPU    int    `json:"gpu"`
	UUID   string `json:"uuid"`
	PID    int    `json:"pid"`
	Name   string `json:"name"`
	UsedMB int    `json:"used_mb"`
}

// CloudStatus is the rented-model allowance beside the cloud backlog:
// what the Cloud group titles itself with. Budgeted false means no
// credential (no cloud lane at all), not an exhausted allowance.
type CloudStatus struct {
	Budgeted  bool    `json:"budgeted"`
	Spent5h   int     `json:"spent_5h"`
	Left5h    int     `json:"left_5h"`
	LeftMonth int     `json:"left_month"`
	Share     float64 `json:"share"`
	Refused   int     `json:"refused"`
}

// View is the whole tab in one fetch: cards, running rows, backlog,
// parked-remote rows, plus the telemetry rings the graphs draw.
type View struct {
	GPUs    []GPUInfo
	Running []RunningJob
	Queued  []QueuedJob
	Parked  []ParkedJob
	History []GPUSample
	Spill   []SpillSample
	Skills  []ResidentSkill
	Tenants []Tenant
	Cloud   CloudStatus
	// Rules is the placement policy in evaluation order, first match
	// winning; GPUInfo.Accepts indexes it.
	Rules []Rule
}

// AcceptedRules resolves a card's Accepts indexes against the policy. An
// index outside the list (a reply torn between two edits) is skipped, not
// fatal.
func (v View) AcceptedRules(g GPUInfo) []Rule {
	var out []Rule
	for _, i := range g.Accepts {
		if i >= 0 && i < len(v.Rules) {
			out = append(out, v.Rules[i])
		}
	}
	return out
}

// Fetch loads the current view: inventory plus running and queued jobs.
func Fetch(ctx context.Context, cfg appsettings.Settings) (View, error) {
	var resp struct {
		GPUs    []GPUInfo       `json:"gpus"`
		Running []RunningJob    `json:"running"`
		Queued  []QueuedJob     `json:"queued"`
		Parked  []ParkedJob     `json:"parked"`
		History []GPUSample     `json:"history"`
		Spill   []SpillSample   `json:"spill"`
		Skills  []ResidentSkill `json:"skills"`
		Tenants []Tenant        `json:"tenants"`
		Cloud   CloudStatus     `json:"cloud"`
		Rules   []Rule          `json:"rules"`
	}
	if err := call(ctx, cfg, "gpu.queue", map[string]any{}, &resp); err != nil {
		return View{}, err
	}
	return View{GPUs: resp.GPUs, Running: resp.Running, Queued: resp.Queued, Parked: resp.Parked, History: resp.History, Spill: resp.Spill, Skills: resp.Skills, Tenants: resp.Tenants, Cloud: resp.Cloud, Rules: resp.Rules}, nil
}

// Placement reads the routing policy on its own: the rules, in order.
// Fetch carries the same list with every poll; this is the narrow read for
// a caller that wants the policy fresh before editing it.
func Placement(ctx context.Context, cfg appsettings.Settings) ([]Rule, error) {
	var resp struct {
		Rules []Rule `json:"rules"`
	}
	if err := call(ctx, cfg, "gpu.placement", map[string]any{}, &resp); err != nil {
		return nil, err
	}
	return resp.Rules, nil
}

// SetPlacement replaces the whole policy with rules and returns what the
// server saved. It is all-or-nothing: the server validates against the
// live inventory and a refusal names the offending rule, leaving the old
// policy in force. A nil list posts as empty — "no rules" is a policy, not
// an omitted field.
func SetPlacement(ctx context.Context, cfg appsettings.Settings, rules []Rule) ([]Rule, error) {
	if rules == nil {
		rules = []Rule{}
	}
	var resp struct {
		Rules []Rule `json:"rules"`
	}
	if err := call(ctx, cfg, "gpu.placement.set", map[string]any{"rules": rules}, &resp); err != nil {
		return nil, err
	}
	return resp.Rules, nil
}

// Retarget moves one queued job to another card and/or tier and returns
// the server's refreshed queue. gpuUUID pins the job to that card; unpin
// returns it to the policy's routing; tier is a name (TierName) and may
// stand alone — a tier-only call skips the server's fit check. The server
// refuses a card that does not fit the job and the error carries its
// reason, so a page that offers only fitting drops never sees one.
func Retarget(ctx context.Context, cfg appsettings.Settings, key, gpuUUID string, unpin bool, tier string) (View, error) {
	body := map[string]any{"key": key}
	if gpuUUID != "" {
		body["gpu_uuid"] = gpuUUID
	}
	if unpin {
		body["unpin"] = true
	}
	if tier != "" {
		body["tier"] = tier
	}
	var resp struct {
		Running []RunningJob `json:"running"`
		Queued  []QueuedJob  `json:"queued"`
	}
	if err := call(ctx, cfg, "gpu.retarget", body, &resp); err != nil {
		return View{}, err
	}
	return View{Running: resp.Running, Queued: resp.Queued}, nil
}

// Tier numbers mirror sched's Tier iota (TierBugs=1 … TierBackburner=4 in
// mci/internal/sched/job.go): lower drains first. Rule.Tier carries the
// number; Retarget and the tier pickers speak the name.
const (
	TierBugs        = 1
	TierCoverage    = 2
	TierConformance = 3
	TierBackburner  = 4
)

// TierNames lists the tier names in drain order, index = tier number - 1.
var TierNames = []string{"bugs", "coverage", "conformance", "backburner"}

// TierName names a tier number; an unknown number reads "tier<N>", the way
// the server renders it, never blank.
func TierName(tier int) string {
	if tier >= TierBugs && tier <= TierBackburner {
		return TierNames[tier-1]
	}
	return "tier" + strconv.Itoa(tier)
}

// TierByName resolves a tier name to its number. False for anything the
// server's retarget handler would refuse.
func TierByName(name string) (int, bool) {
	for i, n := range TierNames {
		if n == name {
			return i + 1, true
		}
	}
	return 0, false
}

// LaneName names a lane number the way the server renders it.
func LaneName(lane int) string {
	switch lane {
	case LaneGPU:
		return "gpu"
	case LaneCloud:
		return "cloud"
	case LaneSmall:
		return "small"
	}
	return "cpu"
}

// String renders the rule exactly as the server does (sched.Rule.String):
// kind|skill|lane→target, * for the match-everythings. QueuedJob.Rule
// carries this form, which is how the page finds the rule that placed a job
// without re-implementing the server's glob matching.
func (r Rule) String() string {
	kind, skill := r.Kind, r.Skill
	if kind == "" {
		kind = "*"
	}
	if skill == "" {
		skill = "*"
	}
	target := "lane default"
	if r.GPUUUID != "" {
		target = r.GPUUUID
	}
	return kind + "|" + skill + "|" + LaneName(r.Lane) + "→" + target
}

// Move steps one queued job within its tier group (to is up, down, or
// back) and returns the server's refreshed queue. History rides Fetch
// only: moves re-list the backlog rather than re-sampling telemetry, so
// the graphs never flicker on a reorder.
func Move(ctx context.Context, cfg appsettings.Settings, key, to string) (View, error) {
	var resp struct {
		Running []RunningJob `json:"running"`
		Queued  []QueuedJob  `json:"queued"`
	}
	if err := call(ctx, cfg, "gpu.move", map[string]any{"key": key, "to": to}, &resp); err != nil {
		return View{}, err
	}
	return View{Running: resp.Running, Queued: resp.Queued}, nil
}

// Remove drops one queued job. In-flight work is never touched server-side;
// removing a running key is an error.
func Remove(ctx context.Context, cfg appsettings.Settings, key string) error {
	var resp struct {
		OK bool `json:"ok"`
	}
	return call(ctx, cfg, "gpu.remove", map[string]any{"key": key}, &resp)
}

// MoveTo relocates one queued job to index within its tier group — the
// drag-and-drop landing. Index counts without the dragged row (0 =
// front); ends clamp server-side. Unknown keys and singleton groups are
// server errors, never silent no-ops.
func MoveTo(ctx context.Context, cfg appsettings.Settings, key string, index int) (View, error) {
	var resp struct {
		Running []RunningJob `json:"running"`
		Queued  []QueuedJob  `json:"queued"`
	}
	if err := call(ctx, cfg, "gpu.move", map[string]any{"key": key, "to": "position", "index": index}, &resp); err != nil {
		return View{}, err
	}
	return View{Running: resp.Running, Queued: resp.Queued}, nil
}

// requestTimeout bounds one plugin request so a stalled server cannot hang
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

func authScope(base, key string) string { return base + "\x00" + key }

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

// call posts one gpu.* handler call and decodes the enveloped reply. A 429
// is retried with backoff (1s, 2s, 4s) before surfacing: the message keeps
// the raw "HTTP 429" text so the Review page's shared reviewOpStatus reads
// it as "server is busy, wait and retry" instead of a raw failure.
func call(ctx context.Context, cfg appsettings.Settings, handler string, req, resp any) error {
	base := strings.TrimSuffix(cfg.ServerURL, "/query")
	scope := authScope(base, cfg.DataToken())
	if authBlocked(scope) {
		return fmt.Errorf("%s: %w", handler, errAuth)
	}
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
		res, err := httpClient.Do(httpReq)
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
			lastErr = fmt.Errorf("%s: HTTP 429: server is busy", handler)
			continue
		}
		if res.StatusCode == http.StatusUnauthorized {
			noteAuthFail(scope)
			return fmt.Errorf("%s: HTTP 401: %s", handler, strings.TrimSpace(string(raw)))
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
