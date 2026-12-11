package pages

import (
	"context"
	"encoding/json"
	"strings"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/expert"
	"example.com/garnish/app/server/gql"
)

// nominateViaOmni asks mci's nominate handler through omni's plugin
// reverse-RPC route — the same transport as search.query — and verifies
// the returned sources. An unknown handler, a handler error, or an
// unparseable result all mean no nomination: the clarify turn then
// proceeds without it, exactly as before.
//
// Model routing lives server-side: the desktop never dials a model for
// nomination.
func nominateViaOmni(ctx context.Context, cfg appsettings.Settings, brief string) (expert.Nomination, bool) {
	if strings.TrimSpace(cfg.ServerURL) == "" {
		return expert.Nomination{}, false
	}
	raw, err := gql.New(cfg.ServerURL, cfg.DataToken()).PluginCall(ctx, "mci.nominate", map[string]any{"brief": brief})
	if err != nil {
		return expert.Nomination{}, false
	}
	nom, ok := parseNomination(string(raw))
	if !ok {
		return expert.Nomination{}, false
	}
	return expert.Nomination{Features: nom.Features, Sources: verifySources(ctx, cfg, brief, nom.Sources)}, true
}

// parseNomination reads one nominate-tool result into the shared
// checklist shape. It reports false when no features survive — an empty
// checklist is not a nomination.
func parseNomination(text string) (expert.Nomination, bool) {
	t := strings.TrimSpace(text)
	if i := strings.Index(t, "```"); i >= 0 {
		t = t[i+3:]
		t = strings.TrimPrefix(t, "json")
		if j := strings.Index(t, "```"); j >= 0 {
			t = t[:j]
		}
		t = strings.TrimSpace(t)
	}
	if start, end := strings.IndexByte(t, '{'), strings.LastIndexByte(t, '}'); start >= 0 && end > start {
		t = t[start : end+1]
	}
	var nom expert.Nomination
	if err := json.Unmarshal([]byte(t), &nom); err != nil {
		return expert.Nomination{}, false
	}
	kept := nom.Features[:0]
	for _, f := range nom.Features {
		if strings.TrimSpace(f) != "" {
			kept = append(kept, strings.TrimSpace(f))
		}
	}
	nom.Features = kept
	if len(nom.Features) == 0 {
		return expert.Nomination{}, false
	}
	return nom, true
}

// verifySources pins one search.query call to the nominated URLs and
// returns the ones the server actually fetched, in rank order. A failed
// search yields no sources rather than no nomination: the features stand
// on their own, the citations do not.
func verifySources(ctx context.Context, cfg appsettings.Settings, brief string, sources []string) []string {
	if len(sources) == 0 {
		return nil
	}
	resp, err := searchPlugin(ctx, cfg, brief, len(sources), searchOptions{
		Sources: true, PinnedURLs: sources,
	})
	if err != nil {
		return nil
	}
	var out []string
	for _, h := range resp.Results {
		if strings.TrimSpace(h.URL) != "" {
			out = append(out, h.URL)
		}
	}
	return out
}

// nominationSystem appends a verified nomination to the clarify system
// prompt, so the model presents the features as the include/exclude list
// the base prompt already asks for — now with something to present.
func nominationSystem(nom expert.Nomination) string {
	return clarifySystem + "\n\nExpert-nominated standard features for this request:\n" + expert.RenderClarify(nom)
}
