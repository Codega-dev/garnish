# perf

`--perf` (or `GARNISH_PERF=1`) turns on the frame raster + memory diagnostic
in `cmd/garnish`: every `perfWindow` ticks (~10 s at 60 TPS) the log gets the
usual raster sample plus one memory line. Off costs nothing — the flag guards
both the tracing and the `runtime.ReadMemStats` call, which stops the world
briefly and has no business running on every frame.

## What it prints

The raster lines that existed before this page, once per window:

```
garnish: perf <id> marked via <mark> x<N>:
<stack>
garnish: perf 600 ticks: drew <D> frames (skipped <S>), laid out <L> (skipped <LS>), <R> widget re-rasters (<tps> tps), top: [...]
```

Total re-rasters, the hottest widgets with how they got dirty (repaint =
bubbling invalidate, self = own surface only, bounds = relayout churn), and
stacks for the top few so the invalidator is named, not guessed at.

And the memory line, new:

```
garnish: perf memory: gpu textures <N> MB, go heap <N> MB live, <N> MB held from the OS
```

- **gpu textures** — `ebiten.ReadDebugInfo`, field
  `TotalGPUImageMemoryUsageInBytes`. What the GPU holds for images.
- **go heap live** — `runtime.MemStats.HeapAlloc`. What Go is using.
- **held from the OS** — `runtime.MemStats.Sys`. What the runtime keeps mapped;
  larger than live after a spike, since freed pages return lazily.

## What a healthy window looks like

An idle window reports near-zero re-rasters (a lone spinner shows up as one
id with ~600 rasters) and a memory line that is flat across windows. GPU
textures stay roughly proportional to the visible pixels; the Go heap is
stable rather than climbing one window after another.

## When a number is large

- **GPU textures far above the window's pixel count** — the shared atlas
  pages grow and never shrink, so this ratchets up over a session with image
  churn. If glimmer publishes `docs/kb/gpu-textures.md`, start there.
- **Go heap live climbing** — take a heap profile and look at what is
  retained, not at the total:
  `go test ./pages -run TestShell_HeapBudget -memprofile mem.out`
  then `go tool pprof -sample_index=inuse_space mem.out`.
- **Held far above live, long after a spike** — the runtime being slow to hand
  pages back, not a leak. Watch live, not held.

## The budget tests

`pages/shell_memory_budget_test.go` watches headless what `--perf` watches
live, and both fail by name instead of surfacing as a slow machine:

- **`TestShell_CachedLayerBudget`** — builds a shell, paints it once at
  1920 x 1080, and sums every cached widget layer. Fails above 12 times the
  window's pixel count; the message states the multiple, the layer count, and
  the ten largest layers with widget type and size, so the cause is in the
  message. (The live window measured 8.4 on a page full of data; caching is by
  design, the budget is the watcher.)
- **`TestShell_HeapBudget`** — builds and paints one shell and fails when the
  live-heap growth passes `shellHeapBudgetMB`; the message says how to take
  the heap profile above.

Neither runs in parallel with other tests, and neither skips under `-short` —
like `TestShell_IsFreedWhenItsTestEnds`, they build a real shell either way.

## The collector setting

garnish allocates heavily at start-up (parsing the project's Go files, reading
files, style resolution), so the heap is sized by that burst and the Go
runtime then holds far more than is live. To collect sooner, the GUI path in
`cmd/garnish/main.go` calls `debug.SetGCPercent(50)` at start-up and looks at
the previous percent it returns — the percent the Go runtime already derived
from `GOGC`. garnish does not read the environment itself. The runtime
default 100 is lowered to 50; any other value (including `GOGC=off`, which is
-1) is kept. An explicit `GOGC=100` cannot be told apart from unset and also
gets 50, so to keep the runtime default set `GOGC` to anything other than
100 (e.g. `GOGC=101`) before launching. The decision is the pure function
`startupGCPercent` (`cmd/garnish/gcpercent.go`), covered by
`TestStartupGCPercent`. Measured on the ticket board, same build,
thirty seconds after start, `GOGC=50` plus one `debug.FreeOSMemory()` twelve
seconds in cut Go memory held from 388 MB to 304 MB (private memory 572 MB
to 481 MB, working set 475 MB to 380 MB) at the cost of more collections
(54 to 102 in thirty seconds).

## The one-time release

Once, 600 ticks (~10 s at 60 TPS) after the shell is first built, garnish
calls `debug.FreeOSMemory()` on a goroutine of its own — never on the UI
goroutine — handing the start-up burst's freed pages back to the OS. It runs
once per process. The tick counting lives in `game.maybeFreeOSMemory`
(`cmd/garnish/memory.go`), covered by `TestMaybeFreeOSMemoryRunsOnce`.

## The over-budget warning

Every 3,600 ticks (~1 minute at 60 TPS) `game.Update` reads memory in every
build — one `runtime.ReadMemStats` a minute — and when GPU textures exceed
`gpuTextureBudgetMB` or Go held exceeds `goHeldBudgetMB`, it logs:

```
garnish: memory over budget: gpu textures <N> MB (budget <B>), go held <N> MB (budget <B>) — run with --perf and see docs/kb/tools/perf.md
```

It logs at most once every ten minutes while still over, and says nothing
when under. The decision is the pure function `shouldWarnMemory` in
`cmd/garnish/memory.go`, covered by `TestShouldWarnMemory`.

When the line appears: run with `--perf` and watch the memory line across
windows (flat is healthy; climbing is not), then work through "When a number
is large" above. GPU textures ratcheting up over a session with image churn
is the shared atlas pages growing; Go held far above live long after a spike
is the runtime being slow to hand pages back — watch live, not held.

## The memory gate

`TestMemoryBudget` (`cmd/garnish/memory_gate_test.go`) runs the real program
against the budgets:

```
GARNISH_MEMORY_GATE=1 go test ./cmd/garnish -run TestMemoryBudget
```

It builds the program, starts it from the repository root with an unfocused
1920 x 1009 window for about twenty seconds, and fails when GPU textures or
Go held exceed their budgets. It needs a display — like
`GLIMMER_GPU_PARITY=1` does for glimmer — so it skips unless
`GARNISH_MEMORY_GATE=1` is set, and plan runs never execute it. The test
starts the program with `--memory-gate`, and with that argument `main`
builds the shell directly (no sign-in page, so no token is needed), does not
maximize, opens the window unfocused (`ebiten.RunGameWithOptions` with
`InitUnfocused`), and turns perf logging on; without the argument,
start-up is unchanged. The program itself does not read the
`GARNISH_MEMORY_GATE` environment variable; that variable only opts the
test in.

## The budgets

Both constants live in `cmd/garnish/memory.go` beside `readMemory()`:

- `gpuTextureBudgetMB = 200`
- `goHeldBudgetMB = 400`

These first values are deliberately loose (see the measurements in the
comment there); lower them after re-measuring the landed program.
