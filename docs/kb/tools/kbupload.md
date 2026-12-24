# kbupload

`cmd/kbupload` uploads a repository's knowledge-base tree to the wiki Files
store under the folder named by the last part of its Go module path.

## How to run

```
kbupload -root <docs/kb subdirectory> [-list-stale]
```

`-root` must be `docs/kb` or a directory below it. Each page keeps its path
from the repository's `docs/kb`; e.g. `docs/kb/pages/theme.md` goes to
`/garnish/pages/theme.md`. `-list-stale` prints server pages under the
repository's folder that have no local file and changes nothing. The tool
deletes nothing on the server.

Needs the server (omni).
