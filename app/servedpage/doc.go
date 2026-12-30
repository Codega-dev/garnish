// Package servedpage shows a page that somebody else serves: a plugin of the omni
// server, or the server itself. The page is a glimmer file, sent as text by its
// owner's "<owner>.views.describe" (omni's docs/kb/plugins/views.md): Build declares
// the widgets, and a constant whose name ends in Bindings says in JSON where their
// contents come from and what a click does.
//
// It is the reader for an application that is not the designer. garnish's own
// (app/views and cards.GlimmerView) reads the same files into the designer's document
// model, which brings the designer into the program. This one builds the widgets
// straight from glimmer's catalog. TestSameAsTheDesigner holds the two to one tree.
//
// What a page can do:
//
//   - Lists: a Tree filled by a handler of the page's owner, window by window (List).
//     The handler answers rows that are ready to show; see Answer.
//   - Records: a column of a list's answer, or of the row the host sets, in a property
//     of a widget (Record).
//   - Wires: a signal of a widget runs a command (Wire): "refresh" asks every list
//     again, a name without a dot is a command of the host, and one with a dot is a
//     handler of the page's owner.
//   - Arguments, for lists and wires: by name, from a constant, a widget, the clicked
//     row or a parameter of the host (Arg). For a wire, also a file that the person chooses.
//
// What needs more than that is the handler's work: there are no expressions here.
//
// An application says with a Vocabulary which widgets its pages may use. This package
// links those of glimmer's inputs; for one of another package the application imports
// that. A widget, a property or a value that it does not have leaves a gap in the page,
// which View.Gaps lists, and not a page that fails: a server may be newer than the
// application.
//
// **invariant:** nothing in a page is executed. It is parsed, and what is not a
// construction, a property with a literal value or one of the calls listed in read.go
// is left out.
// **invariant:** a page reaches the handlers of its owner and the commands the host
// gave it, and nothing else. Whether the person may call a handler is the server's to
// decide, on every call.
// **invariant:** a page gets a file only from the person, who chooses it each time in the
// host's dialog, and only for a handler of its owner.
// **invariant:** a page gives the person a file only after a press, or after the answer to one.
// **invariant:** no package of the designer is reached from here (garnish's
// conformance test of lean packages).
package servedpage
