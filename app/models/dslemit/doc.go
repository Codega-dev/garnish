// Package dslemit converts a models.Document's UML tables into schema DSL
// text — the input format of the codegen generation backend (the nested
// example.com/garnish/codegen module). It is the inverse of that module's
// DSL parser.
//
// garnish must not import the codegen module (it carries Linux-only build
// dependencies), so the two sides are kept in sync through the DSL grammar
// reference and a shared example corpus, not a code dependency.
//
// **invariant:** Emit is pure and deterministic — the same Document yields
// byte-identical DSL text on every call.
package dslemit
