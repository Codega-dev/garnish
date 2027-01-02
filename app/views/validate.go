package views

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"example.com/garnish/app/models"
	"example.com/garnish/app/models/datasetio"
)

// allowlistedSignals are the wire signals a page may name: those the renderer
// installs, and those only an application's own reader does (app/servedpage), on which
// the page renders here and its connection is skipped. Any other is a mistake in the
// page.
var allowlistedSignals = map[string]bool{
	"Clicked":    true,
	"RowClicked": true,
	"Activated":  true,

	"Changed":          true,
	"Submitted":        true,
	"SelectionChanged": true,
}

// ValidateDoc checks a served doc against everything the renderer needs,
// so a misconfigured kind is rejected with reasons instead of rendering
// silently wrong. It returns the rejection reasons, or nil when the doc
// renders.
func ValidateDoc(doc *Doc) []string {
	if doc == nil {
		return []string{"no doc"}
	}
	var out []string
	ids := map[string]bool{}
	collectIDs(doc.Root, ids, &out)
	// Every node id must exist exactly once — bindings and wires address
	// widgets by id, so a duplicate silently drives the wrong widget.
	for _, ds := range doc.Datasets {
		if strings.TrimSpace(ds.Target) == "" {
			out = append(out, "dataset with no target")
		} else if !ids[ds.Target] {
			out = append(out, fmt.Sprintf("dataset %q targets unknown widget %q", ds.Name, ds.Target))
		}
		if strings.TrimSpace(ds.Table) == "" {
			out = append(out, fmt.Sprintf("dataset %q names no table", ds.Name))
		}
		if len(ds.Columns) == 0 {
			out = append(out, fmt.Sprintf("dataset %q selects no columns", ds.Name))
		}
	}
	for _, rec := range doc.Records {
		if strings.TrimSpace(rec.Target) == "" {
			out = append(out, "record scope with no target")
			continue
		}
		if !ids[rec.Target] {
			out = append(out, fmt.Sprintf("record scope targets unknown widget %q", rec.Target))
			continue
		}
		if len(rec.Fields) == 0 {
			out = append(out, fmt.Sprintf("record scope %q binds no fields", rec.Target))
		}
		for _, f := range rec.Fields {
			if strings.TrimSpace(f.Target) == "" {
				out = append(out, fmt.Sprintf("record scope %q has a field with no target", rec.Target))
				continue
			}
			if f.Func != nil {
				if strings.TrimSpace(f.Column) != "" {
					out = append(out, fmt.Sprintf("record scope %q field %q has both a column and a value function", rec.Target, f.Target))
					continue
				}
				if err := datasetio.ValidateFuncCall("string", f.Func); err != nil {
					out = append(out, fmt.Sprintf("record scope %q field %q: %v", rec.Target, f.Target, err))
					continue
				}
			} else if strings.TrimSpace(f.Column) == "" {
				out = append(out, fmt.Sprintf("record scope %q has a field with no target or column", rec.Target))
				continue
			}
			if !ids[f.Target] {
				out = append(out, fmt.Sprintf("record scope %q binds unknown widget %q", rec.Target, f.Target))
				continue
			}
			if !isDescendant(doc.Root, rec.Target, f.Target) {
				out = append(out, fmt.Sprintf("field %q is not inside scope %q", f.Target, rec.Target))
			}
		}
	}
	scopes := map[string]bool{}
	for _, rec := range doc.Records {
		scopes[rec.Target] = true
	}
	for _, s := range doc.Series {
		out = append(out, validateSeries(s, ids, scopes)...)
	}
	for _, f := range doc.Funnels {
		out = append(out, validateFunnel(f, ids)...)
	}
	for _, w := range doc.Wires {
		if strings.TrimSpace(w.SenderID) == "" || strings.TrimSpace(w.Command) == "" {
			out = append(out, "wire with no sender or command")
			continue
		}
		if !ids[w.SenderID] {
			out = append(out, fmt.Sprintf("wire sender %q is unknown", w.SenderID))
			continue
		}
		if !allowlistedSignals[w.Signal] {
			out = append(out, fmt.Sprintf("wire signal %q is not installed by the renderer", w.Signal))
		}
	}
	return out
}

// ValidateSpec checks the kind/view/doc triple the host registers: a
// push-only doc (no fetching scopes) with a View set fetches nothing and
// shows whatever was pushed — usually stale — while a fetching doc with
// no View never fetches its typed row. Either is a misconfiguration worth
// rejecting at registration rather than debugging on screen.
func ValidateSpec(kind, view string, doc *Doc) []string {
	var out []string
	for _, reason := range ValidateDoc(doc) {
		out = append(out, reason)
	}
	fetching := false
	if doc != nil {
		for _, rec := range doc.Records {
			if strings.TrimSpace(rec.Table) != "" {
				fetching = true
			}
		}
	}
	if strings.TrimSpace(view) == "" && fetching {
		out = append(out, fmt.Sprintf("kind %q: doc fetches record scopes but no view is set, so the host never fetches", kind))
	}
	if strings.TrimSpace(view) != "" && doc != nil && !fetching {
		out = append(out, fmt.Sprintf("kind %q: view %q is set but no doc scope fetches, so selections push the anchor only", kind, view))
	}
	return out
}

func collectIDs(n models.NodeJSON, ids map[string]bool, out *[]string) {
	if strings.TrimSpace(n.ID) == "" {
		*out = append(*out, fmt.Sprintf("widget of type %q has no id", n.Type))
	} else if ids[n.ID] {
		*out = append(*out, fmt.Sprintf("duplicate widget id %q", n.ID))
	} else {
		ids[n.ID] = true
	}
	for _, ch := range n.Children {
		collectIDs(ch, ids, out)
	}
}

// isDescendant reports whether target lives in scope's subtree (or is the
// scope itself) — the record-binding invariant that keeps a scope's Apply
// inside its own container.
func isDescendant(root models.NodeJSON, scope, target string) bool {
	sub, ok := findNode(root, scope)
	if !ok {
		return false
	}
	_, ok = findNode(sub, target)
	return ok
}

func findNode(n models.NodeJSON, id string) (models.NodeJSON, bool) {
	if n.ID == id {
		return n, true
	}
	for _, ch := range n.Children {
		if found, ok := findNode(ch, id); ok {
			return found, true
		}
	}
	return models.NodeJSON{}, false
}

// seriesAggregates are the aggregate names the renderer maps onto data
// aggregate kinds. Anything else fails closed at registration rather than
// drawing an unaggregated bucket as an average.
var seriesAggregates = map[string]bool{
	"": true, "avg": true, "sum": true, "min": true, "max": true,
	"first": true, "last": true, "count": true,
}

// validateSeries checks one chart binding: known target, a scope that
// exists when row knobs are read, one filter value source at most, one
// goal source at most, and a known aggregate.
func validateSeries(s DocSeries, ids, scopes map[string]bool) []string {
	var out []string
	name := strings.TrimSpace(s.Target)
	if name == "" {
		name = "(no target)"
	}
	if strings.TrimSpace(s.Target) == "" {
		out = append(out, "series with no target")
	} else if !ids[s.Target] {
		out = append(out, fmt.Sprintf("series %q targets unknown widget %q", name, s.Target))
	}
	if strings.TrimSpace(s.QueryField) == "" {
		out = append(out, fmt.Sprintf("series %q names no series field", name))
	}
	if s.Scope == "" {
		for _, col := range []string{s.FilterFrom, s.GoalFrom, s.TitleFrom, s.SpanFrom} {
			if strings.TrimSpace(col) != "" {
				out = append(out, fmt.Sprintf("series %q reads row column %q with no scope", name, col))
			}
		}
	} else if !scopes[s.Scope] {
		out = append(out, fmt.Sprintf("series %q names no record scope %q", name, s.Scope))
	}
	if strings.TrimSpace(s.FilterColumn) == "" {
		if strings.TrimSpace(s.FilterValue) != "" || strings.TrimSpace(s.FilterFrom) != "" {
			out = append(out, fmt.Sprintf("series %q filters by value with no filter column", name))
		}
	} else if strings.TrimSpace(s.FilterValue) != "" && strings.TrimSpace(s.FilterFrom) != "" {
		out = append(out, fmt.Sprintf("series %q has both a const filter and a row filter", name))
	}
	if strings.TrimSpace(s.FilterExpr) != "" {
		if strings.TrimSpace(s.FilterColumn) != "" || strings.TrimSpace(s.FilterValue) != "" || strings.TrimSpace(s.FilterFrom) != "" {
			out = append(out, fmt.Sprintf("series %q has both a filter expression and a slice filter", name))
		} else if _, err := models.DecodeSeriesFilter(s.FilterExpr); err != nil {
			out = append(out, fmt.Sprintf("series %q filters %q, want a predicate", name, s.FilterExpr))
		} else {
			for _, r := range models.SeriesWidgetRefs(s.FilterExpr) {
				if !ids[r.Widget] {
					out = append(out, fmt.Sprintf("series %q filters from unknown widget %q", name, r.Widget))
				}
			}
			// Const-only expressions must lower; driven ones resolve their
			// values at render time, so only their widget refs check here.
			if len(models.SeriesWidgetRefs(s.FilterExpr)) == 0 && models.SeriesFilterMap(s.FilterExpr) == nil {
				out = append(out, fmt.Sprintf("series %q filters nothing expressible", name))
			}
		}
	}
	if !seriesAggregates[strings.ToLower(strings.TrimSpace(s.Aggregate))] {
		out = append(out, fmt.Sprintf("series %q aggregates %q, want avg|sum|min|max|first|last|count", name, s.Aggregate))
	}
	if s.SpanDays < 0 {
		out = append(out, fmt.Sprintf("series %q spans %d days", name, s.SpanDays))
	}
	if s.Span != "" && !validDurationExpr(s.Span) {
		out = append(out, fmt.Sprintf("series %q spans %q, want a duration like 7d or 6h", name, s.Span))
	}
	if s.BucketHours < 0 {
		out = append(out, fmt.Sprintf("series %q buckets %d hours", name, s.BucketHours))
	}
	if s.Bucket != "" && !validDurationExpr(s.Bucket) {
		out = append(out, fmt.Sprintf("series %q buckets %q, want a duration like 24h or 5m", name, s.Bucket))
	}
	if s.GoalValue != nil && strings.TrimSpace(s.GoalFrom) != "" {
		out = append(out, fmt.Sprintf("series %q has both a const goal and a row goal", name))
	}
	if strings.TrimSpace(s.Title) != "" && strings.TrimSpace(s.TitleFrom) != "" {
		out = append(out, fmt.Sprintf("series %q has both a const title and a row title", name))
	}
	return out
}

// validateFunnel checks one funnel binding: a known chart target and a
// sane window. The population (kind, states) is the server's to reject;
// an empty kind means all kinds by design.
func validateFunnel(f DocFunnel, ids map[string]bool) []string {
	var out []string
	name := strings.TrimSpace(f.Target)
	if name == "" {
		name = "(no target)"
	}
	if strings.TrimSpace(f.Target) == "" {
		out = append(out, "funnel with no target")
	} else if !ids[f.Target] {
		out = append(out, fmt.Sprintf("funnel %q targets unknown widget %q", name, f.Target))
	}
	var from, to time.Time
	if f.From != "" {
		t, err := time.Parse(time.RFC3339, f.From)
		if err != nil {
			out = append(out, fmt.Sprintf("funnel %q from %q is not RFC3339", name, f.From))
		} else {
			from = t
		}
	}
	if f.To != "" {
		t, err := time.Parse(time.RFC3339, f.To)
		if err != nil {
			out = append(out, fmt.Sprintf("funnel %q to %q is not RFC3339", name, f.To))
		} else {
			to = t
		}
	}
	if !from.IsZero() && !to.IsZero() && !from.Before(to) {
		out = append(out, fmt.Sprintf("funnel %q window is backwards", name))
	}
	return out
}

// DocIssue formats reasons for logs and tests.
func DocIssue(reasons []string) string {
	sorted := append([]string(nil), reasons...)
	sort.Strings(sorted)
	return strings.Join(sorted, "; ")
}
