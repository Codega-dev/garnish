package fixevidence

import (
	"encoding/json"
	"strconv"
	"strings"
)

// Record is the stored fix evidence for one bug: what the before/after
// pictures, the checks, the added tests and the diff showed when the fix
// was produced.
type Record struct {
	Version      int     `json:"version"`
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

// Test is one test the fix added, with its regression result: fail,
// no_build, pass or unknown.
type Test struct {
	Name       string
	Regression string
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
	if items, ok := obj["tests"].([]any); ok {
		for _, item := range items {
			m, ok := item.(map[string]any)
			if !ok || m == nil {
				continue
			}
			rec.Tests = append(rec.Tests, decodeTest(m))
		}
	}

	if d, ok := obj["diff"].(map[string]any); ok && d != nil {
		rec.Diff = decodeDiff(d)
	} else {
		rec.Diff = decodeDiff(obj)
	}
	return rec, true
}

func decodeShot(m map[string]any) Shot {
	s := Shot{Scene: asString(m["scene"])}
	s.Status = firstString(m, "status", "kind", "change", "result", "state")
	s.Status = strings.ToLower(strings.TrimSpace(s.Status))
	s.Total = asInt(m["total"])
	s.SizeChanged = asBool(m["size_changed"])
	s.Note = asString(m["note"])
	s.BeforePath = firstString(m, "before_path", "before", "before_image", "before_file")
	s.AfterPath = firstString(m, "after_path", "after", "after_image", "after_file")
	s.ChangedPath = firstString(m, "changed_path", "diff_path", "changed_image", "diff", "changed_file")
	s.Changed = asInt(m["changed"])
	if s.Changed == 0 {
		if path, ok := m["changed"].(string); ok && s.ChangedPath == "" {
			s.ChangedPath = path
		}
	}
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
	c := Check{
		Name:   asString(m["name"]),
		Detail: asString(m["detail"]),
	}
	if v, ok := m["passed"]; ok {
		c.Passed = asBool(v)
	} else if v, ok := m["ok"]; ok {
		c.Passed = asBool(v)
	} else if v, ok := m["success"]; ok {
		c.Passed = asBool(v)
	}
	return c
}

func decodeTest(m map[string]any) Test {
	reg := firstString(m, "regression", "result", "status", "outcome")
	reg = strings.ToLower(strings.TrimSpace(reg))
	reg = strings.ReplaceAll(reg, "-", "_")
	return Test{Name: asString(m["name"]), Regression: reg}
}

func decodeDiff(m map[string]any) Diff {
	return Diff{
		Files:          asInt(firstValue(m, "files", "files_changed")),
		Added:          asInt(firstValue(m, "added", "additions")),
		Removed:        asInt(firstValue(m, "removed", "deletions")),
		PatchPath:      firstString(m, "patch_path", "patch"),
		PatchTruncated: asBool(firstValue(m, "patch_truncated", "truncated")),
	}
}

func firstValue(m map[string]any, keys ...string) any {
	for _, k := range keys {
		if v, ok := m[k]; ok && v != nil {
			return v
		}
	}
	return nil
}

func firstString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if s := asString(m[k]); s != "" {
			return s
		}
	}
	return ""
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
	case string:
		if i, err := strconv.Atoi(strings.TrimSpace(n)); err == nil {
			return i
		}
	}
	return 0
}
