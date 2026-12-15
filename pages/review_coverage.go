package pages

import (
	"context"
	"fmt"
	"time"

	"example.com/garnish/app/adjudication"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// The Coverage pane asks whether the set spans the material it will be
// measured on: tallies by operator and by widget with the label split and
// oracle agreement. A set concentrated in one bucket measures that bucket,
// however well labelled it is — that is what these tables are for.

// loadCoverage fetches both tables for the current set.
func (r *Models) loadCoverage() {
	r.setStatus("loading coverage…")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		byOp, byWidget, total, err := adjudication.Coverage(ctx, r.cfg, r.set)
		r.post(func() {
			if err != nil {
				r.setStatus(reviewOpStatus("load coverage", "reopen this tab", err))
				return
			}
			r.renderCoverageTable("review-coverage-op", byOp, total)
			r.renderCoverageTable("review-coverage-widget", byWidget, total)
			r.setStatus("")
		})
	}()
}

// renderCoverageTable paints one axis table. Shares divide by the set
// total, not the table total, so the two tables agree with each other. A
// table shows once it holds its rows.
func (r *Models) renderCoverageTable(id string, buckets []adjudication.Bucket, total int) {
	tree, ok := core.FindByID(r, id).(*inputs.Tree)
	if !ok {
		return
	}
	root := &inputs.TreeNode{Label: "coverage", Expanded: true}
	for _, b := range buckets {
		// Texts[0] stays empty: column 0 reads Label, columns > 0 read
		// Texts[col]. Without the slot every value slides one column
		// left of its header.
		root.Children = append(root.Children, &inputs.TreeNode{
			Label: b.Name,
			Texts: append([]string{""}, coverageRowTexts(b, total)...),
		})
	}
	tree.SetRoot(root)
	tree.SetVisible(true)
}

// coverageRowTexts formats one bucket: rows, share of the set, the label
// split, oracle agreement. Zero-total reads as dashes, never NaN.
func coverageRowTexts(b adjudication.Bucket, total int) []string {
	share, agree := "—", "—"
	if total > 0 {
		share = fmt.Sprintf("%.1f%%", 100*float64(b.N)/float64(total))
	}
	if b.N > 0 {
		agree = fmt.Sprintf("%d%%", 100*b.Agree/b.N)
	}
	return []string{
		fmt.Sprintf("%d", b.N), share,
		fmt.Sprintf("%d", b.Real), fmt.Sprintf("%d", b.FP), agree,
	}
}
