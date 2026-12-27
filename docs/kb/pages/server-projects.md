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
  whatever somebody else has added meanwhile. `git.log` has to be there as well. It is
  asked only after a send that got no answer.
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
- **Another tab has the copy, or the browser cannot read it.** The button says so, and its
  menu has *Try again*. It is also tried every half minute and when the window gets the
  focus. Until then no project opens.
- **Sign-out**, in the bar's menu or in Settings, asks about unsaved tabs, sends what
  waits and puts the copy away. When the server has everything the copy is erased.
  Otherwise it is kept in this browser, and a note says how many changes wait there and
  which files a `.gitignore` excludes: those are never sent, so the copy is all there is.
  When the browser cannot keep it, the person is asked before it is lost. The project goes
  from the screen before anything is sent, so nobody edits what would not be sent.

**invariant:** a copy is erased only when it is mounted and stored and nothing is in it
that the server lacks (`Kept`), or when the person agreed to lose that. One that could not
be read, or that is in memory only, is never erased without a word.

What decides between keeping and erasing is a fresh look at the files of every project
(`Engine.Unsent`, `projectsync.Unsent`), never the last status: that one is old while a
call waits for a server that does not answer. If the look fails, the copy is kept. From that
look on `Host.Exclusive` refuses what the page would still save (`ErrLeaving`). Signing in as
somebody else goes the same way.

**invariant:** what `Host.SignOut` reports as kept is in the browser's storage when it returns
(`Storage.Flush`), and so is the engine's state after each of its calls. `Host.AddEdits` waits
for the same, and `State.Storage` says if the browser stored nothing. The page may go away right after. For anything else, `session.json` in `/home` for
example, call `projectfs.Flush` before a page is loaded again.

## One shell for each sign-in

In the browser build each sign-in token has a shell of its own. When the stored sign-in
is another one (`MainPage.Outdated`), `game.Update` in `cmd/garnish` replaces the whole
`MainPage` in the same frame, before anything is drawn. Nothing that a page, dialog,
stream or list holds of the person before can stay, and a new page needs no code for it.
`MainPage.Successor` builds the next shell; `ServerProject.moveInto` gives it only the
Host, the held edits and the note about the sign-out. The desktop build keeps its shell
and compares tokens where it matters: the account button, the notices, the Files page.

What is not in the shell belongs to nobody (schemas, the theme, the layout of this
browser) or names its owner: the ticket of the voice chat is kept for each person, and so
is the place in a project, its page and document (`session.SetPerson`, which the Host
calls).

## Edits that are not saved

**invariant:** a tab with edits closes only when they are saved, when the person gave
them up, or when they are kept for that person. Nobody else ever sees them.

The sign-in can end without a question: another tab signs out or signs somebody else in,
or the server answers 401 (`authstate.Fail`). In the first frame that sees it,
`ServerProject.hide` takes the project, its tabs, dialogs and notes from the screen.
Whose edits they are goes by the sign-in token they were made under, also when the server
has not told yet who that is. Edits go as `serverproject.Edits` into the person's own copy: the files the tab was
loaded from, and what a save would have made of them. They count as changes that only
this browser has, so the copy is kept. They are not saved in the person's name, so they
make no draft.

When the person is back and the project opens, `ServerProject.restore` opens the tabs
again, not saved, on the files they were loaded from. *Undo* leads to the page without the
edits. If somebody changed the page meanwhile, the next save merges, or asks as any save.

The same holds for unsaved text on the *Files* and *Wiki* pages (`Edits.In`): it comes back
into its document, in the draft it was written in. Comments and suggestions are sent as
they are made. Other text, a half-written chat message or a form, goes with the shell, as
it does when the page is loaded again.

| The tab goes because | Its edits |
|---|---|
| the sign-in ended or changed | are kept in the person's copy |
| the browser stores nothing, no save takes the page (two widgets of one name), or another browser tab has the copy | are held in this tab's memory (`ServerProject.held`); a note says so, and closing the browser tab asks first |
| the person closes or switches the project, or signs out | were asked about; what is begun while it closes is held |
| the Host has another project than the Designer | are kept, and wait in their own project |
| its file is deleted, or its draft discarded or published | stay in the open tab |
| the browser tab is closed | the browser asks |

Pages from before the first sign-in belong to whoever signs in.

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
the tab keeps its edits, and the dialog about files shows both sides. A save that fails
half-way puts every file back, `cmd/*/main.go` too.

**invariant:** nothing is written outside the open project (`Designer.mayWrite`): not by a
save under another name, a new file or folder, a rename, an export or a template. `..` and
symbolic links are followed first. Such a file would never be sent, and erased at
sign-out. A file that a `.gitignore` excludes can be saved; the note says that it is in
this browser only.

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
A conflict has *Keep mine* and *Use theirs*, with the changes of each side. They can be
pressed once both versions are there. A version that is too large to show is not called
deleted, and the button that replaces it says that nobody has seen it.

**invariant:** an answer counts for what was shown, and for nothing else. That is
`Comparison.Seen` for a conflict, `Discard.Seen` and the project and draft that the
question named for *Discard* (`Host.DoOn`), the same project and draft for *Publish*, and
the listed files for missing ones. When something has changed since (`ErrChangedAgain`),
nothing is done: the dialog shows the new state, says so and asks again. It never tries
again by itself.

## What needs the desktop app

Preview, the `go build` button, `go vet` and the project's own dev server start programs.
Preview says that it needs the desktop app; the others are not offered. The *Files* page
shows the server's page store, as before, and not the project's folder.
