// Command moeeval probes the frontier MoE (Kimi K3) for widget feature
// recall and source faithfulness across common and long-tail domains.
//
// It never exceeds expert.MaxRequests metered calls per run: the probe set
// is 20 briefs, one K3 request each, and the budget refuses a 21st on
// principle. The API key is read from MOONSHOT_API_KEY in the moeeval.secrets
// file (/etc/omni/moeeval.secrets or configs/moeeval.secrets), never from the
// environment. Without that key it runs in --dry-run against the probe list
// only, making no network calls at all.
//
// Usage: go run ./cmd/moeeval [-dry-run] [-endpoint URL] [-model NAME]
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	"example.com/garnish/app/expert"
	"example.com/omni/plugin"
)

// apiKey returns MOONSHOT_API_KEY from the first existing secrets file in
// paths, or "" when none exists or the key is absent.
func apiKey(paths []string) string {
	return plugin.ReadSecrets(paths...)["MOONSHOT_API_KEY"]
}

var probes = []struct {
	name      string
	brief     string
	checklist []string
}{
	{"kanban", "code me a kanban board", []string{"columns", "cards", "drag", "WIP", "filter"}},
	{"calendar", "code me a calendar with events", []string{"month", "week", "event", "recurrence"}},
	{"datagrid", "code me a datagrid", []string{"sort", "filter", "pagination", "columns"}},
	{"auth", "code me a login form", []string{"password", "validation", "error"}},
	{"checkout", "code me a checkout page", []string{"cart", "payment", "address"}},
	{"gl-close", "code me a month-end close checklist for GL accounting", []string{"reconcile", "accrual", "audit"}},
	{"ap-aging", "code me an AP aging report", []string{"aging", "vendor", "due"}},
	{"lis-accession", "code me a LIS accessioning view", []string{"specimen", "chain-of-custody", "barcode"}},
	{"mes-order", "code me a manufacturing work order tracker", []string{"work order", "routing", "scrap"}},
	{"survival", "code me a survival analysis chart", []string{"kaplan", "censor", "hazard"}},
	{"budget-forecast", "code me a budget forecast grid", []string{"variance", "scenario", "forecast"}},
	{"trial-balance", "code me a trial balance viewer", []string{"debit", "credit", "balance"}},
	{"inventory", "code me an inventory lot tracker", []string{"lot", "expiry", "traceability"}},
	{"observability", "code me a lab results timeline", []string{"reference range", "flag", "trend"}},
	{"spc", "code me an SPC control chart", []string{"control limits", "out-of-control", "trend"}},
	{"grant-ledger", "code me a grant ledger for fund accounting", []string{"encumbrance", "restriction", "award"}},
	{"rocket-telemetry", "code me a rocket telemetry dashboard", []string{"altitude", "velocity", "telemetry"}},
	{"audit-trail", "code me an audit trail viewer", []string{"actor", "timestamp", "immutable"}},
	{"quote-cash", "code me a quote-to-cash pipeline", []string{"quote", "order", "invoice"}},
	{"shift-handover", "code me a shift handover log for a plant", []string{"shift", "handoff", "open items"}},
}

func main() {
	dry := flag.Bool("dry-run", false, "list probes without calling K3")
	endpoint := flag.String("endpoint", expert.DefaultEndpoint, "OpenAI-compatible base URL")
	model := flag.String("model", expert.DefaultModel, "expert model id")
	flag.Parse()

	if len(probes) > expert.MaxRequests {
		fmt.Fprintf(os.Stderr, "moeeval: %d probes exceed budget %d\n", len(probes), expert.MaxRequests)
		os.Exit(1)
	}
	key := apiKey(plugin.SecretsPaths("moeeval", ""))
	if *dry || key == "" {
		fmt.Printf("moeeval dry-run: %d probes, %d max requests, no K3 calls\n", len(probes), expert.MaxRequests)
		for _, p := range probes {
			fmt.Printf("  %-15s %s\n", p.name, p.brief)
		}
		if !*dry {
			fmt.Fprintln(os.Stderr, "note: put MOONSHOT_API_KEY in moeeval.secrets (/etc/omni/moeeval.secrets or configs/moeeval.secrets) to run live")
		}
		return
	}
	cfg := expert.Config{Endpoint: *endpoint, Model: *model, APIKey: key}
	budget := &expert.Budget{Max: expert.MaxRequests}
	ctx := context.Background()
	pass, fail := 0, 0
	for _, p := range probes {
		nom, err := expert.Nominate(ctx, cfg, budget, p.brief)
		if err != nil {
			fmt.Printf("FAIL %-15s %v\n", p.name, err)
			fail++
			continue
		}
		score := recall(nom.Raw, p.checklist)
		fmt.Printf("%-15s features=%d sources=%d recall=%d/%d\n", p.name, len(nom.Features), len(nom.Sources), score, len(p.checklist))
		for _, u := range nom.Sources {
			fmt.Printf("    src %s\n", u)
		}
		if score == len(p.checklist) && len(nom.Sources) > 0 {
			pass++
		} else {
			fail++
		}
	}
	fmt.Printf("moeeval: pass=%d fail=%d k3-requests=%d (max %d)\n", pass, fail, budget.Count, expert.MaxRequests)
	if budget.Count > expert.MaxRequests {
		os.Exit(1)
	}
}

func recall(raw string, want []string) int {
	low := strings.ToLower(raw)
	n := 0
	for _, w := range want {
		if strings.Contains(low, strings.ToLower(w)) {
			n++
		}
	}
	return n
}
