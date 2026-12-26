package chatbackend

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"

	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/llmchat"
)

// FiledIDs reads the ids a mutate result created, for a tool row's
// Meta["filed"]. Only a result that parses as JSON with a data object
// counts: every field of data whose name starts with "create" gives the
// id of the object it holds, or of each object when it holds a list.
// Anything else — an error, a truncated result, an update field, an
// object with no id — gives nothing. Ids keep their order; duplicates
// collapse. This is main's chatloop/filed.go rule, kept in garnish:
// omnichat's filedIDs files ids from every data field, so garnish
// re-derives the create-only list from the result text itself.
func FiledIDs(result string) []string {
	var body struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(result)), &body); err != nil {
		return nil
	}
	fields, ok := orderedFields(body.Data)
	if !ok {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	add := func(raw json.RawMessage) {
		var obj struct {
			ID json.RawMessage `json:"id"`
		}
		if json.Unmarshal(raw, &obj) != nil {
			return
		}
		var id string
		if json.Unmarshal(obj.ID, &id) != nil {
			return
		}
		if id = strings.TrimSpace(id); id != "" && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	for _, f := range fields {
		if !strings.HasPrefix(f.name, "create") {
			continue
		}
		var list []json.RawMessage
		if json.Unmarshal(f.value, &list) == nil {
			for _, item := range list {
				add(item)
			}
			continue
		}
		add(f.value)
	}
	return out
}

// jsonField is one object field in document order.
type jsonField struct {
	name  string
	value json.RawMessage
}

// orderedFields splits a JSON object into its fields in document order
// (a map would lose the order the mutation created them in). ok is
// false when raw is not an object.
func orderedFields(raw json.RawMessage) ([]jsonField, bool) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	tok, err := dec.Token()
	if err != nil || tok != json.Delim('{') {
		return nil, false
	}
	var fields []jsonField
	for dec.More() {
		nameTok, err := dec.Token()
		if err != nil {
			return nil, false
		}
		name, ok := nameTok.(string)
		if !ok {
			return nil, false
		}
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return nil, false
		}
		fields = append(fields, jsonField{name: name, value: value})
	}
	return fields, true
}

// FiledTools wraps src so a live mutate result's Meta["filed"] carries
// only create… ids (see FiledIDs), replacing whatever the inner source
// stamped. Non-mutate calls pass through untouched.
func FiledTools(src llmchat.ToolSource) llmchat.ToolSource {
	return filedSource{src: src}
}

type filedSource struct{ src llmchat.ToolSource }

func (s filedSource) Tools(ctx context.Context) ([]llmchat.Tool, error) {
	return s.src.Tools(ctx)
}

func (s filedSource) Call(ctx context.Context, name string, args json.RawMessage) (llmchat.ToolResult, error) {
	res, err := s.src.Call(ctx, name, args)
	if err != nil || name != "mutate" {
		return res, err
	}
	if res.Meta == nil {
		res.Meta = map[string]string{}
	}
	if ids := FiledIDs(res.Text); len(ids) > 0 {
		res.Meta["filed"] = strings.Join(ids, ",")
	} else {
		delete(res.Meta, "filed")
	}
	return res, nil
}

// NormalizeFiled rewrites stored tool rows' filed keys to the
// create-only rule: a mutate row's Meta["filed"] is re-derived from
// its Detail (the stored result text), dropping ids from update…
// fields omnichat filed. The input rows are not changed.
func NormalizeFiled(rows []inputs.ChatMessage) []inputs.ChatMessage {
	out := make([]inputs.ChatMessage, len(rows))
	copy(out, rows)
	for i := range out {
		if out[i].Role != inputs.ChatRoleTool || out[i].Text != "mutate" || out[i].Detail == "" {
			continue
		}
		if out[i].Meta == nil {
			out[i].Meta = map[string]string{}
		} else {
			m := make(map[string]string, len(out[i].Meta))
			for k, v := range out[i].Meta {
				m[k] = v
			}
			out[i].Meta = m
		}
		if ids := FiledIDs(out[i].Detail); len(ids) > 0 {
			out[i].Meta["filed"] = strings.Join(ids, ",")
		} else {
			delete(out[i].Meta, "filed")
		}
	}
	return out
}
