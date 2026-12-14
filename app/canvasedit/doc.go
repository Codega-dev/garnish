// Package canvasedit defines the typed edit list the canvas (and, later,
// other surfaces) apply as one undo step, and the ladder rules that decide
// how an edit is carried out.
//
// **invariant:** an edit is fulfilled only by things that already exist (a
// catalog widget, then a variant, then a declared field); a set of field
// values that equals an existing variant becomes that variant; and a look no
// variant has is refused rather than written as a one-off style override.
package canvasedit
