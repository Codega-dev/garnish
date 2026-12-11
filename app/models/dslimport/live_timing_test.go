package dslimport

import (
	"context"
	"os"
	"testing"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/server/schemaadmin"
)

// TestLive_TimeImportStages times the two serial server calls behind the UML
// page's first visit against the configured omni server. Off by default;
// run with GARNISH_LIVE_SCHEMA=1 while the server is up.
//
// Credentials resolve from the app settings file, with env overrides winning
// (useful from WSL, which reads a different user-config dir than the Windows
// app): GARNISH_SERVER_URL, GARNISH_API_KEY.
func TestLive_TimeImportStages(t *testing.T) {
	if os.Getenv("GARNISH_LIVE_SCHEMA") == "" {
		t.Skip("set GARNISH_LIVE_SCHEMA=1 to time against the configured omni server")
	}
	cfg := appsettings.Load()
	if v := os.Getenv("GARNISH_SERVER_URL"); v != "" {
		cfg.ServerURL = v
	}
	if v := os.Getenv("GARNISH_API_KEY"); v != "" {
		cfg.APIKey = v
	}
	if cfg.DataToken() == "" {
		t.Fatalf("no schema admin token: set apiKey in %s or GARNISH_API_KEY",
			appsettings.Path())
	}
	client, err := schemaadmin.New(cfg.ServerURL, cfg.DataToken())
	if err != nil {
		t.Fatalf("schemaadmin.New: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	start := time.Now()
	base, err := client.CurrentDSL(ctx)
	dDSL := time.Since(start)
	if err != nil {
		t.Fatalf("CurrentDSL: %v", err)
	}
	t.Logf("LIVE CurrentDSL: %v (%d bytes)", dDSL, len(base))

	start = time.Now()
	dr, err := client.Describe(ctx, base)
	dDesc := time.Since(start)
	if err != nil {
		t.Fatalf("Describe: %v", err)
	}
	nFields := 0
	for _, td := range dr.Tables {
		nFields += len(td.Fields)
	}
	t.Logf("LIVE Describe: %v (%d tables, %d fields)", dDesc, len(dr.Tables), nFields)

	start = time.Now()
	tables, refs, err := Import(ctx, client, "schema.dsl", []byte(base))
	dConv := time.Since(start)
	if err != nil {
		t.Fatalf("Import: %v", err)
	}
	t.Logf("LIVE Import(convert): %v (%d tables, %d refs)", dConv, len(tables), len(refs))
	t.Logf("LIVE serial server total: %v", dDSL+dDesc)
}
