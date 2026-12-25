//go:build shots

package pages

import (
	"fmt"
	"os"

	"example.com/garnish/app/fixevidence"
	"example.com/garnish/app/server/gqlsource"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// fixEvidenceShotTransitions is the shot's fixed human-transition source: a
// fix_proposed bug offers both Approve fix and Request changes.
type fixEvidenceShotTransitions struct{}

func (fixEvidenceShotTransitions) Targets(stateID string) []gqlsource.TransitionTarget {
	if stateID != "st-fix-proposed" {
		return nil
	}
	return []gqlsource.TransitionTarget{
		{StateID: "st-fix-approved", StateName: "fix_approved", Verb: "Approve fix"},
		{StateID: "st-changes-requested", StateName: "changes_requested", Verb: "Request changes"},
	}
}

var fixEvidenceShotPictures = map[string]string{
	"omni://fix-evidence/before.png":  "app/pagetemplates/shots/list-form.png",
	"omni://fix-evidence/after.png":   "app/pagetemplates/shots/record-form.png",
	"omni://fix-evidence/changed.png": "app/pagetemplates/shots/data-table.png",
}

// FixEvidenceShot builds the committed FixEvidence shot from a fixed record:
// one changed shot with three small pictures, one unchanged shot, two checks,
// two added tests (one failed before, one passes without the fix), a diff
// summary and fix_proposed's two decision buttons. The pictures are read from
// local test files here in the shot fixture; the block itself only knows
// omni:// paths.
func FixEvidenceShot() core.Widget {
	block := NewFixEvidence("fix-evidence")
	block.SetStretch(1, 0)
	block.transitions = fixEvidenceShotTransitions{}
	block.SetRecord(fixevidence.Record{
		Version:   1,
		Repo:      "glimmer",
		BeforeRef: "1a2b3c4d5e6f7a8b9c0d1e2f3a4b5c6d7e8f9a0b",
		AfterRef:  "5d6e7f8a9b0c1d2e3f4a5b6c7d8e9f0a1b2c3d4e",
		At:        "2026-12-22T09:14:00Z",
		Shots: []fixevidence.Shot{
			{
				Name:        "docs/shots/badge-small.png",
				Scene:       "badge-small",
				Status:      "changed",
				Changed:     212,
				Total:       43200,
				BeforePath:  "fix-evidence/before.png",
				AfterPath:   "fix-evidence/after.png",
				ChangedPath: "fix-evidence/changed.png",
			},
			{
				Name:      "docs/shots/textinput-outlined.png",
				Scene:     "textinput-outlined",
				Status:    "unchanged",
				AfterPath: "fix-evidence/after.png",
			},
		},
		ShotsOmitted: 3,
		Checks: []fixevidence.Check{
			{Name: "judge", Passed: true, Detail: "Epic 1140 was accepted"},
			{Name: "gates", Passed: true, Detail: "build, vet and tests passed when the Epic was integrated"},
		},
		Tests: []fixevidence.Test{
			{Name: "inputs:TestBadgeLabelFitsSmall", Regression: "fail"},
			{Name: "inputs:TestBadgeTooltip", Regression: "pass"},
		},
		Diff: fixevidence.Diff{Files: 1, Added: 6, Removed: 2, PatchPath: "fix-evidence/fix.patch"},
	}, "bug-1141", "fix_proposed", "st-fix-proposed")

	loader := func(path string, done func([]byte, error)) {
		rel, ok := fixEvidenceShotPictures[path]
		if !ok {
			done(nil, fmt.Errorf("no local fixture for %s", path))
			return
		}
		data, err := readShotLocal(rel)
		done(data, err)
	}
	walkShotWidgets(block, func(w core.Widget) {
		if img, ok := w.(*inputs.Image); ok {
			img.SetLoader(loader, nil)
		}
		if acc, ok := w.(*inputs.Accordion); ok && acc.ID() == "fix-evidence-diff" {
			acc.SetExpanded(false)
			for i := 0; i < 128; i++ {
				acc.Update()
			}
		}
	})
	return block
}

func readShotLocal(rel string) ([]byte, error) {
	var lastErr error
	for _, prefix := range []string{"", "../", "../../", "../../../"} {
		data, err := os.ReadFile(prefix + rel)
		if err == nil {
			return data, nil
		}
		lastErr = err
	}
	return nil, lastErr
}

func walkShotWidgets(w core.Widget, fn func(core.Widget)) {
	if w == nil {
		return
	}
	fn(w)
	for _, c := range w.Children() {
		walkShotWidgets(c, fn)
	}
}
