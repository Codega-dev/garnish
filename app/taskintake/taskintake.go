// Package taskintake turns a chat conversation or a typed brief into an omni
// Task ticket — the "make ticket" affordance behind the assistant page. It is
// the non-voice sibling of app/voice.TaskSink: no audio, no recording state, so
// the Task is created directly in "open" (queued) with the source spec as the
// description and the routing discriminators (scope, skill) as typed columns.
//
// This lives in garnish, not glimmer: glimmer widgets never reference "ticket"
// (no leaky abstractions). The ChatTabs widget hands back Messages(); this
// package turns those into a ticket.
package taskintake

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

const taskKind = "tasks"

// Spec is one make-ticket request. Scope and Skill are the routing enums the
// mci tasks worker switches on — Scope ∈ {general,page,widget,theme,schema,
// plugin}, Skill ∈ {build,refine,compose}. Both may be empty (the worker treats
// an absent scope as general). Mirrors mci's task vocabulary; keep the two in
// sync.
//
// Evidence keys (Caption, Page, Widget, Shots, BaseRef, Component, Repo,
// FilePath) ride data so a task can stage live via stageGenericPage/scene
// instead of falling through to the facts face. A bare task without them
// still files — it just cannot stage.
type Spec struct {
	Title       string
	Description string
	Scope       string
	Skill       string

	Caption   string
	Page      string
	Widget    string
	Shots     []string
	BaseRef   string
	Component string
	Repo      string
	FilePath  string
}

// toTicket converts the task spec to the shared factory spec — one evidence
// contract for every ticket kind.
func (s Spec) toTicket() ticketintake.Spec {
	return ticketintake.Spec{
		Kind: "task", Title: s.Title, Description: s.Description,
		Scope: s.Scope, Skill: s.Skill,
		Caption: s.Caption, Page: s.Page, Widget: s.Widget, Shots: s.Shots,
		BaseRef: s.BaseRef, Component: s.Component, Repo: s.Repo, FilePath: s.FilePath,
	}
}

// Refs is the server-side identity a Task is filed against: the tasks kind's
// workflow states by name, and the attribution group/owner. It is the
// single source of truth for the Task ticket shape — both the make-ticket button
// (taskintake) and the voice hotkey (app/voice) resolve through here, so the
// omni query shapes live in exactly one place.
type Refs struct {
	GroupID     string
	OwnerUserID string
	States      map[string]string // state name -> id
}

// Create files a Task in "open" from spec — the make-ticket path (chat/text →
// ticket), shared with the voice hotkey (which creates on release, once
// there is audio to attach).
func Create(ctx context.Context, exec Executor, spec Spec) (string, error) {
	return CreateInState(ctx, exec, spec, "open")
}

// CreateInState files a Task in the named workflow state and returns the new
// ticket id. Every step is a single roundtrip; a failure returns the error
// unwrapped enough to surface on the caller's error banner.
func CreateInState(ctx context.Context, exec Executor, spec Spec, stateName string) (string, error) {
	r, err := Resolve(ctx, exec)
	if err != nil {
		return "", err
	}
	return CreateWithRefs(ctx, exec, r, spec, stateName)
}

// CreateWithRefs is CreateInState with the server identity already resolved —
// for a caller (the voice hotkey) that resolves once and then creates and
// attaches against the same Refs, avoiding a re-resolve per step.
func CreateWithRefs(ctx context.Context, exec Executor, r Refs, spec Spec, stateName string) (string, error) {
	stateID := r.States[stateName]
	if stateID == "" {
		return "", fmt.Errorf("tasks workflow has no %q state", stateName)
	}
	if err := spec.toTicket().Validate(); err != nil {
		return "", err
	}
	// Scope/skill ride typed columns, never data: the columns are what the
	// tasks worker switches on. Every other evidence key stays in data.
	ticket := spec.toTicket()
	ticket.Scope, ticket.Skill = "", ""
	data := ticket.BuildData()
	in := map[string]any{
		"title":       spec.Title,
		"groupId":     r.GroupID,
		"stateId":     stateID,
		"ownerUserId": r.OwnerUserID,
	}
	if strings.TrimSpace(spec.Scope) != "" {
		in["scope"] = spec.Scope
	}
	if strings.TrimSpace(spec.Skill) != "" {
		in["skill"] = spec.Skill
	}
	if len(data) > 0 {
		in["data"] = data
	}
	if spec.Description != "" {
		in["description"] = spec.Description
	}
	raw, err := exec.Execute(ctx,
		`mutation($in: TasksCreateInput!){ createTasks(input:$in){ id } }`,
		map[string]any{"in": in})
	if err != nil {
		return "", fmt.Errorf("create task: %w", err)
	}
	var resp struct {
		Create struct {
			ID string `json:"id"`
		} `json:"createTasks"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return "", fmt.Errorf("decode createTasks: %w", err)
	}
	if resp.Create.ID == "" {
		return "", fmt.Errorf("createTasks returned no id")
	}
	return resp.Create.ID, nil
}

// Resolve looks up the tasks kind's workflow states and the attribution
// group/owner — by name, every call. Intake happens at human
// speed (a button click, a hotkey press), so the extra roundtrips are cheaper
// than a staleness bug from caching ids that change when the vocabulary is
// re-seeded.
func Resolve(ctx context.Context, exec Executor) (Refs, error) {
	var r Refs
	var err error
	if r.States, err = statesByName(ctx, exec); err != nil {
		return Refs{}, err
	}
	if r.GroupID, err = firstGroupID(ctx, exec); err != nil {
		return Refs{}, err
	}
	if r.OwnerUserID, err = firstHumanUserID(ctx, exec); err != nil {
		return Refs{}, err
	}
	return r, nil
}

// statesByName returns the tasks kind's workflow states as a name→id map.
func statesByName(ctx context.Context, exec Executor) (map[string]string, error) {
	raw, err := exec.Execute(ctx,
		`query($k: String!) { workflowStates(filter: {ticketKind: {_eq: $k}}) { id name } }`,
		map[string]any{"k": taskKind})
	if err != nil {
		return nil, fmt.Errorf("look up task workflow states: %w", err)
	}
	var resp struct {
		WorkflowStates []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"workflowStates"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("decode workflow states: %w", err)
	}
	states := make(map[string]string, len(resp.WorkflowStates))
	for _, st := range resp.WorkflowStates {
		states[st.Name] = st.ID
	}
	return states, nil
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
		return "", fmt.Errorf("no groups on the server to file the task under")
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
	return "", fmt.Errorf("no HUMAN user on the server to own the task as")
}
