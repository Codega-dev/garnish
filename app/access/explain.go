package access

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// Explanation is the answer omni returns for POST /access/explain: the
// verdict for one account, one resource, one action and one group, the
// roles that count, the rules that match, and whether the rows are in
// reach.
type Explanation struct {
	Verdict    string        `json:"verdict"`
	Reason     string        `json:"reason"`
	AnchoredAt string        `json:"anchored_at"`
	Roles      []ExplainRole `json:"roles"`
	Rules      []ExplainRule `json:"rules"`
	Rows       ExplainRows   `json:"rows"`
}

// ExplainRows is the rows part of an Explanation: whether the resource
// is split by group, whether its rows are visible, and the role and
// group path the rows are seen through.
type ExplainRows struct {
	Scoped           bool   `json:"scoped"`
	Visible          bool   `json:"visible"`
	ThroughRole      string `json:"through_role"`
	ThroughGroupPath string `json:"through_group_path"`
}

// ExplainRole is one role the account holds, with whether it reaches the
// group the question is about.
type ExplainRole struct {
	RoleID    string `json:"role_id"`
	RoleName  string `json:"role_name"`
	GroupID   string `json:"group_id"`
	GroupPath string `json:"group_path"`
	Origin    string `json:"origin"`
	Reaches   bool   `json:"reaches"`
}

// ExplainRule is one rule matching the question.
type ExplainRule struct {
	RoleID      string `json:"role_id"`
	RoleName    string `json:"role_name"`
	GroupPath   string `json:"group_path"`
	Effect      string `json:"effect"`
	Conditional bool   `json:"conditional"`
}

// ExplainStep is one numbered explanation step: a title and its lines.
type ExplainStep struct {
	Title string
	Lines []string
}

type explainRequest struct {
	UserID   string `json:"user_id"`
	Resource string `json:"resource"`
	Action   string `json:"action"`
	GroupID  string `json:"group_id"`
}

// Explain asks omni whether userID may perform action on resource in
// groupID. A 403 or 404 comes back as an error carrying the server's
// sentence.
func (c *Client) Explain(ctx context.Context, userID, resource, action, groupID string) (Explanation, error) {
	var out Explanation
	body, err := json.Marshal(explainRequest{UserID: userID, Resource: resource, Action: action, GroupID: groupID})
	if err != nil {
		return out, fmt.Errorf("access: encode explain request: %w", err)
	}
	u, err := url.Parse(c.GQL)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return out, fmt.Errorf("access: explain needs a server URL with scheme and host")
	}
	u.Path = "/access/explain"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), bytes.NewReader(body))
	if err != nil {
		return out, fmt.Errorf("access: build explain request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if c.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return out, fmt.Errorf("access: POST /access/explain: %w", err)
	}
	defer resp.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return out, fmt.Errorf("access: read explain response: %w", err)
	}
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusNotFound {
		if msg := explainRefusal(payload); msg != "" {
			return out, errors.New(msg)
		}
		return out, fmt.Errorf("access: /access/explain: HTTP %d", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return out, fmt.Errorf("access: POST /access/explain: HTTP %d", resp.StatusCode)
	}
	if err := json.Unmarshal(payload, &out); err != nil {
		return out, fmt.Errorf("access: decode explain response: %w", err)
	}
	return out, nil
}

func explainRefusal(payload []byte) string {
	var refusal struct {
		Error   string `json:"error"`
		Message string `json:"message"`
	}
	if json.Unmarshal(payload, &refusal) == nil {
		if refusal.Error != "" {
			return refusal.Error
		}
		if refusal.Message != "" {
			return refusal.Message
		}
	}
	if s := strings.TrimSpace(string(payload)); s != "" {
		return s
	}
	return ""
}

// ActionVerb is the plain-English verb for an action.
func ActionVerb(action string) string {
	switch action {
	case "read":
		return "view"
	case "write":
		return "edit"
	case "delete":
		return "delete"
	case "subscribe":
		return "get live updates for"
	case "invoke":
		return "run"
	case "transition":
		return "move"
	case "assign":
		return "assign"
	case "change_owner":
		return "change the owner of"
	default:
		return action
	}
}

// ExplainLines renders an Explanation as a verdict sentence and the three
// numbered steps. groupName names the group the question is about.
// groupNameFor maps an ltree group path to a display name; when omitted
// or when it returns "", the path's last segment is used.
func ExplainLines(e Explanation, name, resource, action, groupName string, groupNameFor ...func(string) string) (string, []ExplainStep) {
	verb := ActionVerb(action)
	lookup := func(path string) string {
		if len(groupNameFor) > 0 && groupNameFor[0] != nil {
			if n := groupNameFor[0](path); n != "" {
				return n
			}
		}
		if i := strings.LastIndex(path, "."); i >= 0 {
			return path[i+1:]
		}
		return path
	}
	var verdict string
	switch e.Verdict {
	case "yes":
		verdict = fmt.Sprintf("Yes. %s can %s %s in %s.", name, verb, resource, groupName)
	case "depends":
		verdict = fmt.Sprintf("It depends on the row. %s can %s some %s in %s.", name, verb, resource, groupName)
	default:
		why := ""
		switch e.Reason {
		case "deny_rule":
			why = "a deny rule wins"
		case "no_rule":
			why = "no rule allows it"
		case "rows_out_of_reach":
			why = "the rows are out of reach"
		case "account_disabled":
			why = "the account is disabled"
		}
		verdict = fmt.Sprintf("No. %s cannot %s %s in %s: %s.", name, verb, resource, groupName, why)
	}
	steps := []ExplainStep{
		{Title: fmt.Sprintf("Roles %s holds", name), Lines: explainRoleLines(e.Roles, lookup)},
		{Title: fmt.Sprintf("Rules about %s %s", verb, resource), Lines: explainRuleLines(e.Rules)},
		{Title: fmt.Sprintf("Rows in %s", groupName), Lines: explainRowLines(e, name, groupName, lookup)},
	}
	return verdict, steps
}

func explainRoleLines(roles []ExplainRole, lookup func(string) string) []string {
	if len(roles) == 0 {
		return []string{"Holds no role in any group."}
	}
	lines := make([]string, 0, len(roles))
	for _, r := range roles {
		line := fmt.Sprintf("%s, held at %s", r.RoleName, lookup(r.GroupPath))
		if !r.Reaches {
			line += " (does not count for this)"
		}
		lines = append(lines, line)
	}
	return lines
}

func explainRuleLines(rules []ExplainRule) []string {
	if len(rules) == 0 {
		return []string{"No rule matches. Nothing is allowed unless a rule allows it."}
	}
	lines := make([]string, 0, len(rules)+1)
	hasAllow, hasDeny := false, false
	for _, r := range rules {
		kind := "Allow"
		if r.Effect == "deny" {
			kind = "Deny"
			hasDeny = true
		} else {
			hasAllow = true
		}
		line := fmt.Sprintf("%s, from %s", kind, r.RoleName)
		if r.Conditional {
			line += " (only for some rows)"
		}
		lines = append(lines, line)
	}
	if hasAllow && hasDeny {
		lines = append(lines, "A deny wins over an allow, wherever each role is held.")
	}
	return lines
}

func explainRowLines(e Explanation, name, groupName string, lookup func(string) string) []string {
	if !e.Rows.Scoped {
		return []string{"This is not split by group."}
	}
	if !e.Rows.Visible {
		return []string{fmt.Sprintf("Holds no role at %s or above it, so rows there do not exist for %s.", groupName, name)}
	}
	return []string{fmt.Sprintf("Sees rows in %s through %s at %s.", groupName, e.Rows.ThroughRole, lookup(e.Rows.ThroughGroupPath))}
}
