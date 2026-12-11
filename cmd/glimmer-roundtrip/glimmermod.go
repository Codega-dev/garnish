package main

import (
	"os"
	"path/filepath"
	"runtime/debug"
)

// glimmerModulePath is the module path of the glimmer dependency this command
// reads and checks against.
const glimmerModulePath = "github.com/ricochet2200/glimmer"

// glimmerFromBuildInfo returns the replace directory of the glimmer
// dependency as recorded in this binary's build info: the glimmer source this
// binary was compiled against.
//
// Why build info and not `go list -m`: a consumer gate (mci) runs
// `go test -modfile=<temp>` with the glimmer replace pointing at a plan's
// worktree, and passes -modfile as an argument, never through GOFLAGS, so a
// child go command started from the test never sees it and reads the
// checkout's real go.mod instead. The build info is the only record of the
// glimmer the registry was actually compiled from.
//
// absolute reports whether the recorded replace path was absolute (a gate
// modfile or an author's absolute replace); when it is, dir is that path and
// ok means the directory exists. When it is relative (the checked-in
// `../glimmer`), dir is returned as recorded, relative to the main module's
// root, for the caller to resolve. ok is false when the binary carries no
// build info, no glimmer dependency, or no replace for it.
func glimmerFromBuildInfo() (dir string, absolute bool, ok bool) {
	bi, found := debug.ReadBuildInfo()
	if !found {
		return "", false, false
	}
	for _, dep := range bi.Deps {
		if dep.Path != glimmerModulePath || dep.Replace == nil || dep.Replace.Path == "" {
			continue
		}
		p := dep.Replace.Path
		if !filepath.IsAbs(p) {
			return p, false, true
		}
		if fi, err := os.Stat(p); err != nil || !fi.IsDir() {
			return p, true, false
		}
		return p, true, true
	}
	return "", false, false
}
