# garnish / pages / projectfs

`web/projectfs.js` is the browser build's file system, and `app/projectfs` its Go side.
With it `os.ReadFile`, `os.Rename`, `filepath.WalkDir` and the rest work in a page, so
code that reads and writes a [project](project.md) is the same as on the desktop.

<!-- Repo-side source for the server page garnish/pages/projectfs.md.
     Edit HERE and push with kbupload. -->

## The folders

| Folder | Holds | Kept |
|---|---|---|
| `/home` | `HOME`: session, workflow layout | in IndexedDB, one for the browser; loaded before `main` starts |
| `/repo` | the copy of the server's repository, `projectfs.Root` | in IndexedDB, one per person; empty and read-only until `Mount` |
| `/tmp` | temporary files and the user cache folder | in memory only |

Everything else is read-only (`EROFS`), so that no write seems to succeed where nobody
would find it again. The working directory starts at `/repo`. Settings, the API key and
the theme are in localStorage as before.

## Using it

```go
err := projectfs.Mount(ctx, userID) // on a goroutine, never the UI's
switch {
case errors.Is(err, projectfs.ErrOtherTab): // another tab has the repository
case err != nil: // nothing is mounted
}
stop := projectfs.OnChange(func() { /* something below projectfs.Root changed */ })
```

- `Mount`, `Unmount` and `Erase` wait for the browser. On the UI goroutine or in a
  `js.FuncOf` callback the page would hang. `os` calls never wait and are fine there.
- One person's repository is mounted at a time: `Unmount` before another's `Mount`.
  `Unmount` stores everything first, and fails without losing anything when it cannot.
- `Pending`, `Persistent` and `LastError` say how storing goes, and `OnStatus` when
  that may have changed.
- `Swap` replaces or removes a file only if it is still the one that was looked at, in
  one step. With `os` calls another goroutine could write in between.
- `SetUnsaved` says that the app holds edits that are in no file yet; closing the tab then
  asks first.
- On the desktop, and in a page without the script, `Supported` is false.

## What it promises

- A change is in memory at once and in IndexedDB a moment later. One transaction
  stores all files as they are at one moment, so after a crash no file is ahead of
  another that was written before it.
- What the browser refuses to store, for example because its storage is full, stays
  pending and is tried again, at most half a minute later.
- Closing the tab while something is pending makes the browser ask first. If the tab
  dies all the same, the changes since the last completed transaction are lost.
- A file's modification time gets later with every change, even within a millisecond.

- `Mount` gives out a stored copy or fails. When the browser has IndexedDB and the copy
  cannot be read (it does not answer within 5 s, fails, or a newer version of the app wrote
  it), the error is `ErrUnreadable`: nothing was changed, and trying again may help. An
  empty repository in its place would look like one with nothing to lose.
- `Erase` deletes only what this tab has read.

## Where the browser lacks something

- **No IndexedDB** (some private windows): files are in memory only. `Persistent` is
  false and `LastError` says why. The host tells `SetUnsent` whether the server lacks
  changes; then closing the tab asks first.
- **No Web Locks** (a page that is not served over https or from localhost): two tabs
  could not be kept apart, so the repository is in memory only, in the same way.
  `/home` is kept.
- `/home` is shared by all tabs without a lock. The last one to write a file wins, and
  a tab sees the files of others when it is loaded anew.

There are no links (`ENOSYS`), and permissions are kept but not enforced.

## In another application

Load `projectfs.js` before `wasm_exec.js`, copy `projectfs.env` into `go.env` and await
`projectfs.ready` before `go.run`, as `web/index.html` does. omni serves `.js` files as
never changing, so `scripts/build-webapp.sh` ships it as `projectfs.<hash>.js`.

## Tests

`go test ./app/projectfs` builds the package's tests for the browser and runs them in
Node.js on a small stand-in for IndexedDB; it skips without `node`. The same scenario
(`app/projectfs/testdata/scenario.mjs`) runs in Chromium, with real tabs, reloads and a
full storage, when `PLAYWRIGHT` names the folder of an installed Playwright:

```sh
PLAYWRIGHT=/some/project/node_modules/playwright go test ./app/projectfs
```

`CHROMIUM` names a browser other than the one that version of Playwright wants.
