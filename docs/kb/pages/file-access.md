# garnish / pages / file-access

How the app reads and writes files, and what each piece is called. There are two
families: **widget file sources**, which a widget is handed, and **plain file
code**, which calls Go's `os` package.

<!-- Repo-side source for the server page garnish/pages/file-access.md.
     Edit HERE and push with kbupload. -->

```text
 WIDGET FILE SOURCES                     PLAIN FILE CODE
 (a widget is handed one)                (calls Go's os package)

 FileExplorer, OpenFileDialog,           Designer, settings, builds
 Files page, Wiki page                              |
          |                                         |
      files.FS  (interface, glimmer)                |
          |                                         |
          +- MemFS        memory                    |
          +- UploadsFS    omni's file store         |
          +- GitDraftFS   omni's git drafts         |
          +- WikiFS       omni's wiki               |
          +- DiskFS -------- calls os ------------->+
                                                    |
                                          desktop: the real disk
                                          browser: webdisk
                                                    |
                                             projectsync keeps /repo
                                             level with an omni git draft
```

## What uses what

| Piece | Lives in | What it does | Used by |
|---|---|---|---|
| `files.FS` | glimmer `files` | The interface; stores nothing | The file widgets |
| `MemFS` | glimmer `files` | Files in memory, gone on close | Tests, previews, the "Demo" source, the document page's fallback |
| `DiskFS` | `app/diskfs` | The disk, as a `files.FS` | The file browser's "Local disk" source, and tests |
| `UploadsFS` | `app/omnifs` | omni's uploaded files | Files page, file browser, chat and wiki uploads |
| `GitDraftFS` | `app/omnifs` | Drafts in omni's git plugin | The file browser's git source |
| `WikiFS` | `app/wikifs` | Wiki pages and their drafts | Wiki page |
| [`webdisk`](webdisk.md) | `app/webdisk`, `web/webdisk.js` | Makes `os` work in a browser, kept in IndexedDB | All `os` code in the browser build |
| [`projectsync`](project-sync.md) | `app/projectsync` | Sends and fetches project changes | [Server projects](server-projects.md) |

There are two routes to omni's git. `GitDraftFS` reads and writes each file on
the server directly. `webdisk` with `projectsync` works on a local copy and
syncs it.

## Naming rule

**A type whose name ends in `FS` is a `files.FS`, and nothing else is.** What
takes the disk's place under `os` is a disk: `webdisk`.

The browser's stored databases are still named `projectfs.home` and
`projectfs.repo.<user>`. A browser finds a person's files by those names, so
they do not change with the package.
