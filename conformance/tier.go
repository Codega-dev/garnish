package conformance

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// glimmerModulePath is the Go module path of the framework repo. A validated
// directory inside this module gets the Framework drawing policy; everything
// else gets the aggressive Consumer default.
const glimmerModulePath = "github.com/ricochet2200/glimmer"

// TierForDir selects the drawing-policy tier for a validated directory by
// module membership: Framework when dir sits inside the glimmer module (the
// drawing layer may paint through render primitives), Consumer everywhere
// else. The module is located by walking up for go.mod, so no checkout
// layout is assumed. Anything unresolvable — no go.mod, unreadable file —
// gets the aggressive Consumer default: an unknown tree is never
// under-checked.
func TierForDir(dir string) Tier {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return Consumer
	}
	cur := abs
	for {
		mod, err := modulePath(filepath.Join(cur, "go.mod"))
		if err == nil {
			if mod == glimmerModulePath {
				return Framework
			}
			return Consumer
		}
		// A go.mod that exists but won't resolve is a boundary all the
		// same: the tree is unknown, so stop here instead of attributing
		// the directory to a parent module.
		if !errors.Is(err, fs.ErrNotExist) {
			return Consumer
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return Consumer
		}
		cur = parent
	}
}

// modulePath reads the module path out of go.mod bytes: the `module <path>`
// directive. It reports an error when the file has none (or cannot be read,
// which the caller treats the same way — unresolvable means Consumer).
func modulePath(gomod string) (string, error) {
	data, err := os.ReadFile(gomod)
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == "module" {
			return fields[1], nil
		}
	}
	return "", errors.New("go.mod has no module directive")
}
