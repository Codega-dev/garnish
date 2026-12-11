package pages

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/dslimport"
	"example.com/garnish/app/server/schemaadmin"
)

// Live end-to-end check of the UML page's import against a real omni server.
//
// The unit tests above pin the pipeline against a fixture, which is exactly how
// the ticket kinds went missing unnoticed: the fixture never contained one. This
// runs the same code over whatever the configured server is actually serving, so
// a dialect the fixture doesn't anticipate still fails loudly.
//
// Off by default — it needs a reachable server and a token. Enable with
// GARNISH_LIVE_SCHEMA=1 (uses the app's own settings.json).
func TestLive_ServerSchemaImportsAndRoundTrips(t *testing.T) {
	if os.Getenv("GARNISH_LIVE_SCHEMA") == "" {
		t.Skip("set GARNISH_LIVE_SCHEMA=1 to run against the configured omni server")
	}
	cfg := appsettings.Load()
	client, err := schemaadmin.New(cfg.ServerURL, cfg.DataToken())
	if err != nil {
		t.Fatalf("schemaadmin.New(%q): %v", cfg.ServerURL, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	base, err := client.CurrentDSL(ctx)
	if err != nil {
		t.Fatalf("GET /schema/dsl: %v", err)
	}

	// Every block the server sent must be one this build understands; anything
	// else is silently dropped from the draft we would push back.
	if unknown := unknownBlockNames(base); len(unknown) > 0 {
		t.Errorf("server sent block kinds this build cannot parse: %v", unknown)
	}

	draft, _ := mergeDraft(base, loadLocalDelta(resolveSchemaDir()))
	serverTables, _, err := dslimport.Import(ctx, client, "schema.dsl", []byte(base))
	if err != nil {
		t.Fatalf("describe server DSL: %v", err)
	}
	draftTables, refs, err := dslimport.Import(ctx, client, "schema.dsl", []byte(draft))
	if err != nil {
		t.Fatalf("describe merged draft: %v", err)
	}
	if len(draftTables) < len(serverTables) {
		t.Errorf("the draft lost %d of the server's %d tables: %v",
			len(serverTables)-len(draftTables), len(serverTables),
			missingNames(serverTables, draftTables))
	}
	t.Logf("server serves %d tables; draft parses to %d", len(serverTables), len(draftTables))

	// The page's central safety property, against real text: importing and
	// immediately pushing must be a no-op.
	doc := models.New()
	u := newUmlForImportTest(doc)
	u.pendingImport <- schemaImport{
		dsl: draft, tables: draftTables, refs: refs, doc: doc,
		unknown: unknownBlockNames(base),
	}
	u.pollImport()

	if u.driftReason != "" {
		t.Errorf("live schema is not push-safe: %s", u.driftReason)
	}
	if got := u.desiredDSL(); got != draft {
		t.Errorf("live schema did not round-trip; first difference at %s", firstDiff(draft, got))
	}

	// The property that actually protects the user's data: what an untouched
	// page would push must plan to no migration at all. /schema/plan is
	// read-only. Skipped when the delta overlays tables the server hasn't seen —
	// those legitimately plan as creates.
	if len(loadLocalDelta(resolveSchemaDir())) > 0 {
		t.Log("local delta present; skipping the no-op plan assertion")
		return
	}
	plan, err := client.Plan(ctx, u.desiredDSL())
	if err != nil {
		t.Fatalf("POST /schema/plan: %v", err)
	}
	if !plan.NoOp {
		t.Errorf("an unedited import plans %d migration step(s) (destructive=%v); first: %s",
			len(plan.Steps), plan.Destructive, firstStepDescription(plan))
	}
}

func firstStepDescription(p schemaadmin.Result) string {
	if len(p.Steps) == 0 {
		return "(none)"
	}
	return p.Steps[0].Description
}

func missingNames(want, got []models.Table) []string {
	have := make(map[string]bool, len(got))
	for _, t := range got {
		have[t.Name] = true
	}
	var out []string
	for _, t := range want {
		if !have[t.Name] {
			out = append(out, t.Name)
		}
	}
	return out
}

// firstDiff locates where two DSL texts diverge, reported by line so a failure
// points at the construct that broke rather than dumping both documents.
func firstDiff(a, b string) string {
	al, bl := strings.Split(a, "\n"), strings.Split(b, "\n")
	for i := 0; i < len(al) && i < len(bl); i++ {
		if al[i] != bl[i] {
			return "line " + itoa(i+1) + ":\n  draft:   " + al[i] + "\n  desired: " + bl[i]
		}
	}
	return "line " + itoa(min(len(al), len(bl))+1) + ": one text is longer"
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}
