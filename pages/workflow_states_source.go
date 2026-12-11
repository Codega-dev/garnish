package pages

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
)

// WorkflowStatesSource adapts []WorkflowState to the data.PagedSource
// shape a source-bound rail consumes: one row per state, Key carrying the
// state id (the step/tab key) and Label the title-cased display name (the
// step/tab label), in rail order. It is the runtime object behind the
// two-level binding rule — the workflow decides how many steps, each step
// decides what it shows: a Stepper or TabView bound here converges
// membership on states while content pages keep binding their own
// records independently.
//
// It is synchronous and in-memory (Page invokes done before returning),
// so a bound rail populates during layout with no Poller pump. SetStates
// replaces the list and publishes ChangeReload; per-state edits re-resolve
// through it the same way. A non-root parent page is empty (states are
// flat). States with an empty id are skipped — keys are identity, and an
// empty key never matches.
//
// **invariant:** every row's Key equals its state's id, so a keyed rail
// tracks a state across label edits and reorderings.

// NewWorkflowStatesSource builds a source over states (copied, so later
// edits to the caller's slice don't leak in).
func NewWorkflowStatesSource(states []WorkflowState) *WorkflowStatesSource {
	return &WorkflowStatesSource{states: append([]WorkflowState(nil), states...)}
}

// WorkflowStatesSource is a data.PagedSource[data.Row] over workflow states.
type WorkflowStatesSource struct {
	states  []WorkflowState
	changes core.Publisher[data.Change[data.Row]]
}

// SetStates replaces the state list and publishes ChangeReload, so bound
// rails re-page from scratch (a workflow edit lands as a rail reshape).
func (s *WorkflowStatesSource) SetStates(states []WorkflowState) {
	s.states = append([]WorkflowState(nil), states...)
	s.changes.Publish(data.Change[data.Row]{Kind: data.ChangeReload})
}

// Changes implements data.Source[data.Row].
func (s *WorkflowStatesSource) Changes() *core.Publisher[data.Change[data.Row]] {
	return &s.changes
}

// Page implements data.PagedSource[data.Row]: a synchronous window over
// the flat state list. limit == 0 means "all remaining from offset".
func (s *WorkflowStatesSource) Page(parent data.Key, offset, limit int, done func(data.Page[data.Row], error)) {
	if done == nil {
		return
	}
	if parent != "" {
		done(data.Page[data.Row]{}, nil)
		return
	}
	total := len(s.states)
	if offset < 0 {
		offset = 0
	}
	if offset > total {
		offset = total
	}
	end := total
	if limit > 0 && offset+limit < end {
		end = offset + limit
	}
	rows := make([]data.Row, 0, end-offset)
	for _, st := range s.states[offset:end] {
		if st.ID == "" {
			continue
		}
		name := st.Name
		if name == "" {
			name = st.ID
		}
		rows = append(rows, data.Row{
			Key:    data.Key(st.ID),
			Label:  titleCaseStepLabel(name),
			Record: map[string]any{"id": st.ID, "name": st.Name},
		})
	}
	done(data.Page[data.Row]{Items: rows, Total: total}, nil)
}
