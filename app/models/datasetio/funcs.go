package datasetio

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"example.com/garnish/app/databinding"
	"example.com/garnish/app/models"
	"example.com/garnish/app/server/gqlsource"
)

// FuncDef describes one pure value function the binding layer may call: a
// formatted title from several columns, a label from an id. Registration is
// explicit (like catalog.Register and DeclareRecordInput) — no reflection:
// a funcs table the designer reads and the emitter resolves.
//
// A definition is callable for a widget input when Returns equals the
// input's type exactly. The function owns its return type, so the emitter
// passes the result straight to the setter; arg columns are coerced with
// the same recordCoercer every column binding uses.
//
// Where registrations live (the catalog — keep this list current when
// adding one; no test pins the global set because inits link per binary
// and resetFuncs clears it between tests, so this comment is the source
// of truth):
//
//   - explicit init registrations in the owning package: "objectiveValueText"
//     (app/views/objective.go, card value labels), "pluginCardTitle"
//     (pages/plugins.go, plugin card titles);
//   - per-page scan: Designer.syncValueFuncs publishes the open page's own
//     pure scalar helpers on every wizard open, so authors' helpers appear
//     without touching this package. Scanned names never override explicit
//     ones.
//
// Scope rule: FuncDef is synchronous and row-local — formatting, labels,
// coercions. Anything needing a network round trip, another table, or the
// clock belongs on a glimmer ComputedCache behind an async resolver, not
// here: Call runs inline on the binding path and must never block.
type FuncDef struct {
	// Name is the registry key, e.g. "configCardTitle".
	Name string
	// Args are the Go types of the row-column args in order, e.g.
	// ["string","string","bool"]. Each must be coercible.
	Args []string
	// Returns is the Go type produced, e.g. "string".
	Returns string
	// GoName is the emitted call target without receiver, e.g.
	// "configCardTitle".
	GoName string
	// Recv marks a page-receiver method ("page", resolved to the bind
	// context's RecvVar at emit) versus a package-level function ("").
	Recv string
	// RecvType is the declared receiver type for methods ("" for package
	// functions). Emit rejects a method whose receiver isn't the page
	// being written — a Variants helper must not emit as p.Helper on a
	// Plugins page. Empty page type (headless/test emit) skips the check.
	RecvType string
	// Call is the optional runtime invoker: the same function as GoName,
	// as a value, so previews and dialogs can evaluate the call without
	// generated code. Args arrive coerced to Args types; the result feeds
	// string formatting. Nil skips evaluation (emit still works) —
	// registration never requires it.
	Call func(args []any) (any, error)
}

var funcRegistry = map[string]FuncDef{}

// RegisterFunc publishes a value function to the binding layer. A duplicate
// name keeps the first registration — init order across files is not
// guaranteed, so last-write would be nondeterministic. Invalid definitions
// (empty name, uncoercible arg, empty return) are ignored rather than
// panicking: registration runs from init, where a panic would take down
// the whole designer over one bad entry.
func RegisterFunc(def FuncDef) {
	if def.Name == "" || def.GoName == "" || def.Returns == "" {
		return
	}
	for _, a := range def.Args {
		if _, err := recordCoercer(a); err != nil {
			return
		}
	}
	if _, seen := funcRegistry[def.Name]; seen {
		return
	}
	funcRegistry[def.Name] = def
}

// LookupFunc returns the definition for name, or nil when unregistered.
func LookupFunc(name string) *FuncDef {
	if d, ok := funcRegistry[name]; ok {
		d := d
		return &d
	}
	return nil
}

// MatchingFuncs lists the registered functions producing returnsType, in
// name order — the dialog offering for a widget input of that type. A new
// registration appears in both dialogs' mapping steps with no dialog code.
func MatchingFuncs(returnsType string) []FuncDef {
	var out []FuncDef
	for _, d := range funcRegistry {
		if d.Returns == returnsType {
			out = append(out, d)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// resetFuncs clears the registry. Tests only — production registrations
// accumulate from init and are never withdrawn.
func resetFuncs() { funcRegistry = map[string]FuncDef{} }

// InvokeCall evaluates a stored call against a decoded row: each arg column
// resolves via RecordValue and coerces to the declared arg type, then the
// definition's runtime invoker runs. It mirrors what the emitted binding
// computes, for previews and dialogs that have rows but no generated code.
// Errors on unknown functions, arity mismatch, or invoker-less definitions
// — evaluation is best-effort display, never load-bearing.
func InvokeCall(call *models.FuncCall, record map[string]any) (any, error) {
	if call == nil {
		return nil, fmt.Errorf("no call")
	}
	def := LookupFunc(call.Func)
	if def == nil {
		return nil, fmt.Errorf("unknown value function %q", call.Func)
	}
	if def.Call == nil {
		return nil, fmt.Errorf("value function %q has no runtime invoker", call.Func)
	}
	if len(call.Args) != len(def.Args) {
		return nil, fmt.Errorf("value function %q takes %d args, bound %d",
			call.Func, len(def.Args), len(call.Args))
	}
	args := make([]any, len(call.Args))
	for i, col := range call.Args {
		coerced, err := coerceArg(def.Args[i], gqlsource.RecordValue(record, col))
		if err != nil {
			return nil, fmt.Errorf("value function %q arg %d: %w", call.Func, i, err)
		}
		args[i] = coerced
	}
	return def.Call(args)
}

// coerceArg converts one raw column value to the declared arg type — the
// runtime twin of recordCoercer, over the same databinding converters the
// emitted code calls.
func coerceArg(t string, v any) (any, error) {
	switch t {
	case "string":
		return databinding.AsString(v), nil
	case "int":
		return databinding.AsInt(v), nil
	case "float64":
		return databinding.AsFloat(v), nil
	case "bool":
		return databinding.AsBool(v), nil
	}
	return nil, fmt.Errorf("unsupported arg type %q", t)
}

// ValidateFuncCall checks a FuncCall against the widget input it feeds:
// known function, arg count, and exact return-type match. The column side
// (every arg fetched) is the projection's job — ItemFields and the
// extra-fields path carry args alongside bound columns.
func ValidateFuncCall(inputType string, call *models.FuncCall) error {
	return ValidateFuncCallForPage(inputType, call, "")
}

// ValidateFuncCallForPage is ValidateFuncCall plus the receiver check for
// methods: RecvType must be the page being written. Empty pageType skips
// the check (headless emit without a page in scope).
func ValidateFuncCallForPage(inputType string, call *models.FuncCall, pageType string) error {
	if call == nil {
		return nil
	}
	def := LookupFunc(call.Func)
	if def == nil {
		return fmt.Errorf("unknown value function %q", call.Func)
	}
	if def.Recv == "page" && pageType != "" && def.RecvType != "" && def.RecvType != pageType {
		return fmt.Errorf("value function %q belongs to %s, not %s", call.Func, def.RecvType, pageType)
	}
	if len(call.Args) != len(def.Args) {
		return fmt.Errorf("value function %q takes %d args, bound %d",
			call.Func, len(def.Args), len(call.Args))
	}
	for _, a := range call.Args {
		if strings.TrimSpace(a) == "" {
			return fmt.Errorf("value function %q has an empty arg column", call.Func)
		}
	}
	if def.Returns != inputType {
		return fmt.Errorf("value function %q returns %s, but the field takes %s",
			call.Func, def.Returns, inputType)
	}
	return nil
}

// emitFuncCall renders the call expression: the receiver-qualified function
// applied to its arg columns, each read via RecordValue and coerced to the
// declared arg type. recordVar/funcVar is the row variable in scope ("row"
// for record scopes, "r" for item updaters and cell factories).
func emitFuncCall(def *FuncDef, recvVar, rowVar string, args []string) (string, error) {
	ref := def.GoName
	if def.Recv == "page" {
		recv := recvVar
		if recv == "" {
			recv = "recv"
		}
		ref = recv + "." + ref
	}
	coerced := make([]string, len(args))
	for i, col := range args {
		coerce, err := recordCoercer(def.Args[i])
		if err != nil {
			return "", err
		}
		coerced[i] = fmt.Sprintf("%s(gqlsource.RecordValue(%s, %s))",
			coerce, rowVar, strconv.Quote(col))
	}
	return fmt.Sprintf("%s(%s)", ref, strings.Join(coerced, ", ")), nil
}
