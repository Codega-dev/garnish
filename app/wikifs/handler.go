package wikifs

import "encoding/json"

// Ask calls the plugin's handler op ("problems" is wiki.problems) and answers what it
// sent. It is for a page that the plugin serves, which knows the handlers it needs; what
// this package has a function for is asked with that.
func (w *WikiFS) Ask(op string, args map[string]any, done func(json.RawMessage, error)) {
	ask(w, op, nil, args, done)
}
