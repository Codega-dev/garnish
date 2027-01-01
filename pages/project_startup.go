package pages

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"example.com/garnish/app/session"
)

// ParseStartupProject extracts the startup project spec from argv.
//
// Accepted forms are --project <value>, -project <value>,
// --project=<value>, -project=<value>, and a single positional
// <value> for `garnish <value>`. A flag wins over a positional.
// Unknown flags are ignored so supervision can forward argv
// untouched. Empty means "no override, restore the session".
func ParseStartupProject(args []string) string {
	var flag, positional string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--project" || a == "-project" {
			if i+1 < len(args) {
				i++
				flag = args[i]
			}
			continue
		}
		if v, ok := strings.CutPrefix(a, "--project="); ok {
			flag = v
			continue
		}
		if v, ok := strings.CutPrefix(a, "-project="); ok {
			flag = v
			continue
		}
		if a == "--" {
			if i+1 < len(args) {
				i++
				if positional == "" {
					positional = args[i]
				}
			}
			continue
		}
		if strings.HasPrefix(a, "-") || a == "" {
			continue
		}
		if positional == "" {
			positional = a
		}
	}
	if strings.TrimSpace(flag) != "" {
		return strings.TrimSpace(flag)
	}
	return strings.TrimSpace(positional)
}

// ResolveStartupProject maps a startup spec to a project root directory.
//
// An existing directory (or a file inside one, such as a
// garnish.json or .glimmer.go path) resolves directly. Anything
// else is treated as a project name and matched case-insensitively
// against the projects garnish has already opened: each known root's
// folder name and its garnish.json name. The session state supplies
// the known roots.
func ResolveStartupProject(spec string, saved session.State) (string, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return "", fmt.Errorf("empty project spec")
	}
	if dir, ok := projectDirForPath(spec); ok {
		abs, err := filepath.Abs(dir)
		if err != nil {
			return "", fmt.Errorf("project %q: %v", spec, err)
		}
		if !isProjectDir(abs) {
			return "", fmt.Errorf("not a garnish project: %s", abs)
		}
		return abs, nil
	}
	roots := knownStartupRoots(saved)
	var hits []string
	for _, root := range roots {
		if matchStartupName(spec, root) {
			hits = append(hits, root)
		}
	}
	sort.Strings(hits)
	switch len(hits) {
	case 1:
		return hits[0], nil
	case 0:
		return "", fmt.Errorf("unknown project %q (known: %s)", spec, startupDisplayNames(roots))
	default:
		return "", fmt.Errorf("project %q is ambiguous (%s)", spec, strings.Join(hits, ", "))
	}
}

// projectRestorableDir reports whether dir still exists as a directory.
// Session's ProjectRestorable only answers for the saved project; the
// --project override needs the same answer for any root.
func projectRestorableDir(dir string) bool {
	if dir == "" {
		return false
	}
	info, err := os.Stat(dir)
	return err == nil && info.IsDir()
}

// projectDirForPath reports the project directory for spec when spec names
// an on-disk path: the directory itself, or the owning project when spec
// names a file inside a project (a garnish.json or page path). A file in a
// pages/ subtree resolves to the project root, not the subtree: the walk
// climbs to the nearest ancestor holding garnish.json, falling back to the
// outermost ancestor that still looks like a project for legacy folders.
func projectDirForPath(spec string) (string, bool) {
	st, err := os.Stat(spec)
	if err != nil {
		return "", false
	}
	if st.IsDir() {
		return spec, true
	}
	start := filepath.Dir(spec)
	if dst, err := os.Stat(start); err != nil || !dst.IsDir() {
		return "", false
	}
	curr, err := filepath.Abs(start)
	if err != nil {
		curr = start
	}
	var fallback string
	for {
		if st, err := os.Stat(filepath.Join(curr, projectMarkerName)); err == nil && !st.IsDir() {
			return curr, true
		}
		if isProjectDir(curr) {
			fallback = curr
		}
		parent := filepath.Dir(curr)
		if parent == curr {
			break
		}
		curr = parent
	}
	if fallback != "" {
		return fallback, true
	}
	return start, true
}

// knownStartupRoots lists the deduplicated project roots garnish has
// already opened: the active one plus every per-project entry.
func knownStartupRoots(saved session.State) []string {
	seen := map[string]bool{}
	var out []string
	add := func(p string) {
		if p == "" {
			return
		}
		abs, err := filepath.Abs(p)
		if err != nil {
			abs = filepath.Clean(p)
		}
		if seen[abs] {
			return
		}
		seen[abs] = true
		if st, err := os.Stat(abs); err != nil || !st.IsDir() {
			return
		}
		out = append(out, abs)
	}
	add(saved.Project)
	for root := range saved.Projects {
		if root == "default" {
			continue
		}
		add(root)
	}
	sort.Strings(out)
	return out
}

// matchStartupName reports whether spec names root by folder name,
// marker name, or exact path (all case-insensitive).
func matchStartupName(spec, root string) bool {
	if strings.EqualFold(spec, root) {
		return true
	}
	if strings.EqualFold(spec, filepath.Base(root)) {
		return true
	}
	if name := startupMarkerName(root); name != "" && strings.EqualFold(spec, name) {
		return true
	}
	return false
}

// startupMarkerName reads root's garnish.json name, or "" when the
// marker is missing or unreadable (legacy projects match by folder).
func startupMarkerName(root string) string {
	raw, err := os.ReadFile(filepath.Join(root, projectMarkerName))
	if err != nil {
		return ""
	}
	var m projectMarker
	if err := json.Unmarshal(raw, &m); err != nil {
		return ""
	}
	return strings.TrimSpace(m.Name)
}

// projectName is what a person is shown for the project in dir: its
// garnish.json name, else the folder's. In the browser the folder is a
// generated id, so a folder name alone must not be shown.
func projectName(dir string) string {
	if name := startupMarkerName(dir); name != "" {
		return name
	}
	return filepath.Base(dir)
}

// startupDisplayNames renders roots as `name (dir)` for error hints.
func startupDisplayNames(roots []string) string {
	names := make([]string, 0, len(roots))
	for _, root := range roots {
		if name := startupMarkerName(root); name != "" && !strings.EqualFold(name, filepath.Base(root)) {
			names = append(names, name+" ("+root+")")
			continue
		}
		names = append(names, filepath.Base(root))
	}
	if len(names) == 0 {
		return "none yet"
	}
	return strings.Join(names, ", ")
}
