package canvasedit

import "fmt"

type Op string

const (
	OpInsert     Op = "insert"
	OpSetVariant Op = "set_variant"
	OpSetField   Op = "set_field"
	OpMove       Op = "move"
	OpDelete     Op = "delete"
)

type FieldValue struct {
	Field string `json:"field"`
	Value string `json:"value"`
}

type Edit struct {
	Op      Op           `json:"op"`
	Node    string       `json:"node,omitempty"`
	Widget  string       `json:"widget,omitempty"`
	Variant string       `json:"variant,omitempty"`
	Field   string       `json:"field,omitempty"`
	Value   string       `json:"value,omitempty"`
	Parent  string       `json:"parent,omitempty"`
	Index   int          `json:"index,omitempty"`
	Fields  []FieldValue `json:"fields,omitempty"`
}

type Applied struct {
	Nodes    []string `json:"nodes,omitempty"`
	Inserted []string `json:"inserted,omitempty"`
}

type ErrNeedsVariant struct {
	Node   string
	Widget string
	Field  string
}

func (e ErrNeedsVariant) Error() string {
	return fmt.Sprintf("edit needs a new variant: node %q (%s) carries an own %s value no existing variant sets", e.Node, e.Widget, e.Field)
}
