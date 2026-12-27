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
  answer or a closed tab is understood later. With `Config.Stored` it is in the browser's
  storage, too, before anything is asked of the server.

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
  the file now in that place was not made from. A send goes into both before its request
  goes out. Else the change would be sent again, over what others have done with it since.
- **A send that got no answer has a name.** Every commit's subject ends in an id, as in
  `Update main.go [5ac10927]`, and the state file keeps that id with the draft's head and
  the versions sent. If the head is the same, it did not land (yet). If it moved, `git.log`
  is searched for the id. Found: what was sent is the base now, so what others deleted or took
  back since stays so. Not found in a log that goes back to that head: it did not land. A
  head that is a commit of the main version proves nothing, because after some merges git
  leaves out what the draft did. But if one send was to make the draft, the draft is there and
  the server knows all the contents that were sent, that send landed. (The contents count
  because the state may be an older one, from a backup, that does not know of the send
  that did make the draft.) If neither can be told, because the log was cut short, a file that
  differs from the server's is a conflict that says so (`Unsure`). A log that cannot be
  read is an error, and asked for again. Work without a connection makes no conflicts.
- **An answer settles one try.** The same commit asked for again keeps its id, and only one of
  the tries can get through. "Too late" or "denied" is about the last try: the one before may
  be the reason, or arrive yet. So the send is kept (`send.Again`) and looked for as before.
  When a first send made the draft after all, the second makes another one, which is deleted
  again. At most 50 sends are kept. The person is asked about the files of the oldest beyond that.
- **A first send that is lost is sent again if that is harmless.** No draft of the name is
  there: it never was, or it was published or discarded. Before such a send the engine
  asks for the newest commit of the main version's log (`send.Tip`). If the log goes back to that
  and does not have the send, it was not published. If the server also knows none of its
  contents, or knew all of them before, as with a renamed file, nothing tells of a draft, and
  the change goes out again. Else all changes are held, and `Status.Held` is `ErrMaybeSent`:
  nobody can tell. `Status.Why` says so only of files that are here in a version that was
  sent. The next `Flush` sends it all.
- **"Saved" is proven.** A file that is what it was before a lost answer may still differ
  from the draft: the draft has the mistake that was taken back. So one function,
  `unsettled`, says what is only here or may be: files that differ, conflicts, sends without
  an answer, and removals that are due. `Status`, `Flush`, `SwitchDraft` and both `Unsent`
  ask it, and `Status.Why` has the reasons, for a screen. A send that was looked for and is not there stops counting. Before `Flush` returns
  nil and `SwitchDraft` leaves a draft, a listing from after the last send has shown that the
  draft is what is here (`state.Listed`). `Unsent` asks no server, so without such a listing it
  answers `ErrNotCompared`. A project that was only loaded has one. A file in the place of
  one that was too large to load is a conflict, for a closed project too.
- **A send may be several commits.** One message to the plugin holds 8 MiB,
  and it stages files one by one within 30 s, so a larger set of changes, or more
  than 200 files, goes in parts, in an order that leaves the draft
  usable after each. A part never divides a page from its models and variants,
  or a file's new place from its old one, unless the changes in that one folder are
  too many by themselves. (Then a file `x` that became `x/y` is missing in the draft
  between two commits.) The rest stays in `Status.Waiting`, and Publish starts
  only after the last one.
- **A moved file leaves its old place last.** While the file cannot be sent where
  it went (it is in a conflict there, or cannot be read), its removal waits too. It may have
  been edited since, and then nothing tells where it came from. So while any file
  waits, all removals do, but not for one that is too large ever to be sent.
- **A file that moved to an ignored place is asked about.** Its only copy would be on this
  machine, so the old one is in `Status.Missing` until `ResolveMissing`. Edited on the way,
  it is known by the time: a file that goes within a minute of an ignored one that comes. If
  that one is a new file, it may have been any file that went before and is still on the server.
  A real deletion in that minute is asked about as well.
- **A file and a folder of one name** cannot both be on the server. What is here waits, in
  `Status.Unsendable`, until one of them is renamed or deleted. When the draft has one and the
  main version the other, neither *Mine* nor *Theirs* can settle it (git calls that conflict
  `name~HEAD`, and no commit can name it), so `Publish` ends with an `UnsentError` that has
  the name and says what to do. Empty folders are in nobody's way; git has none.
- **Both sides of a question are files that somebody wrote.** *Mine* is the draft's file at that
  path, and *theirs* is the main version's. git's answer about a merge is not always that. It
  follows files that were moved, and merges first what both sides did to one. If the other side
  has something else in the new place, or has moved the file elsewhere, that result is in the
  answer as if it were a side's file: a text that nobody wrote, with git's `<<<<<<<<` marks in it
  perhaps, or even another file. So `ownTexts` takes the versions from the listings of the two,
  and git's only when that side has such a file (then it is a plain move). It does not look for
  marks, for a person's own file may have some. What the other side did to the moved file is
  not in git's answer then. It is a question of its own, at the old path. If the other side has
  a file by now where that path has a folder, the answer cannot be written there: the question
  stays open, and `Publish` says what to rename. When both sides have moved the file away, git
  asks about the old path though nobody has anything there. Then `putBack` first commits the
  file to the draft as it was, which leaves git nothing to ask, and the merge deletes it.
- **No folder is taken for renamed.** The plugin merges with `merge.directoryRenames=false`. A
  file that somebody puts into a folder stays there, also when somebody else moved all the others
  out of it; single files that moved are followed. An older plugin lets git guess. A merge
  without a question could then lose a file (one person moves the last file of `b` into `a` and
  changes `a/x`, and another moves `a/x` to `b/x`), and garnish has no way to see that, so the
  server needs a plugin that does not guess. `ownVersion` still puts the right texts into the
  questions of an older one, or says to rename a file if several may be meant.
- **An answer can be refused.** The answers to all questions go to the server in one commit. When
  it refuses that, the answers are taken back: the questions are in `Status.Conflicts` again, and
  the error says what is wrong. Without a connection they are kept.
- **A refused publish must not stop the next one.** `git.publish` tries the merge in the
  server's checkout of the main version, and when git asks something it takes it back with
  `git merge --abort`. git refuses that when it asks about a file of the draft in a folder that
  is a file of the main version. An older plugin does not notice (now it resets the checkout, also
  one that was left so), its checkout stays in the middle
  of the merge, and every later publish of anybody fails with *you need to resolve your current
  index first*. So where the draft has changed something in a folder that the main version has
  as a file, `Publish` first merges the main version into the draft (`tryPublish`): git asks the
  same there, and `git.commit` resets the draft when it does. The publish then names the main
  version that was looked at (`expect_trunk`). Other programs can still bring an older plugin into
  that state. Then somebody has to reset its checkout, or update the plugin.
- **A deletion against the main version takes two commits.** A merge cannot leave a file out,
  so it comes back with the merge and is removed after it (`state.Removals`). That holds for
  the version that this merge brought, once it is known to have landed. Until then the file
  waits like a change, and `Run` carries the removal out. When the person writes the file
  again, it stays. When others have changed it, the person is asked, and when somebody
  published the draft first, it becomes a deletion here.
- **`.gitignore` counts.** The server refuses a new file the repository
  ignores, and the whole commit with it. So such files stay here and are listed
  in `Status.Ignored`. The `.gitignore` files above the project are loaded for
  this, as `go.mod` and `go.sum` are.
- **A draft can vanish.** Published by somebody else: the folder goes on with
  the main version. Discarded by somebody else: the draft's changes stay here
  as changes, and are held until the person edits something or sends, so that
  a forgotten window does not bring the draft back. `Status.Held` says so also while
  `Status.Err` is about something else. Whoever sends without the person's word calls
  `FlushUnlessHeld`, which goes by the files and not by the last status. Which it was, `git.contains` says.
  From a server without it, `git.log` of the main version may still show it. Else, and with a
  main version that has not all of the draft, the engine takes it for discarded.
  What was sent last without an answer is looked for in the main version's log.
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
  `Unsent` reads the folder and tells, without an engine, what a project has not sent,
  and which ignored files are only there. `Engine.Unsent` does it for an open one, also while
  another call waits for the server. Look at both before you delete the folder. `Status` is
  as old as the last call that ended, so it does not do for that.
- **`Config.Stored`** waits until the disk has what was written, where that is not at once:
  `projectfs.Flush` in the browser. It is called before every commit and at the end of
  every call, for 5 seconds at most.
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
drafts, saves at every moment of a call, lost and late requests, mistakes that are taken back
before their answer comes, commits that are asked for again while the first request is on its
way, logs that are cut short, stops
anywhere, files and folders of one name, moved files that the main version has changed or
moved too, somebody else's work between a question and its answer, ignored files, signing
out the way `serverproject.Host` does it, also right after somebody has discarded the draft, a disk that cannot be read or goes back to an older
moment. `TestRandomLosses` does it on machines that keep losing the folder and
the state file. Every line written has its own mark, and four things must hold after every
step: a mark that nobody removed is there; it is on the server, or some engine says that it
waits; and no commit takes one off the server, or brings back one that was removed, unless a
person chose that after being shown it. A mark that somebody removed leaves the server as
well, or they are told that the file waits. What they are told is read from the engine, not
from its state. A change to the engine is trusted after
more of them than the default:

    go test ./app/projectsync -run 'Random(Histories|Losses)$' -timeout 60m -projectsync.seeds 2000

A failure names its seed. Play it again with `-projectsync.from SEED
-projectsync.seeds 1 -projectsync.mark MARK` to see where the lost mark was
after each step.

`TestOmni` does the same against omni's real git plugin, from the omni checkout
beside this one (or `OMNI_SRC`). It is skipped with `-short` and without omni.

`TestReal` runs it over the network, against a whole omni server with people and
roles; [project-e2e](../tools/project-e2e.md) starts that.
