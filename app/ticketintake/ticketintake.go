// Package ticketintake is the single factory for filing tickets with their
// before/after evidence keys.
//
// Before/after contract: a ticket's "before" is pinned by BaseRef (the commit
// the finding was seen at, stamped at file time) plus the evidence pointers
// (Path/Line, Page, Widget, Shots) and the producer's remedy (Caption).
// bugs_shot.stagePagePair renders "Before — as filed (base_ref)" against
// "After — your working tree" from exactly these keys; without them the pair
// silently collapses to a single view. Every ticket maker builds a Spec here
// and validates it, so no path can file an evidence-free ticket by accident.
package ticketintake

import (
	"fmt"
	"os/exec"
	"strings"
)

// Spec is one file-ticket request, bug or task. Title and Description are
// always required. Evidence keys are optional per kind but validated: a
// page finding should name its Path, a widget finding its Shots or Widget,
// and every filed ticket should carry the remedy (Caption) and the BaseRef
// that pins its before.
type Spec struct {
	Kind string // "bug" | "task" | "ux" — informational, not sent

	Title       string
	Description string
	Component   string // canonical widget path, or "" when unknown
	Repo        string // glimmer | garnish, or "" when unknown
	FilePath    string // repo-relative slash path, or "" when not one file
	Line        int    // 1-based source line, 0 when unknown

	// Evidence (before/after) keys — the data side-channel.
	Rule          string
	Message       string
	Caption       string // what should CHANGE (the remedy)
	AssessmentWhy string // verdict when no fix is proposed
	Shots         []string
	Widget        string // scene-registered widget state
	Page          string // .glimmer.go file to stage live
	BaseRef       string // commit the finding was seen at; stamped at file time

	// Task routing (task/ux kinds).
	Scope string
	Skill string
}

// headRef resolves HEAD for dir (or "" when git is unavailable). Callers use
// it to stamp BaseRef at file time — before HEAD moves past the buggy bytes.
func headRef(dir string) string {
	if strings.TrimSpace(dir) == "" {
		return ""
	}
	out, err := exec.Command("git", "-C", dir, "rev-parse", "HEAD").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// StampBaseRef fills BaseRef from git when empty, resolving dir (usually the
// repo checkout root). Never overwrites an explicit producer ref.
func (s *Spec) StampBaseRef(dir string) {
	if strings.TrimSpace(s.BaseRef) != "" {
		return
	}
	s.BaseRef = headRef(dir)
}

// Validate rejects specs that cannot render: a missing title. Description is
// optional at file time (the voice recording ticket exists before any words
// are spoken; the open transition backfills it) but Warn() flags it — a
// description-less open ticket stages poorly.
func (s Spec) Validate() error {
	if strings.TrimSpace(s.Title) == "" {
		return fmt.Errorf("ticketintake: title is required")
	}
	return nil
}

// Path returns the evidence file path: FilePath preferred, Page fallback.
func (s Spec) Path() string {
	if strings.TrimSpace(s.FilePath) != "" {
		return s.FilePath
	}
	return strings.TrimSpace(s.Page)
}

// Warn returns non-fatal evidence gaps the caller should surface (missing
// description/caption/base_ref). Empty when the spec fully pins before/after.
func (s Spec) Warn() []string {
	var out []string
	if strings.TrimSpace(s.Description) == "" {
		out = append(out, "no description — the ticket stages the facts face until it is backfilled")
	}
	if strings.TrimSpace(s.Caption) == "" && strings.TrimSpace(s.AssessmentWhy) == "" {
		out = append(out, "no remedy (caption/assessment_why) — the picture will lack what should change")
	}
	if strings.TrimSpace(s.BaseRef) == "" {
		out = append(out, "no base_ref — before/after collapses once the fix commits")
	}
	return out
}

// BuildData renders the evidence side-channel map for the data column.
func (s Spec) BuildData() map[string]any {
	data := map[string]any{}
	set := func(k, v string) {
		if strings.TrimSpace(v) != "" {
			data[k] = v
		}
	}
	set("rule", s.Rule)
	set("message", s.Message)
	set("caption", s.Caption)
	set("assessment_why", s.AssessmentWhy)
	set("widget", s.Widget)
	set("page", s.Page)
	set("base_ref", s.BaseRef)
	set("scope", s.Scope)
	set("skill", s.Skill)
	if p := s.Path(); p != "" && s.FilePath != "" {
		data["path"] = p
	} else if p := s.Path(); p != "" {
		data["path"] = p
	}
	if s.Line > 0 {
		data["line"] = s.Line
	}
	if len(s.Shots) > 0 {
		shots := make([]any, 0, len(s.Shots))
		for _, sh := range s.Shots {
			if strings.TrimSpace(sh) != "" {
				shots = append(shots, sh)
			}
		}
		if len(shots) > 0 {
			data["shots"] = shots
		}
	}
	return data
}
