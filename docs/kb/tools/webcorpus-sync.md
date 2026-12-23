# webcorpus-sync

`cmd/webcorpus-sync` syncs the web corpus manifest.

## How to run

```
webcorpus-sync [-manifest file] [-state file] [-out dir] [-dry-run] [-check-fresh] [-fetch] [-push] [-repo id]
```

Flags (from source): `-manifest`, `-state`, `-out`, `-dry-run`, `-check-fresh`,
`-fetch`, `-push`, `-repo`.

## Reads and writes

Reads manifest/state; may fetch and push to search.index. Needs network, not
the garnish server.
