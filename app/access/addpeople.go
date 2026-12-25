package access

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// ServerStep is one entry's answer from POST /access/add-people: the entry
// as entered, what the server did or would do, and, for a blocked entry,
// why. Steps carry no display name.
type ServerStep struct {
	Entry          string `json:"entry"`
	Kind           string `json:"kind"`
	Reason         string `json:"reason,omitempty"`
	BlockedAtGroup string `json:"blocked_at_group,omitempty"`
	ReplacesRole   string `json:"replaces_role,omitempty"`
}

// AddPeopleResult is the answer of POST /access/add-people: whether
// anything was written (always false for a dry run) and one step per
// entry, in the order given.
type AddPeopleResult struct {
	Written bool         `json:"written"`
	Steps   []ServerStep `json:"steps"`
}

type addPeopleRequest struct {
	GroupID string   `json:"group_id"`
	RoleID  string   `json:"role_id"`
	Entries []string `json:"entries"`
	DryRun  bool     `json:"dry_run"`
}

// AddPeople POSTs group_id, role_id, entries and dry_run to
// /access/add-people and returns written and the server's steps. On a 400
// or 403 the error text is the server's sentence.
func (c *Client) AddPeople(ctx context.Context, groupID, roleID string, entries []string, dryRun bool) (AddPeopleResult, error) {
	raw, err := json.Marshal(addPeopleRequest{GroupID: groupID, RoleID: roleID, Entries: entries, DryRun: dryRun})
	if err != nil {
		return AddPeopleResult{}, fmt.Errorf("access: encode add-people body: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/access/add-people", bytes.NewReader(raw))
	if err != nil {
		return AddPeopleResult{}, fmt.Errorf("access: build add-people request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if c.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return AddPeopleResult{}, fmt.Errorf("access: POST /access/add-people: %w", err)
	}
	defer resp.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return AddPeopleResult{}, fmt.Errorf("access: read add-people response: %w", err)
	}
	if resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusForbidden {
		var refusal struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(payload, &refusal) == nil && refusal.Error != "" {
			return AddPeopleResult{}, errors.New(refusal.Error)
		}
		if text := strings.TrimSpace(string(payload)); text != "" {
			return AddPeopleResult{}, errors.New(text)
		}
		return AddPeopleResult{}, fmt.Errorf("access: add-people refused: HTTP %d", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return AddPeopleResult{}, fmt.Errorf("access: POST /access/add-people: HTTP %d", resp.StatusCode)
	}
	var out AddPeopleResult
	if err := json.Unmarshal(payload, &out); err != nil {
		return AddPeopleResult{}, fmt.Errorf("access: decode add-people response: %w", err)
	}
	return out, nil
}

// StepLine renders one server step as the sentence the dialog shows.
// roleName is the chosen role's display name.
func StepLine(step ServerStep, roleName string) string {
	var line string
	switch step.Kind {
	case "membership":
		line = fmt.Sprintf("%s has an account and gets %s now. Their open sessions end and they sign in again.", step.Entry, roleName)
	case "already_member":
		line = fmt.Sprintf("%s already holds %s here. Nothing changes.", step.Entry, roleName)
	case "invite":
		line = fmt.Sprintf("%s has not signed in yet and gets %s at first sign-in.", step.Entry, roleName)
		if step.ReplacesRole != "" {
			line += fmt.Sprintf(" (replaces %s)", step.ReplacesRole)
		}
	case "domain_rule":
		line = fmt.Sprintf("Anyone at %s who signs in for the first time gets %s. People who already have an account are not changed.", strings.TrimPrefix(step.Entry, "@"), roleName)
		if step.ReplacesRole != "" {
			line += fmt.Sprintf(" (replaces %s)", step.ReplacesRole)
		}
	case "blocked":
		switch step.Reason {
		case "deny_rule":
			where := step.BlockedAtGroup
			if where == "" {
				where = "every group"
			}
			line = fmt.Sprintf("%s is blocked by a deny sign-up rule at %s. Nothing is written for it.", step.Entry, where)
		case "cannot_add":
			line = fmt.Sprintf("%s cannot be added here.", step.Entry)
		default:
			line = fmt.Sprintf("%s cannot be added here.", step.Entry)
		}
	}
	return line
}
