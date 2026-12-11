package tickets

import (
	"bytes"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// PluginViews is one plugin's servable cards and pages: its configured
// name plus one entry per <kind>.glimmer.go file that was readable and
// non-empty. Every existing file is treated as a page; cards/ holds
// future repeatable row templates.
type PluginViews struct {
	Plugin string
	Kinds  []KindDoc
}

// LoadDirs reads plugin folders: one directory per plugin holding
// one <kind>.glimmer.go file per ticket kind it renders — a real glimmer
// file, identical to the files garnish designs. The layout keeps cards/
// (repeatable pure-composition units, including per-kind faces) and
// pages/ (the plugin's at-most-one full view) side by side; the
// directory root reads alongside them. When the same kind appears in
// more than one spot, pages/ wins, then cards/, then the root. Go
// sources are stored raw
// (Source) for the pages layer to parse with goread.ParseSource against
// its catalog registry; the typed view is derived at parse time
// (resolveKindDoc), so the loader only rejects unreadable or empty files
// here. It returns the servable cards and pages per plugin plus per-file
// rejection reasons; invalid files never register, so a bad file renders
// the base page instead of rendering wrong. Plugin files carry a single
// doc — there are no per-state variants on disk.
func LoadDirs(dirs map[string]string) (plugins []PluginViews, rejected map[string][]string) {
	rejected = map[string][]string{}
	names := make([]string, 0, len(dirs))
	for plugin := range dirs {
		names = append(names, plugin)
	}
	sort.Strings(names)
	for _, plugin := range names {
		dir := dirs[plugin]
		// Source locations in precedence order: root first so
		// cards/ overwrites it and pages/ overwrites both.
		type source struct {
			dir  string
			file string
		}
		var names []source
		seenDir := map[string]bool{}
		collect := func(sourceDir string) {
			entries, err := os.ReadDir(sourceDir)
			if err != nil {
				return
			}
			var files []string
			for _, e := range entries {
				if e.IsDir() {
					continue
				}
				if _, ok := ViewFileKind(e.Name()); !ok {
					continue
				}
				files = append(files, e.Name())
			}
			sort.Strings(files)
			for _, file := range files {
				// De-duplicate within one source dir; across dirs the
				// merge below lets later (higher-precedence) dirs win.
				key := sourceDir + "\x00" + file
				if seenDir[key] {
					continue
				}
				seenDir[key] = true
				names = append(names, source{dir: sourceDir, file: file})
			}
		}
		if _, err := os.Stat(dir); err != nil {
			rejected[plugin] = []string{"unreadable dir: " + err.Error()}
			continue
		}
		collect(dir)
		collect(filepath.Join(dir, "cards"))
		collect(filepath.Join(dir, "pages"))
		merged := map[string]*KindDoc{}
		order := []string{}
		for _, src := range names {
			kind, ok := ViewFileKind(src.file)
			if !ok {
				continue
			}
			key := plugin + "/" + kind
			raw, err := os.ReadFile(filepath.Join(src.dir, src.file))
			if err != nil {
				rejected[key] = []string{"unreadable file: " + err.Error()}
				continue
			}
			if len(bytes.TrimSpace(raw)) == 0 {
				rejected[key] = []string{"empty Go source"}
				continue
			}
			kd := merged[kind]
			if kd == nil {
				kd = &KindDoc{Kind: kind}
				merged[kind] = kd
				order = append(order, kind)
			}
			kd.Source = string(raw)
		}
		sort.Strings(order)
		var kinds []KindDoc
		for _, kind := range order {
			kinds = append(kinds, *merged[kind])
		}
		if len(kinds) > 0 {
			plugins = append(plugins, PluginViews{Plugin: plugin, Kinds: kinds})
		}
	}
	sort.Slice(plugins, func(i, j int) bool { return plugins[i].Plugin < plugins[j].Plugin })
	return plugins, rejected
}

// ViewFileKind splits a card/page filename into its kind slug: a
// <kind>.glimmer.go file is a card or a page (legacy name kept so the
// frozen pages/ callers keep compiling); anything else is not.
func ViewFileKind(name string) (string, bool) {
	if kind, ok := strings.CutSuffix(name, ".glimmer.go"); ok {
		return kind, kind != ""
	}
	return "", false
}
