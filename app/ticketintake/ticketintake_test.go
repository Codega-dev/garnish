package ticketintake

import (
	"strings"
	"testing"
)

func TestValidateRequiresTitle(t *testing.T) {
	if err := (Spec{Description: "d"}).Validate(); err == nil {
		t.Fatal("title-less spec must fail")
	}
	if err := (Spec{Title: "t"}).Validate(); err != nil {
		t.Fatalf("title-only spec files (description backfilled later): %v", err)
	}
}

func TestBuildDataCarriesEvidence(t *testing.T) {
	s := Spec{
		Title: "b", Description: "d",
		Rule: "clipping", Caption: "fix it", BaseRef: "abc123",
		Page: "pages/review.glimmer.go", Shots: []string{"a", "b"},
		Scope: "page", Skill: "build",
	}
	data := s.BuildData()
	for _, k := range []string{"rule", "caption", "base_ref", "page", "path", "shots", "scope", "skill"} {
		if _, ok := data[k]; !ok {
			t.Errorf("data missing %q: %v", k, data)
		}
	}
}

func TestWarnFlagsBareTicket(t *testing.T) {
	w := (Spec{Title: "t"}).Warn()
	if len(w) == 0 {
		t.Fatal("bare spec should warn")
	}
	joined := strings.Join(w, ";")
	if !strings.Contains(joined, "base_ref") {
		t.Errorf("warn should name base_ref: %q", joined)
	}
}

func TestStampBaseRefKeepsExplicit(t *testing.T) {
	s := Spec{BaseRef: "pinned"}
	s.StampBaseRef(".")
	if s.BaseRef != "pinned" {
		t.Errorf("explicit ref overwritten: %q", s.BaseRef)
	}
}
