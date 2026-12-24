package fixevidence

import (
	"encoding/json"
	"testing"
)

func decodeJSON(t *testing.T, raw string) (Record, bool) {
	t.Helper()
	var data map[string]any
	if err := json.Unmarshal([]byte(raw), &data); err != nil {
		t.Fatalf("decode fixture: %v", err)
	}
	return Decode(data)
}

func TestDecode_FullRecord(t *testing.T) {
	rec, ok := decodeJSON(t, `{
		"evidence": {
			"version": 1,
			"repo": "glimmer",
			"before_ref": "1a2b3c4d",
			"after_ref": "5d6e7f8a",
			"at": "2026-12-22T09:14:00Z",
			"shots": [
				{"scene":"badge-small","status":"changed","changed":212,"total":43200,"size_changed":true,"note":"narrow","before_path":"b.png","after_path":"a.png","changed_path":"c.png"},
				{"scene":"textinput-outlined","status":"unchanged","after_path":"u.png"}
			],
			"shots_omitted": 3,
			"checks": [{"name":"judge","passed":true,"detail":"Epic 1140 was accepted"}],
			"tests": [{"name":"TestBadge","regression":"fail"}],
			"diff": {"files":1,"added":6,"removed":2,"patch_path":"fix.patch","patch_truncated":true},
			"note": "looked good"
		}
	}`)
	if !ok {
		t.Fatal("Decode refused a full version-1 record")
	}
	if rec.Version != 1 || rec.Repo != "glimmer" || rec.BeforeRef != "1a2b3c4d" || rec.AfterRef != "5d6e7f8a" ||
		rec.At != "2026-12-22T09:14:00Z" || rec.ShotsOmitted != 3 || rec.Note != "looked good" {
		t.Errorf("record header = %+v", rec)
	}
	if len(rec.Shots) != 2 {
		t.Fatalf("shots = %d, want 2", len(rec.Shots))
	}
	s := rec.Shots[0]
	if s.Scene != "badge-small" || s.Status != "changed" || s.Changed != 212 || s.Total != 43200 ||
		!s.SizeChanged || s.Note != "narrow" || s.BeforePath != "b.png" || s.AfterPath != "a.png" || s.ChangedPath != "c.png" {
		t.Errorf("first shot = %+v", s)
	}
	if rec.Shots[1].Scene != "textinput-outlined" || rec.Shots[1].Status != "unchanged" || rec.Shots[1].AfterPath != "u.png" {
		t.Errorf("second shot = %+v", rec.Shots[1])
	}
	if len(rec.Checks) != 1 || rec.Checks[0].Name != "judge" || !rec.Checks[0].Passed || rec.Checks[0].Detail != "Epic 1140 was accepted" {
		t.Errorf("checks = %+v", rec.Checks)
	}
	if len(rec.Tests) != 1 || rec.Tests[0].Name != "TestBadge" || rec.Tests[0].Regression != "fail" {
		t.Errorf("tests = %+v", rec.Tests)
	}
	if rec.Diff.Files != 1 || rec.Diff.Added != 6 || rec.Diff.Removed != 2 || rec.Diff.PatchPath != "fix.patch" || !rec.Diff.PatchTruncated {
		t.Errorf("diff = %+v", rec.Diff)
	}
}

func TestDecode_ToleratesMissingAndMistypedKeys(t *testing.T) {
	rec, ok := decodeJSON(t, `{
		"evidence": {
			"version": 1,
			"repo": 7,
			"before_ref": false,
			"shots": "nope",
			"shots_omitted": "three",
			"checks": [{"name":5,"passed":"yes","detail":[]}],
			"tests": [{"name":false,"regression":9}],
			"diff": "missing",
			"note": {"nested":true}
		}
	}`)
	if !ok {
		t.Fatal("Decode refused a version-1 object with mistyped other keys")
	}
	if rec.Repo != "" || rec.BeforeRef != "" || rec.AfterRef != "" || rec.At != "" || rec.Shots != nil ||
		rec.ShotsOmitted != 0 || rec.Note != "" || rec.Diff != (Diff{}) {
		t.Errorf("mistyped fields did not stay empty: %+v", rec)
	}
	if len(rec.Checks) != 1 || rec.Checks[0] != (Check{}) {
		t.Errorf("mistyped check = %+v, want empty", rec.Checks)
	}
	if len(rec.Tests) != 1 || rec.Tests[0].Name != "" || rec.Tests[0].Regression != "" {
		t.Errorf("mistyped test = %+v, want empty", rec.Tests)
	}
	empty, ok := decodeJSON(t, `{"evidence":{"version":1}}`)
	if !ok || empty.Version != 1 || len(empty.Shots) != 0 || empty.Diff != (Diff{}) {
		t.Errorf("minimal record = %+v, %v", empty, ok)
	}
}

func TestDecode_RefusesOtherVersions(t *testing.T) {
	cases := map[string]string{
		"no evidence":     `{}`,
		"evidence null":   `{"evidence":null}`,
		"evidence string": `{"evidence":"{}"}`,
		"evidence array":  `{"evidence":[]}`,
		"missing version": `{"evidence":{"repo":"x"}}`,
		"version zero":    `{"evidence":{"version":0}}`,
		"version two":     `{"evidence":{"version":2}}`,
		"version string":  `{"evidence":{"version":"1"}}`,
		"version bool":    `{"evidence":{"version":true}}`,
	}
	for name, raw := range cases {
		if _, ok := decodeJSON(t, raw); ok {
			t.Errorf("%s: Decode accepted, want refusal", name)
		}
	}
	if _, ok := Decode(nil); ok {
		t.Error("Decode(nil) accepted")
	}
}
