package projectsync

import (
	"crypto/sha1" //nolint:gosec // git object ids are SHA-1; this is not a security use
	"encoding/hex"
	"fmt"
	"path"
	"path/filepath"
	"strings"
)

// Version is the version of a file's bytes: the git blob id, which is what the
// server calls a version. Equal bytes have equal versions; "" (no file) is
// never the version of bytes.
func Version(b []byte) string {
	h := sha1.New() //nolint:gosec // see import
	fmt.Fprintf(h, "blob %d\x00", len(b))
	h.Write(b)
	return hex.EncodeToString(h.Sum(nil))
}

// unsafePath says why a path the server names must not become a path on this
// disk, "" when it may. The server is trusted to hold people's work, not to say
// where on this machine it goes.
func unsafePath(p string) string {
	switch {
	case p == "" || strings.HasPrefix(p, "/") || path.Clean(p) != p || !filepath.IsLocal(filepath.FromSlash(p)):
		return "the path leads out of the folder"
	case strings.ContainsRune(p, '\\'):
		return "the name has a backslash"
	}
	for _, r := range p {
		if r < 0x20 || r == 0x7f {
			return "the name has a control character"
		}
	}
	for _, seg := range strings.Split(p, "/") {
		// .git, and the names some file systems take for it.
		switch strings.ToLower(strings.TrimRight(seg, ". ")) {
		case ".git", "git~1", "":
			return "the name is reserved"
		}
	}
	return ""
}

// tempPrefix starts the names of this package's own temporary files.
const tempPrefix = ".projectsync-"

// markerName is the file in Config.Root that holds state.Folder.
const markerName = tempPrefix + "folder"

// neverSynced reports whether a file or folder of this name is never sent,
// fetched or removed: git's own folder and what programs leave behind while
// they write. The prefixes are those of the packages that write into a project
// (app/atomicfile, app/models/modelemit).
func neverSynced(name string) bool {
	switch strings.ToLower(name) {
	case ".git", ".ds_store":
		return true
	}
	for _, p := range []string{tempPrefix, ".atomicfile-", ".modelemit-"} {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	// app/templateseeds writes seed-<digits>.json and renames it.
	if d, ok := strings.CutPrefix(name, "seed-"); ok {
		if d, ok = strings.CutSuffix(d, ".json"); ok && d != "" && strings.Trim(d, "0123456789") == "" {
			return true
		}
	}
	return false
}

// neverSyncedPath is neverSynced for any part of p.
func neverSyncedPath(p string) bool {
	for _, seg := range strings.Split(p, "/") {
		if neverSynced(seg) {
			return true
		}
	}
	return false
}

// scope is the part of the repository a project needs: its folder, and from
// the folders above it the files that rule over it.
type scope struct{ project string }

// aboveNames are the files a project needs from the folders above its own: the
// Go module it is in, and what git ignores.
var aboveNames = []string{"go.mod", "go.sum", ".gitignore"}

// above lists the folders above the project, the root ("") first.
func (s scope) above() []string {
	if s.project == "" {
		return nil
	}
	out := []string{""}
	for i, r := range s.project {
		if r == '/' {
			out = append(out, s.project[:i])
		}
	}
	return out
}

// abovePaths lists every path the scope has outside the project's folder.
func (s scope) abovePaths() []string {
	var out []string
	for _, d := range s.above() {
		for _, n := range aboveNames {
			out = append(out, path.Join(d, n))
		}
	}
	return out
}

// has reports whether p belongs to the project.
func (s scope) has(p string) bool {
	if s.project == "" || strings.HasPrefix(p, s.project+"/") {
		return true
	}
	for _, a := range s.abovePaths() {
		if p == a {
			return true
		}
	}
	return false
}

// prefixes are the List prefixes that together cover the scope, the smallest
// answer first.
func (s scope) prefixes() []string {
	if s.project == "" {
		return []string{""}
	}
	var out []string
	for _, d := range s.above() {
		out = append(out, path.Join(d, "go."), path.Join(d, ".gitignore"))
	}
	return append(out, s.project+"/")
}

// caseClashes returns the paths that a file system which does not tell upper
// from lower case cannot hold beside the paths before them: the same name in
// another case, or a folder on the way to them.
func caseClashes(paths []string) map[string]bool {
	spelled := map[string]string{}
	out := map[string]bool{}
	for _, p := range paths {
		clash := false
		for i := 0; i <= len(p); i++ {
			if i < len(p) && p[i] != '/' {
				continue
			}
			key := strings.ToLower(p[:i])
			if have, ok := spelled[key]; ok && have != p[:i] {
				clash = true
				break
			}
		}
		if clash {
			out[p] = true
			continue
		}
		for i := 0; i <= len(p); i++ {
			if i == len(p) || p[i] == '/' {
				spelled[strings.ToLower(p[:i])] = p[:i]
			}
		}
	}
	return out
}
