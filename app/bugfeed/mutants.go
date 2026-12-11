package bugfeed

import (
	"context"
	"fmt"
)

// Mutant is one review-preview mutation ticket: the spec mci filed, not a
// defect report. The designer stages it (never lands it) and rebuilds to
// preview the defect live.
type Mutant struct {
	ID         string
	Title      string
	State      string
	Component  string
	Repo       string
	Path       string
	Operator   string
	Old        string
	New        string
	BaseHash   string
	BaseRef    string
	MutantSrc  string
	MutantFile string
	MutantType string
	Shots      []string
}

// Mutants returns the mutant tickets awaiting preview: data.mutant rows in
// a previewable state (detected, or confirmed after triage). Offline reads
// as empty — preview needs the ticket store the same way decisions do.
func Mutants(ctx context.Context, f Feed) ([]Mutant, error) {
	if f.C == nil {
		return nil, nil
	}
	states, err := f.stateNames(ctx)
	if err != nil {
		return nil, err
	}
	var resp struct {
		Bugs []struct {
			ID        string         `json:"id"`
			Title     string         `json:"title"`
			StateID   string         `json:"stateId"`
			Component string         `json:"component"`
			Repo      string         `json:"repo"`
			FilePath  string         `json:"filePath"`
			Data      map[string]any `json:"data"`
		} `json:"bugs"`
	}
	const q = `query { bugs(limit: 1000) { id title stateId component repo filePath data } }`
	if err := do(ctx, f.C, q, nil, &resp); err != nil {
		return nil, fmt.Errorf("reading mutant bugs: %w", err)
	}
	var out []Mutant
	for _, b := range resp.Bugs {
		state := states[b.StateID]
		if state != StateDetected && state != StateConfirmed {
			continue
		}
		if is, _ := b.Data["mutant"].(bool); !is {
			continue
		}
		out = append(out, Mutant{
			ID:         b.ID,
			Title:      b.Title,
			State:      state,
			Component:  orData(b.Component, b.Data, "component"),
			Repo:       orData(b.Repo, b.Data, "repo"),
			Path:       orData(b.FilePath, b.Data, "path"),
			Operator:   str(b.Data, "operator"),
			Old:        str(b.Data, "old"),
			New:        str(b.Data, "new"),
			BaseHash:   str(b.Data, "baseHash"),
			BaseRef:    str(b.Data, "base_ref"),
			MutantSrc:  str(b.Data, "mutant_src"),
			MutantFile: str(b.Data, "mutant_file"),
			MutantType: str(b.Data, "mutant_type"),
			Shots:      strSlice(b.Data, "shots"),
		})
	}
	return out, nil
}

func strSlice(data map[string]any, key string) []string {
	raw, ok := data[key].([]any)
	if !ok {
		return nil
	}
	var out []string
	for _, v := range raw {
		if s, ok := v.(string); ok {
			out = append(out, s)
		}
	}
	return out
}
