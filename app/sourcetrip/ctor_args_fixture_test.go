package sourcetrip_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/models/gowrite"
	"example.com/garnish/app/projectwidgets"
)

// TestCtorArgsFixtureRoundTrips reads the ctor-args fixture — a NewCheckbox
// with options and a NewNotice with a body, each value written once, as the
// constructor argument — and asserts a designer save keeps it that way: the
// re-emit carries each value exactly once (no repeated field or setter line)
// and re-reads to the same model.
func TestCtorArgsFixtureRoundTrips(t *testing.T) {
	path := filepath.Join("testdata", "ctor_args.glimmer.go")
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc, drops, err := goread.ParseSourceWithDrops(path, src, reg)
	if err != nil {
		t.Fatalf("ParseSourceWithDrops: %v", err)
	}
	if len(drops) != 0 {
		t.Fatalf("drops = %+v, want none for a canonical fixture", drops)
	}
	out, err := gowrite.Build(path, doc, reg, gowrite.PackageNameFor(path))
	if err != nil {
		t.Fatalf("gowrite.Build: %v", err)
	}
	joined := string(out)
	// Each constructor-supplied value is written exactly once, as the
	// constructor argument.
	for _, want := range []string{
		`check := inputs.NewCheckbox("check", []string{"Agree", "Disagree"})`,
		`notice := inputs.NewNotice("notice", "Watch out")`,
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("re-emit lacks %q:\n%s", want, joined)
		}
	}
	for _, dup := range []string{`"Agree"`, `"Disagree"`, `"Watch out"`} {
		if n := strings.Count(joined, dup); n != 1 {
			t.Errorf("%s appears %d times, want exactly once:\n%s", dup, n, joined)
		}
	}
	// No second copy as a field or setter line.
	for _, line := range []string{"check.Options", "check.SetOptions", "notice.Body"} {
		if strings.Contains(joined, line) {
			t.Errorf("re-emit repeats the constructor value as %q:\n%s", line, joined)
		}
	}
	// The re-emit re-reads to the same model: a fixed point, nothing lost.
	doc2, drops, err := goread.ParseSourceWithDrops(path, out, reg)
	if err != nil {
		t.Fatalf("re-parse of the re-emit: %v", err)
	}
	if len(drops) != 0 {
		t.Fatalf("re-parse drops = %+v, want none", drops)
	}
	a, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("marshal first read: %v", err)
	}
	b, err := json.Marshal(doc2)
	if err != nil {
		t.Fatalf("marshal second read: %v", err)
	}
	if string(a) != string(b) {
		t.Errorf("re-emit re-reads to a different model:\nfirst:  %s\nsecond: %s", a, b)
	}
}
