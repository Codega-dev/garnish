package main

import (
	"fmt"
	"log"
	"runtime"
	"runtime/debug"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
)

// Memory budgets (MB). First values are deliberately loose: measured on the
// ticket board, same build, thirty seconds after start:
//
//	|                              | default | GOGC=50 + one debug.FreeOSMemory() 12s in |
//	|------------------------------|---------|--------------------------------------------|
//	| Go memory held from the OS   | 388 MB  | 304 MB                                     |
//	| process private memory       | 572 MB  | 481 MB                                     |
//	| process working set          | 475 MB  | 380 MB                                     |
//	| collections in thirty secs  | 54      | 102                                        |
//
// GPU texture memory (ebiten.ReadDebugInfo) plus Go memory held
// (runtime.MemStats.Sys) were within about 90 MB of the process's private
// memory in every run. The session that filed this plan lowers these budgets
// after re-measuring the landed program.
const (
	gpuTextureBudgetMB = 200
	goHeldBudgetMB     = 400
)

// memoryWarnIntervalTicks is how often game.Update checks the budget: 3,600
// ticks at 60 TPS is about once a minute — one runtime.ReadMemStats a minute
// in every build.
const memoryWarnIntervalTicks = 3600

// memoryWarnCooldown caps the over-budget log to at most once every ten
// minutes while still over.
const memoryWarnCooldown = 10 * time.Minute

// memoryFreeDelayTicks is the one-time start-up release: 600 ticks (~10s at
// 60 TPS) after the shell is first built, debug.FreeOSMemory runs once per
// process on a goroutine of its own, never on the UI goroutine.
const memoryFreeDelayTicks = 600

// memoryReading is one sample of where the window's memory is: GPU texture
// residency (ebiten), the live Go heap (HeapAlloc) and what the runtime
// holds from the OS (Sys), all in whole MB.
type memoryReading struct {
	gpuTexturesMB int
	goLiveMB      int
	goHeldMB      int
}

// readMemory samples GPU texture residency and the Go heap. Moved here from
// perfReport (Plan 670) so the budget check and the diagnostic share one
// reading.
func readMemory() memoryReading {
	var dbg ebiten.DebugInfo
	ebiten.ReadDebugInfo(&dbg)
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	const mb = 1 << 20
	return memoryReading{
		gpuTexturesMB: int(dbg.TotalGPUImageMemoryUsageInBytes / mb),
		goLiveMB:      int(ms.HeapAlloc / mb),
		goHeldMB:      int(ms.Sys / mb),
	}
}

// logPerfMemory logs one memory sample; see readMemory. Called only from
// perfReport, i.e. only when perf logging is on.
func logPerfMemory() {
	r := readMemory()
	log.Printf("garnish: perf memory: gpu textures %d MB, go heap %d MB live, %d MB held from the OS",
		r.gpuTexturesMB, r.goLiveMB, r.goHeldMB)
}

// parsePerfMemoryLine parses a `garnish: perf memory:` log line (with or
// without the standard log timestamp prefix) back into its three numbers.
// It reports false on any malformed line.
func parsePerfMemoryLine(line string) (memoryReading, bool) {
	idx := strings.Index(line, "garnish: perf memory:")
	if idx < 0 {
		return memoryReading{}, false
	}
	rest := line[idx:]
	var gpu, live, held int
	n, err := fmt.Sscanf(rest,
		"garnish: perf memory: gpu textures %d MB, go heap %d MB live, %d MB held from the OS",
		&gpu, &live, &held)
	if err != nil || n != 3 {
		return memoryReading{}, false
	}
	return memoryReading{gpuTexturesMB: gpu, goLiveMB: live, goHeldMB: held}, true
}

// shouldWarnMemory is the pure over-budget decision: warn when GPU textures
// exceed the GPU budget or Go held exceeds the Go budget, but at most once
// every ten minutes while still over; say nothing when under.
func shouldWarnMemory(r memoryReading, gpuBudgetMB, goHeldBudgetMB int, lastWarn, now time.Time) bool {
	if r.gpuTexturesMB <= gpuBudgetMB && r.goHeldMB <= goHeldBudgetMB {
		return false
	}
	if lastWarn.IsZero() {
		return true
	}
	return !now.Before(lastWarn.Add(memoryWarnCooldown))
}

// noteShellBuilt records that buildShell has run; the one-time release
// counts from here.
func (g *game) noteShellBuilt() {
	g.shellBuilt = true
}

// maybeFreeOSMemory counts ticks since the shell was built and, once, 600
// ticks later, hands start-up memory back to the OS off the UI goroutine.
// It runs once per process.
func (g *game) maybeFreeOSMemory() {
	if !g.shellBuilt || g.freedOSMemory {
		return
	}
	g.ticksSinceShellBuilt++
	if g.ticksSinceShellBuilt >= memoryFreeDelayTicks {
		g.freedOSMemory = true
		go debug.FreeOSMemory()
	}
}

// maybeWarnMemory reads memory every 3,600 ticks and logs the over-budget
// line when a number exceeds its budget, at most once every ten minutes,
// and nothing when under.
func (g *game) maybeWarnMemory(now time.Time) {
	g.memCheckTicks++
	if g.memCheckTicks < memoryWarnIntervalTicks {
		return
	}
	g.memCheckTicks = 0
	r := readMemory()
	if shouldWarnMemory(r, gpuTextureBudgetMB, goHeldBudgetMB, g.lastMemoryWarn, now) {
		g.lastMemoryWarn = now
		log.Printf("garnish: memory over budget: gpu textures %d MB (budget %d), go held %d MB (budget %d) — run with --perf and see docs/kb/tools/perf.md",
			r.gpuTexturesMB, gpuTextureBudgetMB, r.goHeldMB, goHeldBudgetMB)
	}
}
