# redesign-gate

`cmd/redesign-gate` validates a proposed `.glimmer.go` redesign against
contract and pagecheck rules.

## How to run

```
redesign-gate -anchors "id:Type,..." [-w px] [-h px] page.glimmer.go
```

Flags (from source): `-anchors`, `-w`, `-h`.

## Reads and writes

Reads one `.glimmer.go` file; prints findings. Does not need the server.
