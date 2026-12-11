package gql

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// ProjectByField is the common ProjectInto implementation for batched
// list queries shaped like `{ "<field>": [ { ... }, ... ] }`. It scans the
// items, keeps those whose keyField value equals key, and rebuilds the
// envelope around just those items — matching the unbatched op's shape.
//
// The match is done on raw JSON tokens (no scalar decode), so the caller
// doesn't have to enumerate scalar types. Key is JSON-encoded once and
// compared against each item[keyField]'s raw bytes.
func ProjectByField(raw json.RawMessage, field, keyField string, key any) (json.RawMessage, error) {
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return nil, fmt.Errorf("batch: decode envelope: %w", err)
	}
	listRaw, ok := envelope[field]
	if !ok {
		return raw, nil
	}
	var items []json.RawMessage
	if err := json.Unmarshal(listRaw, &items); err != nil {
		return nil, fmt.Errorf("batch: decode %s list: %w", field, err)
	}
	keyJSON, err := json.Marshal(key)
	if err != nil {
		return nil, fmt.Errorf("batch: encode key: %w", err)
	}
	var match []json.RawMessage
	for _, item := range items {
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(item, &fields); err != nil {
			continue
		}
		v, ok := fields[keyField]
		if !ok {
			continue
		}
		if bytes.Equal(stripWhitespace(v), keyJSON) {
			match = append(match, item)
		}
	}
	out := map[string]any{field: match}
	return json.Marshal(out)
}

// stripWhitespace trims insignificant JSON whitespace so byte-comparison
// works on values the encoder might have spaced differently.
func stripWhitespace(b []byte) []byte {
	out := make([]byte, 0, len(b))
	for _, c := range b {
		switch c {
		case ' ', '\t', '\n', '\r':
			continue
		default:
			out = append(out, c)
		}
	}
	return out
}
