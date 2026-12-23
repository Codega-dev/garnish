// Package structtag reads the value of a key in a conventional Go struct
// tag (the text between the backticks of a struct field tag).
//
// It exists so that code which parses Go source with go/parser and reads
// field tags does not need to import reflect for reflect.StructTag.Get.
//
// **invariant:** Get(tag, key) returns exactly what
// reflect.StructTag(tag).Get(key) returns, for every tag and key,
// including escaped quoted values and malformed tags.
package structtag
