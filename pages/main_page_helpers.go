package pages

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/server/gql"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// shellDestButton returns page i's destination button in the AppShell's
// chrome, or nil. It reads the shell's destination group rather than calling
// core.FindByID on the shell: the group lists only its visible buttons as
// children, so a hidden destination (a dev page while mci is absent) would
// never be found by id, and could not be shown again.
func shellDestButton(shell *inputs.AppShell, i int) *inputs.Button {
	if shell == nil {
		return nil
	}
	group, _ := core.FindByID(shell, shell.ID()+"-nav").(*inputs.ButtonGroup)
	if group == nil {
		return nil
	}
	id := shell.ID() + "-dest-" + strconv.Itoa(i)
	for j := 0; j < group.Len(); j++ {
		if btn := group.Button(j); btn != nil && btn.ID() == id {
			return btn
		}
	}
	return nil
}

// Helpers shared by the pages that remain after the Assistant page was
// removed. They lived in the Assistant's files while it was their first
// caller; the New Page dialog and its source nominator still use them.

// searchHit is one result from the search plugin (search.query).
type searchHit struct {
	DocID        string `json:"doc_id"`
	Path         string `json:"path"`
	SectionTitle string `json:"section_title"`
	Breadcrumb   string `json:"breadcrumb"`
	URL          string `json:"url"`
	Excerpt      string `json:"excerpt"`
	StartLine    int    `json:"start_line"`
	EndLine      int    `json:"end_line"`
	Rank         int    `json:"rank"`
	// Score is deliberately not rendered: its meaning changes with the
	// search mode, so showing it would read as a relevance percentage it
	// is not. Rank carries the ranking instead.
	Score float64 `json:"score"`
}

// searchResponse is the search plugin's reply. The *GLFM fields arrive
// pre-rendered — the plugin is the single producer of that format, and
// garnish displays what it returns rather than re-rendering from the hits
// (see the glimmer knowledge base, docs/kb/glfm.md).
type searchResponse struct {
	QueryID      string      `json:"query_id"`
	Results      []searchHit `json:"results"`
	ResultsGLFM  string      `json:"results_glfm"`
	Summary      string      `json:"summary"`
	SummaryGLFM  string      `json:"summary_glfm"`
	SummaryError string      `json:"summary_error"`
}

// searchOptions selects what one query asks the plugin for.
type searchOptions struct {
	// Summary asks the server to write an answer from the results. It is
	// false when no LLM is reachable, which is what makes /search work as
	// pure retrieval.
	Summary bool
	// Sources asks for the results themselves, so the answer can cite them.
	Sources bool
	// PinnedURLs pins verification to MoE-nominated sources: the server
	// fetches only these URLs instead of the broad corpus. Empty means a
	// normal corpus search. Unknown servers ignore it.
	PinnedURLs []string
}

// searchPlugin calls the omni search plugin's reverse-RPC handler through
// the shared gql plugin transport (same origin and bearer as the GraphQL
// client) — no hand-rolled HTTP per skill.
func searchPlugin(ctx context.Context, cfg appsettings.Settings, query string, k int, opts searchOptions) (searchResponse, error) {
	body := map[string]any{
		"query": query, "k": k, "mode": "hybrid",
		"include": map[string]any{
			"results": opts.Sources,
			"summary": opts.Summary,
			"glfm":    true,
		},
	}
	if len(opts.PinnedURLs) > 0 {
		body["urls"] = opts.PinnedURLs
	}
	raw, err := gql.New(cfg.ServerURL, cfg.DataToken()).PluginCall(ctx, "search.query", body)
	if err != nil {
		return searchResponse{}, fmt.Errorf("search plugin unavailable (%v) — is `omni dev search` running with its sources synced?", err)
	}
	var resp searchResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return searchResponse{}, fmt.Errorf("decode search results: %w", err)
	}
	return resp, nil
}

// comboValue reads a single-select ComboBox's current option, defaulting to the
// first when nothing valid is selected.
func comboValue(c *inputs.ComboBox) string {
	opts := c.Options()
	if len(opts) == 0 {
		return ""
	}
	if c.Selected < 0 || c.Selected >= len(opts) {
		return opts[0]
	}
	return opts[c.Selected]
}

func truncateLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	s = strings.TrimSpace(s)
	const max = 72
	if len(s) > max {
		s = strings.TrimSpace(s[:max]) + "…"
	}
	return s
}
