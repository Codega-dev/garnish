package sourcetrip

// CtorFields returns the registry field names whose values typeName's
// constructor call carries as its extra arguments, in argument order: a
// Button's Text, an Accordion's Title, a Notice's Body, a ComboBox's,
// Checkbox's or RadioButton's Options. It returns nil when the constructor
// carries no field (an id-only constructor, an enum argument, a generated
// default). typeName is the pointer-typed name ("*inputs.ComboBox").
//
// Invariant: this is the table emitCtor writes the call from, read by calling
// emitCtor itself with no props (emitCtor only reads props), so the field-line
// pass, which skips exactly these fields, and a consumer that reads a
// constructor argument as the field it is (the round-trip gate in
// cmd/glimmer-roundtrip) can never disagree about which field an argument
// carries.
func CtorFields(typeName string) []string {
	_, _, _, fields := emitCtor(typeName, "", map[string]interface{}{})
	return fields
}
