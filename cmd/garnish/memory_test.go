package main

import (
	"testing"
	"time"
)

func TestParsePerfMemoryLine(t *testing.T) {
	r, ok := parsePerfMemoryLine("garnish: perf memory: gpu textures 123 MB, go heap 45 MB live, 67 MB held from the OS")
	if !ok {
		t.Fatal("parsePerfMemoryLine rejected a real line")
	}
	if r.gpuTexturesMB != 123 || r.goLiveMB != 45 || r.goHeldMB != 67 {
		t.Fatalf("parsePerfMemoryLine = %+v, want gpu 123 live 45 held 67", r)
	}
}

func TestParsePerfMemoryLineWithLogPrefix(t *testing.T) {
	// The real program logs through log.Printf, so the line carries the
	// standard timestamp prefix.
	r, ok := parsePerfMemoryLine("2026/11/27 09:40:00 garnish: perf memory: gpu textures 12 MB, go heap 34 MB live, 56 MB held from the OS")
	if !ok {
		t.Fatal("parsePerfMemoryLine rejected a timestamped line")
	}
	if r.gpuTexturesMB != 12 || r.goLiveMB != 34 || r.goHeldMB != 56 {
		t.Fatalf("parsePerfMemoryLine = %+v, want gpu 12 live 34 held 56", r)
	}
}

func TestParsePerfMemoryLineMalformed(t *testing.T) {
	for _, line := range []string{
		"",
		"garnish: perf memory: gpu textures MB, go heap MB live, MB held from the OS",
		"garnish: perf memory: gpu textures 12 MB, go heap 34 MB live",
		"garnish: something else entirely",
		"garnish: perf 600 ticks: drew 1 frames (skipped 0)",
	} {
		if _, ok := parsePerfMemoryLine(line); ok {
			t.Errorf("parsePerfMemoryLine accepted malformed line %q", line)
		}
	}
}

func TestShouldWarnMemory(t *testing.T) {
	now := time.Now()
	cases := []struct {
		name     string
		reading  memoryReading
		lastWarn time.Time
		now      time.Time
		want     bool
	}{
		{"under budget warns nothing", memoryReading{100, 100, 100}, time.Time{}, now, false},
		{"at budget warns nothing", memoryReading{200, 999, 400}, time.Time{}, now, false},
		{"over on gpu textures", memoryReading{201, 100, 100}, time.Time{}, now, true},
		{"over on go held", memoryReading{100, 100, 401}, time.Time{}, now, true},
		{"over on both", memoryReading{250, 300, 450}, time.Time{}, now, true},
		{"live over alone warns nothing", memoryReading{100, 9999, 100}, time.Time{}, now, false},
		{"over again inside ten minutes stays quiet", memoryReading{250, 300, 450}, now.Add(-5 * time.Minute), now, false},
		{"over again after ten minutes warns", memoryReading{250, 300, 450}, now.Add(-11 * time.Minute), now, true},
		{"over at exactly ten minutes warns", memoryReading{250, 300, 450}, now.Add(-10 * time.Minute), now, true},
		{"under after a warning warns nothing", memoryReading{100, 100, 100}, now.Add(-time.Hour), now, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := shouldWarnMemory(tc.reading, gpuTextureBudgetMB, goHeldBudgetMB, tc.lastWarn, tc.now); got != tc.want {
				t.Errorf("shouldWarnMemory(%+v, lastWarn %v) = %v, want %v", tc.reading, tc.lastWarn, got, tc.want)
			}
		})
	}
}

func TestMaybeFreeOSMemoryRunsOnce(t *testing.T) {
	g := &game{}
	// Before the shell is built, ticks do nothing.
	for i := 0; i < memoryFreeDelayTicks+10; i++ {
		g.maybeFreeOSMemory()
	}
	if g.freedOSMemory {
		t.Fatal("maybeFreeOSMemory freed before the shell was built")
	}
	g.noteShellBuilt()
	for i := 0; i < memoryFreeDelayTicks-1; i++ {
		g.maybeFreeOSMemory()
		if g.freedOSMemory {
			t.Fatalf("maybeFreeOSMemory freed after %d ticks, want %d", i+1, memoryFreeDelayTicks)
		}
	}
	g.maybeFreeOSMemory()
	if !g.freedOSMemory {
		t.Fatalf("maybeFreeOSMemory did not free %d ticks after the shell was built", memoryFreeDelayTicks)
	}
	// Once per process: further ticks are no-ops.
	g.maybeFreeOSMemory()
	if !g.freedOSMemory || g.ticksSinceShellBuilt != memoryFreeDelayTicks {
		t.Fatalf("maybeFreeOSMemory ran twice: %+v", g)
	}
}
