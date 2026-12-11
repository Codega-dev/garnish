// Package bugintake files a human-reported chat observation as an omni Bug
// ticket — the "/bug" chat skill. It mirrors app/taskintake's shape (resolve
// group/owner/refs by name per call, then one create mutation) but targets
// the typed Bugs kind rather than the Task template.
//
// A human-filed bug lands in `confirmed`, skipping the detected→confirmed
// triage gate: the owner confirmed it by filing, so mci's fix worker may
// propose immediately. filed_by and source are both "human" — the same
// values mci's FileHumanBug writes (source uppercased on the wire, matching
// the enum convention there).
//
// This lives in garnish, not glimmer, for the same reason taskintake does:
// glimmer widgets never reference tickets. And it never imports mci — the
// two modules share no code by design, so the "bugs" kind string and the
// createBugs shape are restated here with a comment saying where from.
// BugSpec's Component/Repo/FilePath contract is mci's (see its BugSpec):
// leave Component EMPTY when the report cannot be tied to one widget — an
// invented value badges the wrong widget.
package bugintake

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"example.com/garnish/app/ticketintake"
)

// Executor is the narrow GraphQL surface intake needs; *gql.Client satisfies
// it, tests substitute a fake.
type Executor interface {
	Execute(ctx context.Context, document string, vars map[string]any) (json.RawMessage, error)
}

// Spec is one file-bug request. Title and Description are both required —
// a bug with no description is a title in search of a defect, and the skill
// rejects it before any network call.
//
// Evidence keys (Caption, Rule, Message, Shots, Widget, Page, BaseRef, Line)
// ride the data side-channel so the ticket stages its before/after pair.
// BaseRef pins "before": stamp it at file time (StampBaseRef) before HEAD
// moves past the buggy bytes, or the pair collapses to a single view once
// the fix commits.
type Spec struct {
	Title       string
	Description string
	Component   string // canonical widget path, or "" when unknown
	Repo        string // glimmer | garnish, or "" when unknown
	FilePath    string // repo-relative slash path, or "" when not one file
	Line        int

	Caption       string
	Rule          string
	Message       string
	AssessmentWhy string
	Shots         []string
	Widget        string
	Page          string
	BaseRef       string
}

// StampBaseRef fills BaseRef from git when empty. dir is the repo checkout
// root ("" leaves it empty — validated downstream as a warning, not an error,
// so offline filing still works).
func (s *Spec) StampBaseRef(dir string) {
	ts := ticketintake.Spec{BaseRef: s.BaseRef}
	ts.StampBaseRef(dir)
	s.BaseRef = ts.BaseRef
}

// toTicket converts the bug spec to the shared factory spec for validation
// and data building — one evidence contract for every ticket kind.
func (s Spec) toTicket() ticketintake.Spec {
	return ticketintake.Spec{
		Kind: "bug", Title: s.Title, Description: s.Description,
		Component: s.Component, Repo: s.Repo, FilePath: s.FilePath, Line: s.Line,
		Rule: s.Rule, Message: s.Message, Caption: s.Caption,
		AssessmentWhy: s.AssessmentWhy, Shots: s.Shots,
		Widget: s.Widget, Page: s.Page, BaseRef: s.BaseRef,
	}
}

// FileHuman files spec as a human bug in `confirmed` and returns the new id.
func FileHuman(ctx context.Context, exec Executor, spec Spec) (string, error) {
	return fileBug(ctx, exec, spec, "confirmed")
}

// FileDetected files spec as a triageable bug in `detected` and returns
// the new id: the failure path for sessions that never became tickets
// (voice capture/upload failures). A failed capture is evidence of an ops
// problem, not a defect in code — triage decides retry-or-dismiss, while
// `confirmed` would queue AI fix-drafting against a microphone.
func FileDetected(ctx context.Context, exec Executor, spec Spec) (string, error) {
	return fileBug(ctx, exec, spec, "detected")
}

func fileBug(ctx context.Context, exec Executor, spec Spec, state string) (string, error) {
	if err := spec.toTicket().Validate(); err != nil {
		return "", err
	}
	if strings.TrimSpace(spec.Description) == "" {
		return "", fmt.Errorf("bugintake: title and description are both required")
	}
	groupID, err := firstGroupID(ctx, exec)
	if err != nil {
		return "", err
	}
	ownerUserID, err := firstHumanUserID(ctx, exec)
	if err != nil {
		return "", err
	}
	stateID, err := stateIDByName(ctx, exec, state)
	if err != nil {
		return "", err
	}
	in := map[string]any{
		"groupId": groupID, "title": spec.Title, "ownerUserId": ownerUserID,
		"description": spec.Description,
		"filedBy":     "human", "source": "human",
		"stateId": stateID,
	}
	for k, v := range map[string]string{
		"component": spec.Component, "repo": spec.Repo, "filePath": spec.FilePath,
	} {
		if strings.TrimSpace(v) != "" {
			in[k] = v
		}
	}
	if data := spec.toTicket().BuildData(); len(data) > 0 {
		in["data"] = data
	}
	raw, err := exec.Execute(ctx,
		`mutation($in: BugsCreateInput!) { createBugs(input: $in) { id } }`,
		map[string]any{"in": in})
	if err != nil {
		return "", fmt.Errorf("create bug %q: %w", spec.Title, err)
	}
	var resp struct {
		Bug struct {
			ID string `json:"id"`
		} `json:"createBugs"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return "", fmt.Errorf("decode createBugs: %w", err)
	}
	if resp.Bug.ID == "" {
		return "", fmt.Errorf("createBugs returned no id")
	}
	return resp.Bug.ID, nil
}

// stateIDByName resolves one Bugs workflow state by name.
func stateIDByName(ctx context.Context, exec Executor, name string) (string, error) {
	raw, err := exec.Execute(ctx,
		`query($k: String!) { workflowStates(filter: {ticketKind: {_eq: $k}}) { id name } }`,
		map[string]any{"k": "bugs"})
	if err != nil {
		return "", fmt.Errorf("look up bug workflow states: %w", err)
	}
	var resp struct {
		States []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"workflowStates"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return "", fmt.Errorf("decode bug workflow states: %w", err)
	}
	for _, st := range resp.States {
		if st.Name == name {
			return st.ID, nil
		}
	}
	return "", fmt.Errorf("bugs workflow has no `%s` state", name)
}

func firstGroupID(ctx context.Context, exec Executor) (string, error) {
	raw, err := exec.Execute(ctx, `{ groups { id } }`, nil)
	if err != nil {
		return "", err
	}
	var resp struct {
		Groups []struct {
			ID string `json:"id"`
		} `json:"groups"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return "", fmt.Errorf("decode groups: %w", err)
	}
	if len(resp.Groups) == 0 {
		return "", fmt.Errorf("no groups on the server to file the bug under")
	}
	return resp.Groups[0].ID, nil
}

func firstHumanUserID(ctx context.Context, exec Executor) (string, error) {
	raw, err := exec.Execute(ctx, `{ users { id kind } }`, nil)
	if err != nil {
		return "", err
	}
	var resp struct {
		Users []struct {
			ID   string `json:"id"`
			Kind string `json:"kind"`
		} `json:"users"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return "", fmt.Errorf("decode users: %w", err)
	}
	for _, u := range resp.Users {
		if u.Kind == "human" {
			return u.ID, nil
		}
	}
	return "", fmt.Errorf("no HUMAN user on the server to own the bug as")
}
