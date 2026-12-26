package projectsync

import (
	"context"
	"encoding/json"
	"path"
	"sort"
	"strings"
	"time"
)

// projectMarker is the file that makes a folder a project.
const projectMarker = "garnish.json"

// Project is a project folder in the server's repository.
type Project struct {
	Folder string // repository path; "" is the repository's root
	Name   string // garnish.json's name, else the folder's
}

// Draft is a set of changes that is not published yet.
type Draft struct {
	ID      string // what Config.Draft and SwitchDraft take
	Name    string // the first line of what it was started with; may be ""
	Creator string // e-mail address or name; may be ""
	Updated time.Time
	Commits int // commits the main version does not have
}

// Projects lists the project folders of a draft ("" = the main version), by
// folder. It blocks on the server.
//
// **On error:** a Remote error; ErrTooOld here means no project can be opened
// from this server.
func Projects(ctx context.Context, r Remote, draft string) ([]Project, error) {
	l, err := r.List(ctx, draft, "")
	if err != nil {
		return nil, err
	}
	version := map[string]string{} // by folder
	var ask []string
	seen := map[string]bool{}
	for _, f := range l.Files {
		if path.Base(f.Path) != projectMarker || unsafePath(f.Path) != "" {
			continue
		}
		version[folderOf(f.Path)] = f.Version
		if !seen[f.Version] {
			seen[f.Version] = true
			ask = append(ask, f.Version)
		}
	}
	markers := map[string][]byte{}
	err = readAll(ctx, r, ask, func(c Contents) error {
		for v, b := range c.Files {
			markers[v] = b
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	ps := make([]Project, 0, len(version))
	for folder, v := range version {
		var m struct {
			Name string `json:"name"`
		}
		_ = json.Unmarshal(markers[v], &m) // a damaged marker only costs the name
		if m.Name = strings.TrimSpace(m.Name); m.Name == "" {
			m.Name = path.Base(folder)
			if folder == "" {
				m.Name = "Project"
			}
		}
		ps = append(ps, Project{Folder: folder, Name: m.Name})
	}
	sort.Slice(ps, func(i, j int) bool { return ps[i].Folder < ps[j].Folder })
	return ps, nil
}

// Drafts lists the server's drafts, the latest changed first. It blocks on the
// server.
func Drafts(ctx context.Context, r Remote) ([]Draft, error) {
	ds, err := r.Drafts(ctx)
	if err != nil {
		return nil, err
	}
	sort.SliceStable(ds, func(i, j int) bool { return ds[i].Updated.After(ds[j].Updated) })
	return ds, nil
}

// folderOf is the folder a repository path is in, "" for the root.
func folderOf(p string) string {
	if d := path.Dir(p); d != "." {
		return d
	}
	return ""
}

// readBatch is how many versions one ReadMany asks for.
const readBatch = 1000

// readAll reads versions in as many calls as it takes and hands each answer to
// got.
//
// **On error:** the Remote's error, got's, or ErrOffline when the server makes
// no progress.
func readAll(ctx context.Context, r Remote, versions []string, got func(Contents) error) error {
	for len(versions) > 0 {
		n := min(len(versions), readBatch)
		c, err := r.ReadMany(ctx, versions[:n])
		if err != nil {
			return err
		}
		if len(c.Rest) >= n {
			return &RemoteError{Op: "git.read_many", Kind: ErrOffline, Message: "the server sends no files"}
		}
		if err := got(c); err != nil {
			return err
		}
		versions = append(append([]string(nil), c.Rest...), versions[n:]...)
	}
	return nil
}
