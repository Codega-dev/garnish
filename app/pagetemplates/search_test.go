package pagetemplates

import "testing"

// TestSearchFindsTheObviousTemplate checks that the descriptions people
// actually type reach the template they mean. These are the phrasings the
// picker's search box and a layer-1 page brief both produce.
func TestSearchFindsTheObviousTemplate(t *testing.T) {
	cases := map[string]string{
		"a table of records with a detail pane":    "list-detail",
		"browse orders and see the selected one":   "list-detail",
		"master detail split view":                 "list-detail",
		"a form to edit a customer":                "record-form",
		"create a new record with inputs and save": "record-form",
		"an overview with summary cards on top":    "dashboard",
		"dashboard with metrics":                   "dashboard",
	}
	for desc, want := range cases {
		hits := Search(desc, 3)
		if len(hits) == 0 {
			t.Errorf("%q matched nothing", desc)
			continue
		}
		if hits[0].Template.ID != want {
			var got []string
			for _, h := range hits {
				got = append(got, h.Template.ID)
			}
			t.Errorf("%q ranked %v, want %q first", desc, got, want)
		}
	}
}

func TestSearchEmptyAndNoMatch(t *testing.T) {
	if hits := Search("", 5); hits != nil {
		t.Errorf("empty query returned %d hits, want none", len(hits))
	}
	// Stop words alone carry no signal, so they must not rank anything.
	if hits := Search("the a page for", 5); len(hits) != 0 {
		t.Errorf("stop words alone returned %d hits, want none", len(hits))
	}
	if hits := Search("xylophone quarry bandersnatch", 5); len(hits) != 0 {
		t.Errorf("nonsense query returned %d hits, want none", len(hits))
	}
}

func TestSearchRespectsK(t *testing.T) {
	// "table" appears in more than one template's text.
	if hits := Search("table records", 1); len(hits) != 1 {
		t.Errorf("k=1 returned %d hits", len(hits))
	}
}
