# gentemplateembeds

`cmd/gentemplateembeds` generates template embedding code.

## How to run

```
gentemplateembeds [-out file] [-endpoint url] [-model name]
```

Flags (from source):
- `-out` — file to write.
- `-endpoint` — endpoint.
- `-model` — model id.

## Reads and writes

Writes generated Go file. May need the embedding endpoint. Does not need the
garnish server.
