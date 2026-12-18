package omniblocks

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
)

const (
	mciInsertRequirement = "requirements.insert_node"
	mciUpdateRequirement = "requirements.update_node"
	mciDeleteRequirement = "requirements.delete_node"
)

// requirementsSource maps the table's generic Create/Update/Delete edits onto
// mci's requirement plugin calls. mci owns the requirement tree: it computes
// origin and coverageState, fills a child's component from its parent, and
// deduplicates identical text under one parent, so the generic omni GraphQL
// mutations would bypass those rules. Reads stay on the GraphQL source bound
// to the tree.
type requirementsSource struct {
	call        pluginCaller
	component   string // block's insertDefaults component
	parentField string // hierarchy FK column, or "" in flat mode
	titleField  string // column carrying the requirement text
}

// newRequirementsSource builds the mci-backed row source for a requirements
// block.
func newRequirementsSource(call pluginCaller, component, parentField, titleField string) *requirementsSource {
	if titleField == "" {
		titleField = "title"
	}
	return &requirementsSource{
		call:        call,
		component:   component,
		parentField: parentField,
		titleField:  titleField,
	}
}

// Create maps a new row to requirements.insert_node. An empty ticket_id makes
// a top-level requirement under component; with a parent id the node becomes a
// child of that requirement. The reply's row.ticket_id is returned as the new
// row key.
func (s *requirementsSource) Create(ctx context.Context, fields map[string]any) (string, error) {
	component := s.component
	if v := stringValue(fields["component"]); v != "" {
		component = v
	}
	ticketID := ""
	if s.parentField != "" {
		ticketID = stringValue(fields[s.parentField])
	}
	raw, err := s.callPlugin(ctx, mciInsertRequirement, map[string]any{
		"component": component,
		"ticket_id": ticketID,
		"text":      s.text(fields),
	})
	if err != nil {
		return "", err
	}
	return requirementReplyID(raw)
}

// Update maps a row edit to requirements.update_node.
func (s *requirementsSource) Update(ctx context.Context, id string, fields map[string]any) error {
	_, err := s.callPlugin(ctx, mciUpdateRequirement, map[string]any{
		"row":  map[string]any{"ticket_id": id},
		"text": s.text(fields),
	})
	return err
}

// Delete maps removing a row to requirements.delete_node (mci removes the
// whole sub-tree).
func (s *requirementsSource) Delete(ctx context.Context, id string) error {
	_, err := s.callPlugin(ctx, mciDeleteRequirement, map[string]any{
		"row": map[string]any{"ticket_id": id},
	})
	return err
}

func (s *requirementsSource) text(fields map[string]any) string {
	if v, ok := fields[s.titleField]; ok {
		return stringValue(v)
	}
	return ""
}

func (s *requirementsSource) callPlugin(ctx context.Context, handler string, body any) (json.RawMessage, error) {
	if s.call == nil {
		return nil, fmt.Errorf("omniblocks: %s: no plugin caller configured", handler)
	}
	return s.call.PluginCall(ctx, handler, body)
}

// requirementReplyID extracts row.ticket_id from an insert_node reply.
func requirementReplyID(raw json.RawMessage) (string, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return "", nil
	}
	var resp struct {
		Row struct {
			TicketID string `json:"ticket_id"`
		} `json:"row"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return "", fmt.Errorf("omniblocks: decoding requirement insert reply: %w", err)
	}
	return resp.Row.TicketID, nil
}

func stringValue(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	default:
		return fmt.Sprint(x)
	}
}
