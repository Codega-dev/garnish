package gpuqueue

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"example.com/garnish/app/appsettings"
)

// gpuStub stands in for the plugin endpoint, recording the request path
// so handler routing can be asserted.
func gpuStub(t *testing.T, replies map[string]string) (appsettings.Settings, *map[string]string) {
	t.Helper()
	captured := map[string]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		captured["path"] = r.URL.Path
		reply, ok := replies[r.URL.Path]
		if !ok {
			http.Error(w, "no handler", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(reply))
	}))
	t.Cleanup(srv.Close)
	return appsettings.Settings{ServerURL: srv.URL + "/query"}, &captured
}

func TestFetchRoutesAndDecodes(t *testing.T) {
	cfg, captured := gpuStub(t, map[string]string{
		"/plugin/gpu.queue": `{"gpus":[{"index":0,"name":"RTX 5060 Ti","util_pct":94,"mem_used_mb":15234,"mem_total_mb":16384,"temp_c":71,"power_w":148.2}],"running":[{"key":"r1","label":"sft llama","tier_name":"conformance","kind":"training","gpu":0,"elapsed_sec":125}],"queued":[{"key":"q1","label":"bug fix","tier_name":"bugs","lane_name":"gpu","kind":"inference","gpu":0,"pinned_gpu":false,"order":7,"wait_sec":65}],"history":[{"at":"2026-09-08T10:00:00Z","index":0,"uuid":"GPU-a","name":"RTX 5060 Ti","util":94,"mem_used":15234,"mem_total":16384,"temp":71,"power":148.2}]}`,
	})
	v, err := Fetch(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if (*captured)["path"] != "/plugin/gpu.queue" {
		t.Errorf("path = %q", (*captured)["path"])
	}
	if len(v.GPUs) != 1 || v.GPUs[0].Name != "RTX 5060 Ti" || v.GPUs[0].UtilPct != 94 {
		t.Errorf("gpus = %+v", v.GPUs)
	}
	if len(v.Running) != 1 || v.Running[0].Key != "r1" {
		t.Errorf("running = %+v", v.Running)
	}
	if len(v.Queued) != 1 || v.Queued[0].Key != "q1" || v.Queued[0].Order != 7 {
		t.Errorf("queued = %+v", v.Queued)
	}
	if len(v.History) != 1 || v.History[0].UUID != "GPU-a" || v.History[0].UtilPct != 94 {
		t.Errorf("history = %+v", v.History)
	}
}

func TestFetchDecodesSpill(t *testing.T) {
	cfg, _ := gpuStub(t, map[string]string{
		"/plugin/gpu.queue": `{"spill":[{"at":"2026-09-08T10:00:00Z","model":"qwen27b","spilled_mb":973.5,"size_mb":15360}]}`,
	})
	v, err := Fetch(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Spill) != 1 || v.Spill[0].Model != "qwen27b" || v.Spill[0].SpilledMB != 973.5 {
		t.Errorf("spill = %+v", v.Spill)
	}
}

func TestMovePostsDirection(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&body)
		w.Write([]byte(`{"ok":true,"running":[],"queued":[{"key":"q1","label":"bug fix","tier_name":"bugs","order":8}]}`))
	}))
	defer srv.Close()
	cfg := appsettings.Settings{ServerURL: srv.URL + "/query"}
	v, err := Move(context.Background(), cfg, "q1", "down")
	if err != nil {
		t.Fatal(err)
	}
	if body["key"] != "q1" || body["to"] != "down" {
		t.Errorf("body = %v", body)
	}
	if len(v.Queued) != 1 || v.Queued[0].Order != 8 {
		t.Errorf("queued = %+v", v.Queued)
	}
}

func TestRemovePostsKey(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&body)
		w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()
	cfg := appsettings.Settings{ServerURL: srv.URL + "/query"}
	if err := Remove(context.Background(), cfg, "q1"); err != nil {
		t.Fatal(err)
	}
	if body["key"] != "q1" {
		t.Errorf("body = %v", body)
	}
}

// MoveTo posts a position move: key plus the insertion index counted
// without the dragged row.
func TestMoveToPostsPosition(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&body)
		w.Write([]byte(`{"ok":true,"running":[],"queued":[]}`))
	}))
	defer srv.Close()
	cfg := appsettings.Settings{ServerURL: srv.URL + "/query"}
	if _, err := MoveTo(context.Background(), cfg, "q1", 0); err != nil {
		t.Fatal(err)
	}
	if body["key"] != "q1" || body["to"] != "position" || body["index"] != float64(0) {
		t.Errorf("body = %v", body)
	}
}

// The reply after the placement work carries the policy, each card's
// accepts and held_by, and each queued job's fits and placing rule.
func TestFetchDecodesPlacement(t *testing.T) {
	cfg, _ := gpuStub(t, map[string]string{
		"/plugin/gpu.queue": `{"gpus":[{"index":0,"uuid":"GPU-a","name":"RTX 5060 Ti","accepts":[0,2],"held_by":"sft:1"},{"index":1,"uuid":"GPU-b","name":"GTX 1660","accepts":[],"held_by":""}],` +
			`"rules":[{"kind":"training","skill":"","lane":1,"gpu_uuid":"GPU-a","tier":3,"vram_mb":14000},{"kind":"","skill":"code-*","lane":3,"gpu_uuid":""},{"kind":"eval","skill":"","lane":1,"gpu_uuid":"GPU-a"}],` +
			`"queued":[{"key":"q1","label":"sft","lane":1,"kind":"training","rule":"training|*|gpu→GPU-a","fits":[{"resource":"gpu0","gpu":0,"gpu_uuid":"GPU-a","lane":1,"ok":true,"why":""},{"resource":"gpu1","gpu":1,"gpu_uuid":"GPU-b","lane":1,"ok":false,"why":"needs 14 GB, card has 6"},{"resource":"cpu","gpu":-1,"lane":0,"ok":false,"why":"gpu work needs a card"}]}]}`,
	})
	v, err := Fetch(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Rules) != 3 || v.Rules[0].Kind != "training" || v.Rules[0].Tier == nil || *v.Rules[0].Tier != TierConformance || v.Rules[0].VRAMMB != 14000 {
		t.Errorf("rules = %+v", v.Rules)
	}
	if v.Rules[1].Tier != nil {
		t.Errorf("an absent tier decoded as %d, want nil", *v.Rules[1].Tier)
	}
	if v.GPUs[0].UUID != "GPU-a" || v.GPUs[0].HeldBy != "sft:1" || len(v.GPUs[0].Accepts) != 2 {
		t.Errorf("card 0 = %+v", v.GPUs[0])
	}
	got := v.AcceptedRules(v.GPUs[0])
	if len(got) != 2 || got[0].Kind != "training" || got[1].Kind != "eval" {
		t.Errorf("accepted rules = %+v, want training then eval", got)
	}
	if n := len(v.AcceptedRules(v.GPUs[1])); n != 0 {
		t.Errorf("card 1 accepts %d rules, want none", n)
	}
	q := v.Queued[0]
	if q.Rule != "training|*|gpu→GPU-a" || len(q.Fits) != 3 {
		t.Fatalf("queued = %+v", q)
	}
	if !q.Fits[0].OK || q.Fits[1].OK || q.Fits[1].Why != "needs 14 GB, card has 6" || q.Fits[2].GPU != -1 {
		t.Errorf("fits = %+v", q.Fits)
	}
}

// An accepts index past the policy (a reply torn between two edits) is
// skipped, never a panic.
func TestAcceptedRulesSkipsStaleIndexes(t *testing.T) {
	v := View{Rules: []Rule{{Kind: "eval"}}}
	got := v.AcceptedRules(GPUInfo{Accepts: []int{0, 5, -1}})
	if len(got) != 1 || got[0].Kind != "eval" {
		t.Errorf("accepted = %+v", got)
	}
}

func TestPlacementReadsRules(t *testing.T) {
	cfg, captured := gpuStub(t, map[string]string{
		"/plugin/gpu.placement": `{"rules":[{"kind":"eval","skill":"","lane":1,"gpu_uuid":"GPU-a"}]}`,
	})
	rules, err := Placement(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if (*captured)["path"] != "/plugin/gpu.placement" {
		t.Errorf("path = %q", (*captured)["path"])
	}
	if len(rules) != 1 || rules[0].Kind != "eval" || rules[0].GPUUUID != "GPU-a" {
		t.Errorf("rules = %+v", rules)
	}
}

// SetPlacement posts the whole list — every field of every rule — and a
// nil list posts as an empty array, not null.
func TestSetPlacementPostsWholeList(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/plugin/gpu.placement.set" {
			t.Errorf("path = %q", r.URL.Path)
		}
		body = nil
		json.NewDecoder(r.Body).Decode(&body)
		w.Write([]byte(`{"rules":[{"kind":"training","skill":"","lane":1,"gpu_uuid":"GPU-a","tier":3,"vram_mb":9000}]}`))
	}))
	defer srv.Close()
	cfg := appsettings.Settings{ServerURL: srv.URL + "/query"}
	tier := TierConformance
	saved, err := SetPlacement(context.Background(), cfg, []Rule{
		{Kind: "training", Lane: LaneGPU, GPUUUID: "GPU-a", Tier: &tier, VRAMMB: 9000},
		{Skill: "code-*", Lane: LaneSmall},
	})
	if err != nil {
		t.Fatal(err)
	}
	rules, _ := body["rules"].([]any)
	if len(rules) != 2 {
		t.Fatalf("posted rules = %v", body["rules"])
	}
	first, _ := rules[0].(map[string]any)
	if first["kind"] != "training" || first["gpu_uuid"] != "GPU-a" || first["tier"] != float64(3) || first["vram_mb"] != float64(9000) || first["lane"] != float64(1) {
		t.Errorf("first rule = %v", first)
	}
	second, _ := rules[1].(map[string]any)
	if second["skill"] != "code-*" || second["lane"] != float64(3) {
		t.Errorf("second rule = %v", second)
	}
	if _, has := second["tier"]; has {
		t.Errorf("a rule without a tier override posted one: %v", second)
	}
	if len(saved) != 1 || saved[0].VRAMMB != 9000 {
		t.Errorf("saved = %+v", saved)
	}

	if _, err := SetPlacement(context.Background(), cfg, nil); err != nil {
		t.Fatal(err)
	}
	if got, ok := body["rules"].([]any); !ok || len(got) != 0 {
		t.Errorf("nil list posted %v, want []", body["rules"])
	}
}

// A validation refusal reaches the caller with the server's wording, which
// names the rule.
func TestSetPlacementSurfacesRefusal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `gpu.placement.set: sched: rule 1 (*|*|gpu→GPU-x): unknown card "GPU-x"`, http.StatusInternalServerError)
	}))
	defer srv.Close()
	cfg := appsettings.Settings{ServerURL: srv.URL + "/query"}
	_, err := SetPlacement(context.Background(), cfg, []Rule{{Lane: LaneGPU, GPUUUID: "GPU-x"}})
	if err == nil || !strings.Contains(err.Error(), "rule 1") || !strings.Contains(err.Error(), "unknown card") {
		t.Errorf("err = %v, want the server's rule-naming refusal", err)
	}
}

// Retarget sends only what was asked: a pin carries the UUID, an unpin the
// flag, a tier change the name — and a tier-only call carries no card.
func TestRetargetBodies(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/plugin/gpu.retarget" {
			t.Errorf("path = %q", r.URL.Path)
		}
		body = nil
		json.NewDecoder(r.Body).Decode(&body)
		w.Write([]byte(`{"ok":true,"running":[],"queued":[{"key":"q1","label":"sft","tier":1,"tier_name":"bugs","gpu_uuid":"GPU-b","pinned_gpu":true}]}`))
	}))
	defer srv.Close()
	cfg := appsettings.Settings{ServerURL: srv.URL + "/query"}

	v, err := Retarget(context.Background(), cfg, "q1", "GPU-b", false, "")
	if err != nil {
		t.Fatal(err)
	}
	if body["key"] != "q1" || body["gpu_uuid"] != "GPU-b" {
		t.Errorf("pin body = %v", body)
	}
	if _, has := body["unpin"]; has {
		t.Errorf("pin body carries unpin: %v", body)
	}
	if _, has := body["tier"]; has {
		t.Errorf("pin body carries tier: %v", body)
	}
	if len(v.Queued) != 1 || !v.Queued[0].PinnedGPU || v.Queued[0].GPUUUID != "GPU-b" {
		t.Errorf("refreshed queue = %+v", v.Queued)
	}

	if _, err := Retarget(context.Background(), cfg, "q1", "", true, ""); err != nil {
		t.Fatal(err)
	}
	if body["unpin"] != true {
		t.Errorf("unpin body = %v", body)
	}
	if _, has := body["gpu_uuid"]; has {
		t.Errorf("unpin body carries a card: %v", body)
	}

	if _, err := Retarget(context.Background(), cfg, "q1", "", false, "backburner"); err != nil {
		t.Fatal(err)
	}
	if body["tier"] != "backburner" {
		t.Errorf("tier body = %v", body)
	}
	if _, has := body["gpu_uuid"]; has {
		t.Errorf("tier-only body carries a card: %v", body)
	}
}

// A refused retarget keeps the server's reason, so the status line can
// say why the card does not fit.
func TestRetargetSurfacesRefusal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `gpu.retarget: "q1" does not fit gpu1: needs 14 GB, card has 6`, http.StatusInternalServerError)
	}))
	defer srv.Close()
	cfg := appsettings.Settings{ServerURL: srv.URL + "/query"}
	_, err := Retarget(context.Background(), cfg, "q1", "GPU-b", false, "")
	if err == nil || !strings.Contains(err.Error(), "does not fit gpu1") || !strings.Contains(err.Error(), "card has 6") {
		t.Errorf("err = %v, want the server's reason", err)
	}
}

// Rule.String must render exactly as the server's sched.Rule.String does:
// QueuedJob.Rule is compared against it to find the rule that placed a job.
func TestRuleStringMatchesServer(t *testing.T) {
	for _, tc := range []struct {
		r    Rule
		want string
	}{
		{Rule{Kind: "training", Lane: LaneGPU, GPUUUID: "GPU-a"}, "training|*|gpu→GPU-a"},
		{Rule{Skill: "code-*", Lane: LaneSmall}, "*|code-*|small→lane default"},
		{Rule{Lane: LaneCPU}, "*|*|cpu→lane default"},
		{Rule{Kind: "inference", Skill: "qwen3:*", Lane: LaneCloud}, "inference|qwen3:*|cloud→lane default"},
	} {
		if got := tc.r.String(); got != tc.want {
			t.Errorf("String() = %q, want %q", got, tc.want)
		}
	}
}

func TestTierAndLaneNames(t *testing.T) {
	for i, n := range []string{"bugs", "coverage", "conformance", "backburner"} {
		if got := TierName(i + 1); got != n {
			t.Errorf("TierName(%d) = %q, want %q", i+1, got, n)
		}
		if got, ok := TierByName(n); !ok || got != i+1 {
			t.Errorf("TierByName(%q) = %d,%v", n, got, ok)
		}
	}
	if got := TierName(9); got != "tier9" {
		t.Errorf("unknown tier = %q", got)
	}
	if _, ok := TierByName("urgent"); ok {
		t.Error("unknown tier name resolved")
	}
	for lane, want := range map[int]string{LaneCPU: "cpu", LaneGPU: "gpu", LaneCloud: "cloud", LaneSmall: "small"} {
		if got := LaneName(lane); got != want {
			t.Errorf("LaneName(%d) = %q, want %q", lane, got, want)
		}
	}
}

// TestQueueAndClaimFeed401SignsOut: a 401 calls the injected auth-fail hook
// once and stops retrying the same key; a fresh key retries. A server that
// never answers returns a timeout error within the test's bound.
func TestQueueAndClaimFeed401SignsOut(t *testing.T) {
	prevFail, prevClient := authFail, httpClient
	t.Cleanup(func() {
		authFail, httpClient = prevFail, prevClient
		authGuard.mu.Lock()
		authGuard.failed, authGuard.scope = false, ""
		authGuard.mu.Unlock()
	})

	var requests atomic.Int32
	var status atomic.Int32
	status.Store(http.StatusUnauthorized)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if status.Load() == http.StatusOK {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"gpus":[]}`))
			return
		}
		http.Error(w, "expired key", http.StatusUnauthorized)
	}))
	t.Cleanup(srv.Close)

	var hookCalls atomic.Int32
	authFail = func() { hookCalls.Add(1) }
	cfg := appsettings.Settings{ServerURL: srv.URL + "/query", APIKey: "expired"}
	if _, err := Fetch(context.Background(), cfg); err == nil {
		t.Fatal("Fetch with HTTP 401 returned nil error")
	}
	if got := hookCalls.Load(); got != 1 {
		t.Fatalf("auth-fail hook called %d times after 401, want 1", got)
	}
	if _, err := Fetch(context.Background(), cfg); err == nil {
		t.Fatal("Fetch under the same expired key returned nil error")
	}
	if got := requests.Load(); got != 1 {
		t.Fatalf("same key retried the server: %d requests, want 1", got)
	}
	if got := hookCalls.Load(); got != 1 {
		t.Fatalf("auth-fail hook called %d times under same key, want 1", got)
	}
	status.Store(http.StatusOK)
	cfg.APIKey = "fresh"
	if _, err := Fetch(context.Background(), cfg); err != nil {
		t.Fatalf("Fetch with a fresh key after 401: %v", err)
	}
	if got := requests.Load(); got != 2 {
		t.Fatalf("fresh key made %d total requests, want 2", got)
	}

	unblock := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-unblock:
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(func() {
		close(unblock)
		slow.Close()
	})
	httpClient = &http.Client{Timeout: 150 * time.Millisecond}
	start := time.Now()
	_, err := Fetch(context.Background(), appsettings.Settings{ServerURL: slow.URL + "/query", APIKey: "fresh"})
	if err == nil {
		t.Fatal("Fetch against a silent server returned nil error")
	}
	if msg := strings.ToLower(err.Error()); !strings.Contains(msg, "timeout") && !strings.Contains(msg, "deadline") {
		t.Fatalf("silent server error = %v, want a timeout", err)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("silent server took %s, want within 2s", elapsed)
	}
}
