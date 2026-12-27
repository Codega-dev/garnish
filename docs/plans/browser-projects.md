# Projects in the browser build

Status: built (2026-12-26); not yet tried by people

The desktop build opens a project from a folder on disk. The browser build has
no disk. This plan gives it one: an in-memory file system holding a copy of a
project folder from the omni server's git repository, kept in the browser's own
storage, with every change sent back to a draft. Code that opens, scans, edits
and saves a project keeps calling `os.*` and does not know the difference.

    designer, explorer, scanners ── os.* ──┐
                                           │  desktop: the real disk
                                           │  browser: web/projectfs.js (memory + IndexedDB)
                                           ▼
                              app/projectsync  (plain Go over os.* and a Remote)
                                           ▼
                              git plugin: git.ls, git.read_many, git.commit, git.publish

## 1. The file system: `web/projectfs.js` and `app/projectfs`

- Defines `globalThis.fs`, `process` and `path` before `wasm_exec.js` loads.
  Every call answers **synchronously** inside its callback, so an `os.*` call
  made inside a `js.FuncOf` callback cannot hang. Errors always carry a code
  that Go's `mapJSError` knows.
- Layout: `/repo` (the project's repository), `/home` (HOME: session and
  settings files), `/tmp` (memory only). `cwd` starts at `/repo`; `chdir` works.
- `/home` and `/repo` persist in IndexedDB. A change is queued at once and
  written in order, in batches; one batch is one transaction, so a sync state
  file never gets ahead of the files it describes.
- `/home` is ready before `go.run`. `/repo` is mounted later by Go, under the
  signed-in user's id, so one person never sees or sends another's files.
- Only one tab holds the repository (Web Locks). A second tab is told so.
- `mtimeMs` strictly increases on every change to a file.
- `app/projectfs` is the Go face: `Supported()`, `Mount(ctx, userID)`,
  `Unmount`, `Erase`, `OnChange(fn) stop`, `Pending() bool` (not yet in
  IndexedDB), `SetUnsent(bool)`. On native builds `Supported()` is false and
  nothing else does anything.
- `beforeunload` warns only while something is not in IndexedDB yet.

## 2. The sync engine: `app/projectsync`

Build-neutral Go: a folder on any file system, a `Remote`, a state file outside
the folder. Its tests run on a real temporary folder.

- State: draft id (`""` = the main version), project prefix, head, and per file
  the `base` version (git blob id) and whether it was too large to load.
- A file has changed when its blob id differs from its base. Size and mtime
  decide whether to hash again.
- **Open:** `git.ls` for the project's folder, plus `go.mod`, `go.sum` and
  `.gitignore` in the folders above it; fetch what differs with `git.read_many`; keep every unsent
  local change. Files over the size limit are listed, not loaded, and their
  absence is never a deletion.
- **Send:** about 1.5 s after the last change, all changed files as one
  `git.commit` with each file's base. Without a draft, the first commit makes
  one. Nothing is sent when nothing differs, so looking makes no draft.
- **Stale:** fetch the server's version and the base, merge with
  `editors.Merge3`, write the result, send again. A clash, a binary file, a
  delete against an edit, or a merged `.go` file that no longer parses is a
  conflict: that file is not sent until the person picks mine or theirs for it,
  the others are, and Publish waits.
- **Pull:** at open, when the window gets focus, and every minute while visible.
  A file the app holds unsaved edits for (`Busy(path)`) is left alone with its
  old base; its save then takes the stale path and merges.
- **Publish:** send, then `git.publish` at the known head. A conflict with the
  main version is merged the same way through `git.commit`'s `merge_trunk`,
  then published again.
- **Failures:** offline retries with backoff; not allowed says so and keeps the
  changes in the browser; a draft that is gone keeps the changes and starts a
  new draft on the next send. If somebody discarded it and nothing here was
  unsent, that send waits for the person's next edit. A change is dropped only when the person asks.

How it came out, and what the app has to supply, is in the package's godoc and
in [project sync](../kb/pages/project-sync.md).

**invariant:** no path through the engine loses a local change without the
person choosing so; every write to the server names the version it replaces.

## 3. In the app

`app/serverproject` (whose copy, which project, what to tell) and `ServerProject` in
`pages`. How it works is in [projects on the server](../kb/pages/server-projects.md).

- Open Project lists the projects in the server's repository (a folder with a
  `garnish.json`) and the drafts. New Project makes a folder there.
- A status beside the project's name says: saved to draft X, sending, N changes
  waiting (offline), or conflict; its menu has Publish, Discard draft and Switch
  version, and shows the files that wait or clash.
- After the engine changes files, clean open tabs reload; tabs with unsaved
  edits are `Busy`.
- The process changes directory to the project's root when a project opens.
- The browser never follows a project's `configs/server.json`: it stays on the
  server that served it, the only one its page may call.
- Opening a project writes no `garnish.json` in the browser.
- What needs a process (Preview, builds, vet) says that it needs the desktop app,
  or is not offered.

It differs from what was planned:

- The engine alone does not make a page's files one save. The Designer saves inside
  `Engine.Exclusive`, and a commit takes all files of such a save or none.
- A save compares with what the tab was loaded from, and merges itself. `Busy` alone left
  an instant in which a save took back what others wrote.
- A sign-in can end without a question: the server answers 401, or another tab signs out.
  Edits that are in no file are then kept in the person's copy, and come back as
  edits. The shell stays on a 401; the desktop builds a new one.
- Only canvas tabs show files of the project. The Files page edits the server's
  page store, as it did, so there are no code editor tabs to reload.
