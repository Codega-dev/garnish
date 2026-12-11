package gqlsource

import "testing"

// TestOrderEnumValue pins the column-name → engine order-enum mapping: omni
// rejects the whole query when a camelCase name reaches `orderBy`, so a
// sorted table showed no rows at all (the Training page's run list did).
func TestOrderEnumValue(t *testing.T) {
	for in, want := range map[string]string{
		"createdAt":       "CREATED_AT",
		"created_at":      "CREATED_AT",
		"CREATED_AT":      "CREATED_AT",
		"path":            "PATH",
		"baselineCompile": "BASELINE_COMPILE",
		"outDir":          "OUT_DIR",
		"stateId":         "STATE_ID",
		"rpcTimeoutSecs":  "RPC_TIMEOUT_SECS",
	} {
		if got := OrderEnumValue(in); got != want {
			t.Errorf("OrderEnumValue(%q) = %q, want %q", in, got, want)
		}
	}
	if got := gqlOrderByList([]OrderClause{{Field: "createdAt", Direction: "DESC"}}); got != "[{field: CREATED_AT, direction: DESC}]" {
		t.Errorf("gqlOrderByList = %s", got)
	}
}
