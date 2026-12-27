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
| `pages/designer_edits.go` | takes edits that are in no file out of their tabs, and brings them back. |
| `internal/fakeomni` | the git plugin in memory, for tests. |

## What the server needs

For whoever runs the omni server:

- omni with commit `9673fb1` (December 2026) or later. Its git plugin has `git.contains`
  and checks `expect_head` in `git.worktrees.delete`. With an older one projects open,
  save and publish, but discarding a draft is refused, because that plugin would delete
  whatever somebody else has added meanwhile.
- The role `git_reader` to open projects, `git_writer` to save, publish and discard.
- After an update of omni, a group's git roles may still be the ones from before. People
  are then refused what is new (403, "Your account may not do this"), discarding for
  example. Enable the git module for the group again; that brings the roles up to date.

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
  the browser cannot keep it, the person is asked before it is lost. The project goes
  from the screen before anything is sent, so nobody edits what would not be sent.

## Edits that are not saved

**invariant:** a tab with edits closes only when they are saved, when the person gave
them up, or when they are kept for that person. Nobody else ever sees them.

The sign-in can end without a question: another tab signs out or signs somebody else in,
or the server answers 401 (`authstate.Fail`). In the first frame that sees it,
`ServerProject.hide` takes the project, its tabs, dialogs and notes from the screen.
Edits go as `serverproject.Edits` into the person's own copy: the files the tab was
loaded from, and what a save would have made of them. They count as changes that only
this browser has, so the copy is kept. They are not saved in the person's name, so they
make no draft.

When the person is back and the project opens, `ServerProject.restore` opens the tabs
again, not saved, on the files they were loaded from. *Undo* leads to the page without the
edits. If somebody changed the page meanwhile, the next save merges, or asks as any save.

| The tab goes because | Its edits |
|---|---|
| the sign-in ended or changed | are kept in the person's copy |
| the browser stores nothing, no save takes the page (two widgets of one name), or another browser tab has the copy | are held in this tab's memory (`ServerProject.held`); a note says so, and closing the browser tab asks first |
| the person closes or switches the project, or signs out | were asked about; what is begun while it closes is held |
| the Host has another project than the Designer | are kept, and wait in their own project |
| its file is deleted, or its draft discarded or published | stay in the open tab |
| the browser tab is closed | the browser asks |

Pages from before the first sign-in belong to whoever signs in. In the browser build a
401 does not replace the shell as on the desktop: the shell shows the sign-in page itself.

A crash of the browser loses edits that were not saved.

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

The tabs of a folder share its variants. Loading one tab leaves the variants alone while
another has edits (`Designer.readPage`).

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
