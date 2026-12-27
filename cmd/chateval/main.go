// Command chateval measures the chat model against a fixed tool-calling
// case set: it drives a real omnichat.Service against a live omni and
// records which tools the model called.
//
// It judges tool choice and arguments only — whether the model picked the
// right tool and wrote a valid call — never answer quality. Running it
// needs a live server and a signed-in credential (the person's saved app
// settings), so it is run by the owner, not by the gate. The gate covers
// the scoring with fakes (see score_test.go and cases_test.go).
//
// Every write is declined: the approver records the proposal and refuses,
// so the model's call is counted and never executed. Cases create chat
// conversations but perform no writes.
//
// Usage:
//
//	chateval [-model id]... [-cases cmd/chateval/cases.json] [-only prefix] [-out results.json]
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/chatbackend"
	"example.com/garnish/app/server/gql"
	"example.com/omni/omnichat"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/llmchat"
)

// evalExpect is one case's typed expectation: the first decisive tool and
// optional checks on its arguments. An empty Tool expects no tool at all.
type evalExpect struct {
	Tool        string   `json:"tool"`
	ArgsContain []string `json:"args_contain,omitempty"`
	ArgsMatch   string   `json:"args_match,omitempty"`
	Before      []string `json:"before,omitempty"`
}

// evalCase is one fixed row of cases.json.
type evalCase struct {
	ID     string     `json:"id"`
	Group  string     `json:"group"`
	Prompt string     `json:"prompt"`
	Expect evalExpect `json:"expect"`
}

// callRecord is one attempted tool call in turn order: actual calls from
// the tool source plus declined proposals from the approver (which never
// reach the tool source, so the approver records them).
type callRecord struct {
	Name string
	Args string
}

// evalResult is one scored case.
type evalResult struct {
	Model  string   `json:"model"`
	ID     string   `json:"id"`
	Group  string   `json:"group"`
	Pass   bool     `json:"pass"`
	Reason string   `json:"reason,omitempty"`
	Tools  []string `json:"tools"`
	Steps  int      `json:"steps"`
	WallMS int64    `json:"wall_ms"`
}

// modelFlag collects repeatable -model values.
type modelFlag []string

func (m *modelFlag) String() string { return strings.Join(*m, ",") }
func (m *modelFlag) Set(v string) error {
	*m = append(*m, v)
	return nil
}

func main() {
	var models modelFlag
	casesPath := flag.String("cases", "cmd/chateval/cases.json", "case file (repo-root-relative)")
	only := flag.String("only", "", "run only cases whose id starts with this prefix")
	out := flag.String("out", "", "write full JSON results to this file")
	flag.Var(&models, "model", "model id to evaluate (repeatable; default is the plugin's default)")
	flag.Parse()

	cases, err := loadCases(resolveCasesPath(*casesPath))
	if err != nil {
		fatalf("chateval: %v", err)
	}
	if *only != "" {
		kept := cases[:0:0]
		for _, c := range cases {
			if strings.HasPrefix(c.ID, *only) {
				kept = append(kept, c)
			}
		}
		cases = kept
		if len(cases) == 0 {
			fatalf("chateval: no cases match -only %q", *only)
		}
	}

	settings := appsettings.Load()
	if !settings.HasDataToken() {
		fatalf("chateval: no saved credential (sign in first); refusing to run without a person")
	}
	client := gql.ClientFromAppSettings()
	origin := settings.Origin()
	token := settings.DataToken()

	wantModels := []string(models)
	if len(wantModels) == 0 {
		wantModels = []string{""}
	}

	var all []evalResult
	for _, model := range wantModels {
		results := make([]evalResult, 0, len(cases))
		for _, c := range cases {
			results = append(results, runCase(client, origin, token, model, c))
		}
		printModelTable(displayModel(model), cases, results)
		all = append(all, results...)
	}

	if *out != "" {
		raw, err := json.MarshalIndent(all, "", "  ")
		if err != nil {
			fatalf("chateval: encode results: %v", err)
		}
		if err := os.WriteFile(*out, append(raw, '\n'), 0o644); err != nil {
			fatalf("chateval: write %s: %v", *out, err)
		}
		fmt.Printf("wrote %d results to %s\n", len(all), *out)
	}
	// Failed cases never change the exit code: only setup errors exit non-zero.
}

// resolveCasesPath also accepts the bare "cases.json" when the binary runs
// from inside cmd/chateval.
func resolveCasesPath(p string) string {
	if _, err := os.Stat(p); err == nil {
		return p
	}
	if alt := "cases.json"; p != alt {
		if _, err := os.Stat(alt); err == nil {
			return alt
		}
	}
	return p
}

// displayModel names a model for the report: "" is the server default.
func displayModel(m string) string {
	if m == "" {
		return "default"
	}
	return m
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(2)
}

// loadCases parses the fixed case file.
func loadCases(path string) ([]evalCase, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read cases %s: %w", path, err)
	}
	var cases []evalCase
	if err := json.Unmarshal(raw, &cases); err != nil {
		return nil, fmt.Errorf("parse cases %s: %w", path, err)
	}
	if len(cases) == 0 {
		return nil, fmt.Errorf("no cases in %s", path)
	}
	return cases, nil
}

// runCase drives one prompt through a real omnichat.Service in its
// own new conversation (step limit 6), recording every attempted
// tool call, and scores it. The client is unused: chatbackend.Config
// builds the service's own client for the endpoint.
func runCase(_ *gql.Client, origin, token, model string, c evalCase) evalResult {
	rec := &recorder{}
	cfg := chatbackend.Config(origin+"/query", token)
	svc := omnichat.NewService(cfg)
	svc.SetSystem(chatbackend.SystemPrompt)
	svc.SetMaxSteps(6)
	svc.SetTools(&recordSource{inner: omnichat.NewToolSource(cfg), rec: rec})
	svc.SetApprover(&declineApprover{rec: rec})
	if model != "" {
		svc.SetDefaultModel(model)
	}
	// Steps are the model rounds the session ran: one per tool call
	// plus the final answer round, so a turn that calls k tools took
	// k+1 steps (a turn that errors out counts only the rounds it
	// completed, which the call count still bounds).
	req := inputs.ChatRequest{Text: c.Prompt}
	start := time.Now()
	err := svc.Respond(context.Background(), req, func(inputs.ChatChunk) {})
	wall := time.Since(start)
	calls := rec.list()
	pass, reason := scoreCase(c.Expect, calls)
	if err != nil && pass {
		pass = false
		reason = "service error: " + err.Error()
	}
	names := make([]string, 0, len(calls))
	for _, call := range calls {
		names = append(names, call.Name)
	}
	steps := len(calls) + 1
	if err != nil {
		steps = len(calls)
	}
	return evalResult{
		Model:  displayModel(model),
		ID:     c.ID,
		Group:  c.Group,
		Pass:   pass,
		Reason: reason,
		Tools:  names,
		Steps:  steps,
		WallMS: wall.Milliseconds(),
	}
}

// recorder holds every attempted tool call in order. Both the tool-source
// wrapper (actual calls) and the approver (declined proposals, which never
// reach the tool source) append here, so a declined write still counts as
// called.
type recorder struct {
	mu    sync.Mutex
	calls []callRecord
}

func (r *recorder) add(name, args string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, callRecord{Name: name, Args: args})
}

func (r *recorder) list() []callRecord {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]callRecord(nil), r.calls...)
}

// recordSource wraps the real omni tool source and records every call.
type recordSource struct {
	inner llmchat.ToolSource
	rec   *recorder
}

func (s *recordSource) Tools(ctx context.Context) ([]llmchat.Tool, error) {
	return s.inner.Tools(ctx)
}

func (s *recordSource) Call(ctx context.Context, name string, args json.RawMessage) (llmchat.ToolResult, error) {
	s.rec.add(name, string(args))
	return s.inner.Call(ctx, name, args)
}

// declineApprover records every proposal and refuses it: the model's call
// is counted and never executed, so cases that expect a write touch no
// real data.
type declineApprover struct {
	rec *recorder
}

func (a *declineApprover) AwaitApproval(_ context.Context, p inputs.ChatToolProposal) (bool, error) {
	a.rec.add(p.Name, p.Detail)
	return false, nil
}
