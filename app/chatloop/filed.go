package chatloop

import (
	"bytes"
	"encoding/json"
	"strings"
)

// filedTool is the omni tool whose results can create tickets.
const filedTool = "mutate"

// filedIDs reads the ids a tool call created, for its row's
// Meta[chattickets.MetaFiled]. Only a mutate result counts, and only one
// that parses as JSON with a data object (omni returns the whole GraphQL
// result, {"data": {"createTasks": {"id": "…"}}}): every field of data
// whose name starts with "create" gives the id of the object it holds, or
// of each object when it holds a list. Anything else — a declined call, an
// error, a truncated result (no longer JSON), an update field, an object
// with no id — gives nothing. Ids keep their order; duplicates collapse.
func filedIDs(toolName, result string) []string {
	if toolName != filedTool {
		return nil
	}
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
// (a map would lose the order the mutation created them in). ok is false
// when raw is not an object.
func orderedFields(raw json.RawMessage) ([]jsonField, bool) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	tok, err := dec.Token()
	if err != nil || tok != json.Delim('{') {
		return nil, false
	}
	var out []jsonField
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, false
		}
		name, _ := tok.(string)
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return nil, false
		}
		out = append(out, jsonField{name: name, value: value})
	}
	return out, true
}
