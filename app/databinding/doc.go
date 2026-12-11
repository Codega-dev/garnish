// Package databinding is garnish's Phase 4 binding runtime: it makes a data
// query reactive to other widgets' values. Given a source whose filter is
// settable (gqlsource.Source for rows, gqlsource.AggregateSource for a
// scalar) and a set of FilterBindings — each tying one filter key to a live
// operand (a constant, or a widget value with a change subscription) — it
// rebuilds the filter whenever an operand changes and pushes it through, so
// the bound widget updates. A value-binding additionally fetches the scalar
// result and writes it into a sink (e.g. a Label).
//
// The runtime is reflection-free: it never inspects widget types. The
// emitted page code supplies typed Read / Subscribe / Set closures (generated
// from the catalog's BindOutput / BindInput metadata), and this package only
// calls them. That keeps glimmer generic and the binding TinyGo/wasm-safe.
//
// **invariant:** every operand a binding reads goes through buildFilter,
// which applies that operand's EmptyPolicy before the value reaches the
// source — the source never sees an operand the policy meant to drop or skip.
// **invariant:** apply is non-reentrant per Binding: a SetFilter that
// re-enters the same binding (a self-cascade) is dropped, breaking the
// tightest reload loop. Cross-binding cycles are rejected at author time.
package databinding
