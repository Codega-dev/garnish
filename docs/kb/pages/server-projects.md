# garnish / pages / projects on the server

How a person works on a [project](project.md) in the browser build. The project is a
folder of the git repository on the omni server that served the page. The browser holds a
copy of it, in [projectfs](projectfs.md), and [project sync](project-sync.md) keeps the
copy level with a draft. The desktop build has none of this: a project there is a folder
on the disk.

<!-- Repo-side source for the server page garnish/pages/server-projects.md.
     Edit HERE and push with kbupload. -->

## Who does what

| Package | Does |
|---|---|
| `app/serverproject` | `Host`: whose copy is open, which project of it, its engine, and `State`, whose `Line` is what the person is told. No user interface. |
| `pages/server_project.go` | `ServerProject`: the button beside the project's name with its menu, and the dialogs. The shell has one in the browser build, else nil. |
| `pages/designer_files.go` | what the Designer does because files change under its tabs: merge a save, reload a tab. |
| `internal/fakeomni` | the git plugin in memory, for tests. |

`MainPage.Update` calls `ServerProject.frame`, which looks at the sign-in, takes the
Host's news and runs what goroutines posted. What waits for the server or the browser's
storage never runs on the UI goroutine: there the page would hang.

## From sign-in to sign-out

- **Sign-in.** The person's id decides whose copy is mounted. It is remembered beside a
  hash of the sign-in, so the copy also opens without a connection. Then the last project
  opens, on the draft it was on, with the document and the page of its session entry. A
  link to a page wins over that page, and so does a page the person has gone to
  meanwhile.
- **Another tab has the copy.** The button says so, and its menu has *Try again*. It is
  also tried every half minute and when the window gets the focus.
- **Sign-out**, in the bar's menu or in Settings, asks about unsaved tabs, sends what
  waits and puts the copy away. When the server has everything the copy is erased.
  Otherwise it is kept in this browser and a note says how many changes wait there. When
  the browser cannot keep it, the person is asked before it is lost.

## Opening

*Open project* lists the folders with a `garnish.json`, of the main version or of a draft.
*New project…* asks for a folder name; the scaffold is the desktop's.

- The process works in the project's folder while it is open (`os.Getwd` is its root),
  because the palettes and several pickers read the project from there.
- Opening writes nothing, not even a missing `garnish.json`. The first save makes a draft.
- The server that a project names in its `configs/` folder is ignored: the page can only call its own server.
- File pickers offer the project's folder only.

## Saving

A save writes the page, the models beside it and the folder's variants. `tabFiles.save`
does that as one step for the engine (`Host.Exclusive`), so a commit never holds half of
it. The Designer remembers what each tab was loaded from. If the files are others by then,
the save merges, and shows the result in the tab. When it cannot merge it writes nothing,
the tab keeps its edits, and the dialog about files shows both sides.

**invariant:** a save never takes back what somebody else wrote, unless the person chose
*Keep mine*.

When the engine changed files, tabs without edits load them again. Tabs with edits are
`Busy`: the engine leaves their files alone, and the save merges.

The button says *Not saved yet* while a tab has edits that are in no file, and closing the
browser tab then asks first. What is saved is safe in the browser, sent or not.

## Settling files

The dialog *Files* lists what is not simply on the server: conflicts, files that vanished
in numbers, files the server does not take, waiting ones, and ones that were not loaded.
A conflict has *Keep mine* and *Use theirs*, with the changes of each side.

## What needs the desktop app

Preview, the `go build` button, `go vet` and the project's own dev server start programs.
Preview says that it needs the desktop app; the others are not offered. The *Files* page
shows the server's page store, as before, and not the project's folder.
