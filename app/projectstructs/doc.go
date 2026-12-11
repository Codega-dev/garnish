// Package projectstructs scans a project's Go source for top-level
// named struct types and emits new ones on demand. The Data tab uses
// this to enumerate the structs a Tree / Table / List can bind to, and
// to write a fresh struct file under <root>/models/ when the user
// picks "+ Create new …" from the struct autocomplete.
//
// Mirrors projectfuncs / projectmethods in scope: a one-shot
// filesystem walk skipping vendor/, hidden directories, and *_test.go.
// Binding metadata (which Tree column a field is bound to, which cell
// widget displays it) lives on each field's struct tags:
//
//   - `garnish:"column=<header>,display=<widgetName>"` carries the
//     designer-time picks.
//   - `validate:"..."` is forwarded verbatim to go-playground/validator/v10.
//
// **invariant:** every ProjectStruct's FilePath, when fed to WriteStruct
// with the same Package + Name + Fields, is byte-identical to the
// already-emitted file. Idempotence is what lets the schema-table commit
// path call WriteStruct on every edit without churning the tree.
package projectstructs
