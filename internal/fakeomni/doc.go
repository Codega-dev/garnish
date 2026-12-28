// Package fakeomni is the git plugin of an omni server for tests: the
// /plugin/git.* calls app/projectsync makes, over HTTP, on a repository in memory.
// It knows commits, drafts and merges as far as those calls show them. Two sides that
// changed one file always conflict in it, where git would try to merge the lines. Files that
// were moved are followed as git does it (Merge).
//
// **invariant:** a write is refused as stale unless it names the version it replaces,
// as the real plugin does, so a client that would overwrite others' work fails here too.
package fakeomni
