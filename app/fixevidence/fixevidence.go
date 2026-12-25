package fixevidence

import (
	"encoding/json"
	"strings"
)

// Record is the stored fix evidence for one bug: what the before/after
// pictures, the checks, the added tests and the diff showed when the fix
// was produced. It decodes the data.evidence version 1 contract: shots
// carry name/scene/status/before/after/diff/changed_pixels/total_pixels,
// checks carry name/ok/detail, and the added tests are the tests_added
// strings joined with the regression entries by test name.
type Record struct {
	Version      int     `json:"version"`
	Source       string  `json:"source"`
	Repo         string  `json:"repo"`
	BeforeRef    string  `json:"before_ref"`
	AfterRef     string  `json:"after_ref"`
	At           string  `json:"at"`
	Shots        []Shot  `json:"shots"`
	ShotsOmitted int     `json:"shots_omitted"`
	Checks       []Check `json:"checks"`
	Tests        []Test  `json:"tests"`
	Diff         Diff    `json:"diff"`
	Note         string  `json:"note"`
}

// Shot is one before/after picture comparison. Status is one of changed,
// added, removed or unchanged. The three paths are omni Files paths when
// present; the view shows only the pictures that exist.
type Shot struct {
	Name        string
	Scene       string
	Status      string
	Changed     int
	Total       int
	SizeChanged bool
	Note        string
	BeforePath  string
	AfterPath   string
	ChangedPath string
}

// Check is one verification the producer ran while making the fix.
type Check struct {
	Name   string
	Passed bool
	Detail string
}

// Test is one test the fix added, with its regression result: the
// regression entry's before value (fail, no_build, pass or unknown),
// plus that entry's after and detail values.
type Test struct {
	Name       string
	Regression string
	After      string
	Detail     string
}

// Diff summarises the fix's patch and names the stored patch file.
type Diff struct {
	Files          int
	Added          int
	Removed        int
	PatchPath      string
	PatchTruncated bool
}

// Decode reads data["evidence"]. The evidence value must be an object whose
// version is 1; anything else returns false with the zero Record. A missing
// or mistyped field inside an accepted object stays at its zero value.
func Decode(data map[string]any) (Record, bool) {
	if data == nil {
		return Record{}, false
	}
	raw, ok := data["evidence"]
	if !ok {
		return Record{}, false
	}
	obj, ok := raw.(map[string]any)
	if !ok || obj == nil {
		return Record{}, false
	}
	if asInt(obj["version"]) != 1 {
		return Record{}, false
	}

	rec := Record{}
	rec.Version = 1
	rec.Source = asString(obj["source"])
	rec.Repo = asString(obj["repo"])
	rec.BeforeRef = asString(obj["before_ref"])
	rec.AfterRef = asString(obj["after_ref"])
	rec.At = asString(obj["at"])
	rec.ShotsOmitted = asInt(obj["shots_omitted"])
	rec.Note = asString(obj["note"])

	if items, ok := obj["shots"].([]any); ok {
		for _, item := range items {
			m, ok := item.(map[string]any)
			if !ok || m == nil {
				continue
			}
			rec.Shots = append(rec.Shots, decodeShot(m))
		}
	}
	if items, ok := obj["checks"].([]any); ok {
		for _, item := range items {
			m, ok := item.(map[string]any)
			if !ok || m == nil {
				continue
			}
			rec.Checks = append(rec.Checks, decodeCheck(m))
		}
	}
	rec.Tests = decodeTests(obj)

	if d, ok := obj["diff"].(map[string]any); ok && d != nil {
		rec.Diff = decodeDiff(d)
	} else {
		rec.Diff = decodeDiff(obj)
	}
	return rec, true
}

func decodeShot(m map[string]any) Shot {
	s := Shot{
		Name:        asString(m["name"]),
		Scene:       asString(m["scene"]),
		SizeChanged: asBool(m["size_changed"]),
		Note:        asString(m["note"]),
		BeforePath:  asString(m["before"]),
		AfterPath:   asString(m["after"]),
		ChangedPath: asString(m["diff"]),
		Changed:     asInt(m["changed_pixels"]),
		Total:       asInt(m["total_pixels"]),
	}
	s.Status = strings.ToLower(strings.TrimSpace(asString(m["status"])))
	if s.Status == "" {
		switch {
		case s.Changed > 0 || s.ChangedPath != "":
			s.Status = "changed"
		case s.BeforePath == "" && s.AfterPath != "":
			s.Status = "added"
		case s.AfterPath == "" && s.BeforePath != "":
			s.Status = "removed"
		default:
			s.Status = "unchanged"
		}
	}
	return s
}

func decodeCheck(m map[string]any) Check {
	return Check{
		Name:   asString(m["name"]),
		Passed: asBool(m["ok"]),
		Detail: asString(m["detail"]),
	}
}

// decodeTests joins the tests_added strings with the regression entries
// by test name. One Test is built per tests_added string, in order,
// with Regression, After and Detail from its regression entry (empty
// when no entry matches); then a Test is appended for each regression
// entry whose test is not in tests_added.
func decodeTests(obj map[string]any) []Test {
	type regressionEntry struct {
		test   string
		before string
		after  string
		detail string
	}
	var entries []regressionEntry
	if items, ok := obj["regression"].([]any); ok {
		for _, item := range items {
			m, ok := item.(map[string]any)
			if !ok || m == nil {
				continue
			}
			entries = append(entries, regressionEntry{
				test:   asString(m["test"]),
				before: strings.ToLower(strings.TrimSpace(asString(m["before"]))),
				after:  asString(m["after"]),
				detail: asString(m["detail"]),
			})
		}
	}
	byTest := make(map[string]regressionEntry)
	for _, e := range entries {
		if _, seen := byTest[e.test]; !seen {
			byTest[e.test] = e
		}
	}
	var tests []Test
	seen := make(map[string]bool)
	if items, ok := obj["tests_added"].([]any); ok {
		for _, item := range items {
			name, ok := item.(string)
			if !ok {
				continue
			}
			seen[name] = true
			t := Test{Name: name}
			if e, ok := byTest[name]; ok {
				t.Regression = e.before
				t.After = e.after
				t.Detail = e.detail
			}
			tests = append(tests, t)
		}
	}
	for _, e := range entries {
		if seen[e.test] {
			continue
		}
		tests = append(tests, Test{Name: e.test, Regression: e.before, After: e.after, Detail: e.detail})
	}
	return tests
}

func decodeDiff(m map[string]any) Diff {
	return Diff{
		Files:          asInt(m["files"]),
		Added:          asInt(m["added"]),
		Removed:        asInt(m["removed"]),
		PatchPath:      asString(m["patch_path"]),
		PatchTruncated: asBool(m["patch_truncated"]),
	}
}

func asString(v any) string {
	s, _ := v.(string)
	return s
}

func asBool(v any) bool {
	b, _ := v.(bool)
	return b
}

func asInt(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case int32:
		return int(n)
	case int64:
		return int(n)
	case float64:
		return int(n)
	case float32:
		return int(n)
	case json.Number:
		i, _ := n.Int64()
		return int(i)
	}
	return 0
}
