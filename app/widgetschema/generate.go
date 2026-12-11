// Package widgetschema holds the typed property registry for every glimmer
// widget the inspector knows about. The registry is generated; the manual
// half is just this package doc and the go:generate directive below.
//
// Regenerate after a glimmer widget gains, renames, or removes a config
// field:
//
//	go generate ./app/widgetschema/...
//
// CI runs `go generate ./...` then fails on any working-tree diff, so
// drift between the registry and glimmer's actual widget structs is
// caught before merge.
package widgetschema

//go:generate go run ../../cmd/genwidgetschema -out widgetschema_gen.go
