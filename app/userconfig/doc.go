// Package userconfig answers where garnish's per-user files live
// (<user-config-dir>/garnish/<name>): the settings, session, workflow-layout
// and theme files. PathFor answers it for another application's.
//
// **invariant:** under `go test`, neither answers a file in the config
// directory the test process started with, so no test reads or writes the
// developer's real files.
package userconfig
