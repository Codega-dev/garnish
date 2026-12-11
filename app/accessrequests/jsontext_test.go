package accessrequests

import "testing"

// TestJSONColumns_Structured pins the jsonb decode: omni serves declaredRoles,
// declaredPermissions and grants as structured JSON, and the enable dialog
// read "0 templates" for mci (which ships two) while they went through
// fmt.Sprint.
func TestJSONColumns_Structured(t *testing.T) {
	roles := []any{
		map[string]any{"name": "mci_user", "grants": []any{map[string]any{"resource": "handler:mci.ticket_get", "action": "invoke"}}},
		map[string]any{"name": "mci_executor", "grants": []any{}},
	}
	tmpls := parseTemplates(jsonText(roles))
	if len(tmpls) != 2 || tmpls[0].Name != "mci_user" || len(tmpls[0].Grants) != 1 {
		t.Fatalf("templates = %+v, want mci_user (1 grant) and mci_executor", tmpls)
	}
	req := requestFromRow(map[string]any{"grants": []any{map[string]any{"resource": "invoices", "action": "write"}}})
	if len(req.Grants) != 1 || req.Grants[0].Resource != "invoices" || req.Grants[0].Action != "write" {
		t.Fatalf("request grants = %+v", req.Grants)
	}
	// A server that sends text still decodes.
	if got := parseTemplates(jsonText(`[{"name":"a","grants":[]}]`)); len(got) != 1 {
		t.Fatalf("string form: %+v", got)
	}
	if jsonText(nil) != "" {
		t.Error("nil should read as empty")
	}
}
