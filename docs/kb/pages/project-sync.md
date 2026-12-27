# garnish / pages / project sync

How a project folder stays level with a git repository on an omni server
when there is no git beside it: the browser build. Everything that opens,
scans and saves a project uses `os.*` and knows nothing of this. The engine
is `app/projectsync`, a package with no user-interface code in it. Its API is
in its godoc; the plan it is part of is
[browser-projects](../../plans/browser-projects.md).

<!-- Repo-side source for the server page garnish/pages/project-sync.md.
     Edit HERE and push with kbupload. -->

## The model

- The folder follows one **draft** of the repository, or the main version.
  The first change makes a draft; only Publish writes the main version.
- Each file has a **base**: the server's version (a git blob id) it was last
  level with. Local version ≠ base: changed here. Server's version ≠ base:
  changed there. Both: merged by lines, or a **conflict** that waits for a
  person. A conflict holds back its own file, never the others.
- A **state file** outside the folder remembers draft and bases. It says what
  is about to happen before it happens: which versions are being sent, what a
  new draft will be called, which file is being replaced. That is how a lost
  answer or a closed tab is understood later.

What must always hold is in the package comment as `**invariant:**` lines.
The first is the point of the package: nothing a person saved is lost unless
that person chose so.

## What is not obvious

- **Nobody has to report a change.** `NotifyChanged` only makes it faster; the
  folder is searched every few seconds, and wholly read when it is opened.
- **Merges can break a file without a clash.** A merged `.go` file must parse
  and declare no name twice, and JSON must stay JSON without a key that is twice in one
  object, or it is a conflict.
  Bytes that are not text are never merged.
- **A folder can be lost**, with the program running or not. `.projectsync-folder`
  in `Config.Root` holds an id that the state file has too. When it is gone or
  another one, nothing is known of where a file came from: what is missing is
  loaded again without a question, and a file that was written since under the
  name of one on the server is a conflict ("both added"), never a change of it.
- **Files missing in numbers are suspicious** when the folder is the same: ten and
  more than half, or two and nothing else is as it was. They wait in
  `Status.Missing` until `ResolveMissing` says which it was, whatever is written
  meanwhile. Files that only moved do not count.
- **The state file has a backup, one step old.** What says that a file is absent
  goes into both at once. Else a damaged state file would bring back a base that
  the file now in that place was not made from.
- **A send may be several commits.** One message to the plugin holds 8 MiB,
  and it stages files one by one within 30 s, so a larger set of changes, or more
  than 200 files, goes in parts, in an order that leaves the draft
  usable after each. A part never divides a page from its models and variants,
  or a file's new place from its old one, unless the changes in that one folder are
  too many by themselves. The rest stays in `Status.Waiting`, and Publish starts
  only after the last one.
- **A moved file leaves its old place last.** While the file cannot be sent where
  it went (it is in a conflict there), its removal waits too. It may have been edited
  since, so while any new file waits, all removals do.
- **A file that moved to an ignored place is asked about.** Its only copy would be on this
  machine, so the old one is in `Status.Missing` until `ResolveMissing`.
- **`.gitignore` counts.** The server refuses a new file the repository
  ignores, and the whole commit with it. So such files stay here and are listed
  in `Status.Ignored`. The `.gitignore` files above the project are loaded for
  this, as `go.mod` and `go.sum` are.
- **A draft can vanish.** Published by somebody else: the folder goes on with
  the main version. Discarded by somebody else: the draft's changes stay here
  as changes, and are held until the person edits something or sends, so that
  a forgotten window does not bring the draft back. Which it was, `git.contains` says.
  From a server without it, and with a main version that has not all of the draft, the
  engine takes it for discarded.
- **A choice is about what was shown.** `Compare` and `PreviewDiscard` return a `Seen`
  that `Resolve` and `DiscardDraft` take. When either side of the conflict, or anything
  in the draft or not sent yet, is another by then, they do nothing and answer
  `ErrChangedAgain`: show it again. `ResolveMissing` takes the paths that were shown.
  A side that exists and cannot be shown (too large, or its content is not to be had) is
  `MineHidden` or `TheirsHidden`. It is not a deleted file, and a screen has to say that
  the other choice replaces it unseen.
- **A discard needs a server that can check.** An older git plugin deletes a draft
  whatever is in it, so there `DiscardDraft` answers `ErrTooOld`, or `ErrDenied` when the
  person's role lacks `git.contains`.
  See [what the server needs](server-projects.md#what-the-server-needs).

## What the app has to do

- **One root folder per project and server.** Files above the project's folder
  would otherwise be taken for another project's. `Open` refuses a state file
  of another project (`ErrOtherProject`).
- **`Exclusive(fn)`** around a save of several files. The engine neither reads nor
  writes the folder meanwhile, and a commit holds all of them or none.
- **`Refresh`** asks the server for changes now, for a window that got the focus, and `OnStatus` says that `Status` changed.
  `Unsent` tells from the state file alone, without an engine, what a project has not sent,
  and which ignored files are only there. Look at both before you delete the folder.
- **`Busy(path)`** answers true while a tab holds unsaved edits. That file is
  not replaced until the save, which is then merged.
- **`OnFiles`** says which files the engine changed. A clean tab reloads. A tab
  that got edits in the instant after `Busy` was asked must merge the new file
  into them; saving over it would take back what others wrote. `Merge` is the engine's own
  way of merging, for that.
- **`Config.Swap`** replaces a file only if it is still the one that was
  looked at. A file system that can do both in one step must supply it. In the
  browser every `os.*` call lets other goroutines run, so without it a save in
  between two calls is lost. There it is `projectfs.Swap`.
- In garnish, [projects on the server](server-projects.md) does all this.
- Calls that block run on their own goroutine, never the UI's.

## Testing it

`go test ./app/projectsync` plays random histories: several people on shared
drafts, saves at every moment of a call, lost and late requests, stops
anywhere, somebody else's work between a question and its answer, ignored files, signing
out, a disk that cannot be read or goes back to an older moment. `TestRandomLosses` does it on machines that keep losing the folder and
the state file. Every line written has its own mark, and every mark must be there in
the end unless somebody removed it. A change to the engine is trusted after
more of them than the default:

    go test ./app/projectsync -run 'Random(Histories|Losses)$' -timeout 60m -projectsync.seeds 2000

A failure names its seed. Play it again with `-projectsync.from SEED
-projectsync.seeds 1 -projectsync.mark MARK` to see where the lost mark was
after each step.

`TestOmni` does the same against omni's real git plugin, from the omni checkout
beside this one (or `OMNI_SRC`). It is skipped with `-short` and without omni.

`TestReal` runs it over the network, against a whole omni server with people and
roles; [project-e2e](../tools/project-e2e.md) starts that.
