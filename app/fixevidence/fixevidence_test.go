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
			"source": "epic",
			"repo": "glimmer",
			"before_ref": "1a2b3c4d5e6f7a8b9c0d1e2f3a4b5c6d7e8f9a0b",
			"after_ref": "5d6e7f8a9b0c1d2e3f4a5b6c7d8e9f0a1b2c3d4e",
			"at": "2026-12-22T13:00:00Z",
			"shots": [
				{"name":"docs/shots/badge-small.png","scene":"badge-small","status":"changed","named":true,"before":"mci/fix-evidence/1141/01-before.png","after":"mci/fix-evidence/1141/01-after.png","diff":"mci/fix-evidence/1141/01-diff.png","changed_pixels":212,"total_pixels":43200,"size_changed":false,"note":""},
				{"name":"docs/shots/textinput-outlined.png","status":"unchanged","after":"mci/fix-evidence/1141/02-after.png"}
			],
			"shots_omitted": 3,
			"checks": [{"name":"judge","ok":true,"detail":"Epic 1140 was accepted"}],
			"tests_added": ["inputs:TestBadgeLabelFitsSmall"],
			"regression": [{"test":"inputs:TestBadgeLabelFitsSmall","before":"fail","after":"pass","detail":""}],
			"diff": {"files":1,"added":6,"removed":2,"patch_path":"mci/fix-evidence/1141/fix.patch","patch_truncated":false},
			"note": ""
		}
	}`)
	if !ok {
		t.Fatal("Decode refused a full version-1 record")
	}
	if rec.Version != 1 || rec.Source != "epic" || rec.Repo != "glimmer" ||
		rec.BeforeRef != "1a2b3c4d5e6f7a8b9c0d1e2f3a4b5c6d7e8f9a0b" ||
		rec.AfterRef != "5d6e7f8a9b0c1d2e3f4a5b6c7d8e9f0a1b2c3d4e" ||
		rec.At != "2026-12-22T13:00:00Z" || rec.ShotsOmitted != 3 || rec.Note != "" {
		t.Errorf("record header = %+v", rec)
	}
	if len(rec.Shots) != 2 {
		t.Fatalf("shots = %d, want 2", len(rec.Shots))
	}
	s := rec.Shots[0]
	if s.Name != "docs/shots/badge-small.png" || s.Scene != "badge-small" || s.Status != "changed" ||
		s.Changed != 212 || s.Total != 43200 || s.SizeChanged || s.Note != "" ||
		s.BeforePath != "mci/fix-evidence/1141/01-before.png" || s.AfterPath != "mci/fix-evidence/1141/01-after.png" ||
		s.ChangedPath != "mci/fix-evidence/1141/01-diff.png" {
		t.Errorf("first shot = %+v", s)
	}
	if u := rec.Shots[1]; u.Name != "docs/shots/textinput-outlined.png" || u.Scene != "" || u.Status != "unchanged" ||
		u.BeforePath != "" || u.ChangedPath != "" || u.AfterPath != "mci/fix-evidence/1141/02-after.png" {
		t.Errorf("second shot = %+v", u)
	}
	if len(rec.Checks) != 1 || rec.Checks[0].Name != "judge" || !rec.Checks[0].Passed || rec.Checks[0].Detail != "Epic 1140 was accepted" {
		t.Errorf("checks = %+v", rec.Checks)
	}
	if len(rec.Tests) != 1 || rec.Tests[0].Name != "inputs:TestBadgeLabelFitsSmall" ||
		rec.Tests[0].Regression != "fail" || rec.Tests[0].After != "pass" {
		t.Errorf("tests = %+v", rec.Tests)
	}
	if rec.Diff.Files != 1 || rec.Diff.Added != 6 || rec.Diff.Removed != 2 ||
		rec.Diff.PatchPath != "mci/fix-evidence/1141/fix.patch" || rec.Diff.PatchTruncated {
		t.Errorf("diff = %+v", rec.Diff)
	}
}

func TestDecode_RegressionWithoutTestsAdded(t *testing.T) {
	rec, ok := decodeJSON(t, `{
		"evidence": {
			"version": 1,
			"tests_added": ["inputs:TestNoRegression"],
			"regression": [
				{"test":"inputs:TestOnlyRegression","before":"no_build","after":"pass","detail":"was broken"},
				{"test":"inputs:TestNoRegression","before":"pass","after":"pass","detail":""}
			]
		}
	}`)
	if !ok {
		t.Fatal("Decode refused a version-1 record")
	}
	if len(rec.Tests) != 2 {
		t.Fatalf("tests = %+v, want 2", rec.Tests)
	}
	if rec.Tests[0].Name != "inputs:TestNoRegression" || rec.Tests[0].Regression != "pass" || rec.Tests[0].After != "pass" {
		t.Errorf("first test = %+v", rec.Tests[0])
	}
	if rec.Tests[1].Name != "inputs:TestOnlyRegression" || rec.Tests[1].Regression != "no_build" ||
		rec.Tests[1].After != "pass" || rec.Tests[1].Detail != "was broken" {
		t.Errorf("second test = %+v", rec.Tests[1])
	}

	rec, ok = decodeJSON(t, `{
		"evidence": {
			"version": 1,
			"tests_added": ["inputs:TestNoEntry"],
			"regression": [{"test":"inputs:TestOther","before":"fail","after":"pass","detail":""}]
		}
	}`)
	if !ok {
		t.Fatal("Decode refused a version-1 record")
	}
	if len(rec.Tests) != 2 || rec.Tests[0].Name != "inputs:TestNoEntry" || rec.Tests[0].Regression != "" || rec.Tests[0].After != "" {
		t.Fatalf("tests = %+v, want the tests_added name with empty Regression first", rec.Tests)
	}
	if rec.Tests[1].Name != "inputs:TestOther" || rec.Tests[1].Regression != "fail" {
		t.Errorf("appended regression test = %+v", rec.Tests[1])
	}
}

func TestDecode_ToleratesMissingAndMistypedKeys(t *testing.T) {
	rec, ok := decodeJSON(t, `{
		"evidence": {
			"version": 1,
			"repo": 7,
			"before_ref": false,
			"shots": [
				{"name":5,"scene":"s","status":"changed","changed_pixels":"many","total_pixels":true,"before":9},
				"not-an-object",
				{"name":"x.png","status":"changed","changed_pixels":3,"total_pixels":10,"after":"a.png"}
			],
			"shots_omitted": "three",
			"checks": [{"name":5,"ok":"yes","detail":[]}],
			"tests_added": "nope",
			"regression": [{"test":false,"before":9,"after":[],"detail":{}}, "not-an-object"],
			"diff": "missing",
			"note": {"nested":true}
		}
	}`)
	if !ok {
		t.Fatal("Decode refused a version-1 object with mistyped other keys")
	}
	if rec.Repo != "" || rec.BeforeRef != "" || rec.AfterRef != "" || rec.At != "" ||
		rec.ShotsOmitted != 0 || rec.Note != "" || rec.Diff != (Diff{}) {
		t.Errorf("mistyped fields did not stay empty: %+v", rec)
	}
	if len(rec.Shots) != 2 {
		t.Fatalf("shots = %+v, want 2 object shots", rec.Shots)
	}
	if s := rec.Shots[0]; s.Name != "" || s.Scene != "s" || s.Changed != 0 || s.Total != 0 || s.BeforePath != "" {
		t.Errorf("mistyped shot = %+v, want mistyped keys empty", s)
	}
	if s := rec.Shots[1]; s.Name != "x.png" || s.Changed != 3 || s.Total != 10 || s.AfterPath != "a.png" {
		t.Errorf("second shot = %+v", s)
	}
	if len(rec.Checks) != 1 || rec.Checks[0] != (Check{}) {
		t.Errorf("mistyped check = %+v, want empty", rec.Checks)
	}
	if len(rec.Tests) != 1 || rec.Tests[0].Name != "" || rec.Tests[0].Regression != "" || rec.Tests[0].After != "" {
		t.Errorf("mistyped test = %+v, want one empty test", rec.Tests)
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
