package sourcetrip

import (
	"go/ast"
	"go/parser"
	"strings"
	"testing"
)

// TestNoticeCtorText_RoundTrips pins that NewNotice's second argument (the
// body) is read into Body and written back into the constructor, not dropped
// to "" and re-emitted as a separate Body assignment.
func TestNoticeCtorText_RoundTrips(t *testing.T) {
	expr, err := parser.ParseExpr(`inputs.NewNotice("n1", "Original text was removed")`)
	if err != nil {
		t.Fatal(err)
	}
	id, props, err := Parse("*inputs.Notice", expr.(*ast.CallExpr), nil)
	if err != nil {
		t.Fatal(err)
	}
	if id != "n1" || props["Body"] != "Original text was removed" {
		t.Fatalf("Parse: id=%q Body=%v", id, props["Body"])
	}
	lines, _, _ := Emit("*inputs.Notice", "n", id, props)
	joined := strings.Join(lines, "\n")
	want := `n := inputs.NewNotice("n1", "Original text was removed")`
	if !strings.Contains(joined, want) {
		t.Fatalf("Emit lacks %q:\n%s", want, joined)
	}
	if strings.Contains(joined, "n.Body") {
		t.Errorf("Body also emitted as a field line:\n%s", joined)
	}
}
