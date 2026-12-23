// Package themefields lists the exported token fields of glimmer's
// theme.Tokens in declaration order: each field's Go name, its kind
// (colour, int, float or shape) and a typed reader for its value. It is
// generated so a token added to theme.Tokens appears here without a
// hand-maintained list.
//
// **invariant:** Fields names every exported colour, int, float and shape
// field of theme.Tokens exactly once and in declaration order; each reader
// returns that field's value for its kind and reports false otherwise.
package themefields
