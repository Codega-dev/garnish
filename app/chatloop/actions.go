package chatloop

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"github.com/ricochet2200/glimmer/action"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
)

// UIDispatch runs fn on the UI goroutine and waits for it to finish. The
// action registry is UI-goroutine-only, but tool calls arrive on a service
// goroutine, so every action run crosses through this seam (faked inline
// in tests).
type UIDispatch func(fn func())

// ActionSource is a ToolSource built from the application's action
// registry: local effects (opening a page, saving a file) the model can
// run. Data operations stay out — creating a ticket remains a call to
// omni's mutate tool, never an action here.
//
// Tools lists the actions available from the starting widget. The tool
// name is the action id with each "." replaced by "_"; the description
// is the label, then the doc line; the input schema is a flat JSON
// object built from the parameters. Every tool reports ReadOnly false,
// so each call asks the person first.
type ActionSource struct {
	reg      *action.Registry
	from     core.Widget
	dispatch UIDispatch
}

// NewActionSource builds the action tool source over reg, resolving and
// running from the starting widget, crossing to the UI goroutine through
// dispatch. A nil registry lists nothing.
func NewActionSource(reg *action.Registry, from core.Widget, dispatch UIDispatch) *ActionSource {
	return &ActionSource{reg: reg, from: from, dispatch: dispatch}
}

// actionToolName maps an action id onto its tool name: each "." becomes
// "_". The mapping is lossy (an id with a literal "_" can collide); Call
// resolves a name back to the first available action that maps to it.
func actionToolName(id string) string {
	return strings.ReplaceAll(id, ".", "_")
}

// Tools implements ToolSource.
func (s *ActionSource) Tools(_ context.Context) []Tool {
	if s.reg == nil {
		return nil
	}
	avail := s.reg.Available(s.from)
	out := make([]Tool, 0, len(avail))
	for _, a := range avail {
		schema, err := actionSchema(a)
		if err != nil {
			continue
		}
		desc := a.Label
		if strings.TrimSpace(a.Doc) != "" {
			desc += "\n" + a.Doc
		}
		out = append(out, Tool{
			Name:        actionToolName(a.ID),
			Description: desc,
			InputSchema: schema,
			ReadOnly:    false,
		})
	}
	return out
}

// actionSchema builds one action's flat JSON input schema: string,
// boolean, integer, number, and an enum as a string with its option
// labels as the allowed values; required parameters listed as required.
func actionSchema(a action.Action) (json.RawMessage, error) {
	props := map[string]any{}
	var required []string
	for _, p := range a.Params {
		prop := map[string]any{}
		switch p.Type {
		case catalog.FieldString:
			prop["type"] = "string"
		case catalog.FieldBool:
			prop["type"] = "boolean"
		case catalog.FieldInt:
			prop["type"] = "integer"
		case catalog.FieldFloat:
			prop["type"] = "number"
		case catalog.FieldEnum:
			prop["type"] = "string"
			if opts := p.Options(); len(opts) > 0 {
				enum := make([]string, 0, len(opts))
				for _, o := range opts {
					enum = append(enum, o.Label)
				}
				prop["enum"] = enum
			}
		default:
			return nil, fmt.Errorf("chatloop: action %q param %q: unsupported type", a.ID, p.Name)
		}
		if strings.TrimSpace(p.Doc) != "" {
			prop["description"] = p.Doc
		}
		props[p.Name] = prop
		if p.Required {
			required = append(required, p.Name)
		}
	}
	raw, err := json.Marshal(schemaDoc(props, required))
	if err != nil {
		return nil, fmt.Errorf("chatloop: action %q schema: %w", a.ID, err)
	}
	return raw, nil
}

// schemaDoc renders the flat object schema, leaving required out when no
// parameter requires a value (a null required reads as a missing list to
// some models, an absent one never does).
func schemaDoc(props map[string]any, required []string) map[string]any {
	doc := map[string]any{
		"type":       "object",
		"properties": props,
	}
	if len(required) > 0 {
		doc["required"] = required
	}
	return doc
}

// lookup returns the first available action mapping to tool name.
func (s *ActionSource) lookup(name string) (action.Action, bool) {
	if s.reg == nil {
		return action.Action{}, false
	}
	for _, a := range s.reg.Available(s.from) {
		if actionToolName(a.ID) == name {
			return a, true
		}
	}
	return action.Action{}, false
}

// Call implements ToolSource: it maps the JSON arguments onto action.Args
// by parameter name, runs the action on the UI goroutine, and returns the
// result's message ("done" when empty). An error from the action, or an
// argument that does not match its parameter type, is an error tool
// result naming the failure — never a Go error. Only an unknown tool
// name (the loop filters those first) or context cancellation is a Go
// error.
func (s *ActionSource) Call(ctx context.Context, name string, args json.RawMessage) (string, bool, error) {
	act, ok := s.lookup(name)
	if !ok {
		return "", false, fmt.Errorf("chatloop: unknown action tool %q", name)
	}
	values, errText, isErr := actionValues(act, args)
	if isErr {
		return errText, true, nil
	}
	argList, err := action.NewArgs(act, values)
	if err != nil {
		return err.Error(), true, nil
	}
	var res action.Result
	var runErr error
	run := func() {
		res, runErr = s.reg.Run(ctx, s.from, act.ID, argList)
	}
	if s.dispatch != nil {
		s.dispatch(run)
	} else {
		run()
	}
	if ctx.Err() != nil {
		return "", false, ctx.Err()
	}
	if runErr != nil {
		return runErr.Error(), true, nil
	}
	if strings.TrimSpace(res.Message) == "" {
		return "done", false, nil
	}
	return res.Message, false, nil
}

// actionValues converts raw JSON arguments into the Go values
// action.NewArgs binds by parameter name. A value of the wrong Go type
// for its parameter is an error result naming the parameter.
func actionValues(act action.Action, raw json.RawMessage) (map[string]any, string, bool) {
	var decoded map[string]any
	if trimmed := strings.TrimSpace(string(raw)); trimmed != "" {
		if err := json.Unmarshal([]byte(trimmed), &decoded); err != nil {
			return nil, fmt.Sprintf("invalid arguments for %q: not valid JSON", actionToolName(act.ID)), true
		}
		if decoded == nil {
			decoded = map[string]any{}
		}
	} else {
		decoded = map[string]any{}
	}
	values := map[string]any{}
	for _, p := range act.Params {
		v, present := decoded[p.Name]
		if !present {
			continue
		}
		converted, errText, isErr := convertParam(p, v)
		if isErr {
			return nil, errText, true
		}
		values[p.Name] = converted
	}
	return values, "", false
}

// convertParam converts one decoded JSON value to its Args form. Enum
// labels resolve to their option values; an unknown label or a value of
// the wrong JSON type is an error naming the parameter.
func convertParam(p action.Param, v any) (any, string, bool) {
	fail := func(want string) (any, string, bool) {
		return nil, fmt.Sprintf("action param %q: want %s", p.Name, want), true
	}
	switch p.Type {
	case catalog.FieldString:
		s, ok := v.(string)
		if !ok {
			return fail("string")
		}
		return s, "", false
	case catalog.FieldBool:
		b, ok := v.(bool)
		if !ok {
			return fail("boolean")
		}
		return b, "", false
	case catalog.FieldInt:
		f, ok := v.(float64)
		if !ok || f != math.Trunc(f) {
			return fail("integer")
		}
		return int(f), "", false
	case catalog.FieldFloat:
		f, ok := v.(float64)
		if !ok {
			return fail("number")
		}
		return f, "", false
	case catalog.FieldEnum:
		s, ok := v.(string)
		if !ok {
			return fail("string")
		}
		if p.Options != nil {
			if opts := p.Options(); len(opts) > 0 {
				for _, o := range opts {
					if o.Label == s {
						return o.Value, "", false
					}
				}
				for _, o := range opts {
					if vs, ok := o.Value.(string); ok && vs == s {
						return o.Value, "", false
					}
				}
				return nil, fmt.Sprintf("action param %q: invalid enum value %q", p.Name, s), true
			}
		}
		return s, "", false
	default:
		return nil, fmt.Sprintf("action param %q: unsupported type", p.Name), true
	}
}
