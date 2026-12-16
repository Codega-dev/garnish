package main

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"example.com/garnish/app/fixset"
)

// TestMemoryBudget runs the real program against the memory budget: it builds
// the binary, opens it unfocused for about twenty seconds, and fails when GPU
// textures or Go held memory exceed the budgets in memory.go.
func TestMemoryBudget(t *testing.T) {
	if os.Getenv("GARNISH_MEMORY_GATE") == "" {
		t.Skip("GARNISH_MEMORY_GATE is unset: TestMemoryBudget opens a window and needs a display")
	}

	pkgDir, err := os.Getwd()
	if err != nil {
		t.Fatalf("os.Getwd: %v", err)
	}
	// The repository root is where go.mod lives; the program starts there
	// so --project can point at it.
	repoRoot := pkgDir
	for {
		if _, err := os.Stat(filepath.Join(repoRoot, "go.mod")); err == nil {
			break
		}
		parent := filepath.Dir(repoRoot)
		if parent == repoRoot {
			t.Fatalf("no go.mod found above %s", pkgDir)
		}
		repoRoot = parent
	}

	tmp := t.TempDir()
	bin := filepath.Join(tmp, "garnish-gate")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	build := exec.Command("go", "build", "-o", bin, ".")
	build.Dir = pkgDir
	build.Env = os.Environ()
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}

	// Isolate the run from the developer's settings, session and theme.
	cfgDir := filepath.Join(tmp, "config")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatalf("MkdirAll config: %v", err)
	}
	cmd := exec.Command(bin, "--project", repoRoot, fixset.SupervisorFlag)
	cmd.Dir = repoRoot
	cmd.Env = withEnv(os.Environ(), map[string]string{
		"GARNISH_MEMORY_GATE": "1",
		"APPDATA":             cfgDir,
		"XDG_CONFIG_HOME":     cfgDir,
		"HOME":                cfgDir,
	})

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe: %v", err)
	}
	defer func() { _ = r.Close() }()
	cmd.Stdout = w
	cmd.Stderr = w
	lines := make(chan string, 128)
	go func() {
		defer close(lines)
		sc := bufio.NewScanner(r)
		sc.Buffer(make([]byte, 64*1024), 1024*1024)
		for sc.Scan() {
			lines <- sc.Text()
		}
	}()

	if err := cmd.Start(); err != nil {
		_ = w.Close()
		t.Fatalf("start gate binary: %v", err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		_ = w.Close()
	})

	var memLines []string
	var tail []string
	deadline := time.After(60 * time.Second)
	for len(memLines) < 2 {
		select {
		case line, ok := <-lines:
			if !ok {
				_ = cmd.Wait()
				t.Fatalf("program exited before the second garnish: perf memory: line (saw %d); tail:\n%s",
					len(memLines), strings.Join(tail, "\n"))
			}
			tail = append(tail, line)
			if len(tail) > 50 {
				tail = tail[len(tail)-50:]
			}
			if strings.Contains(line, "garnish: perf memory:") {
				memLines = append(memLines, line)
			}
		case <-deadline:
			t.Fatalf("timed out after 60s waiting for the second garnish: perf memory: line (saw %d); tail:\n%s",
				len(memLines), strings.Join(tail, "\n"))
		}
	}

	reading, ok := parsePerfMemoryLine(memLines[1])
	if !ok {
		t.Fatalf("could not parse second memory line %q", memLines[1])
	}
	t.Logf("memory: gpu textures %d MB, go heap %d MB live, %d MB held from the OS (budgets gpu %d MB, held %d MB)",
		reading.gpuTexturesMB, reading.goLiveMB, reading.goHeldMB, gpuTextureBudgetMB, goHeldBudgetMB)
	if reading.gpuTexturesMB > gpuTextureBudgetMB {
		t.Errorf("gpu textures %d MB exceeds budget %d MB — see docs/kb/tools/perf.md",
			reading.gpuTexturesMB, gpuTextureBudgetMB)
	}
	if reading.goHeldMB > goHeldBudgetMB {
		t.Errorf("go held %d MB exceeds budget %d MB — see docs/kb/tools/perf.md",
			reading.goHeldMB, goHeldBudgetMB)
	}
}

// withEnv returns base with each override applied (replacing the existing
// entry or appending it).
func withEnv(base []string, overrides map[string]string) []string {
	out := make([]string, 0, len(base)+len(overrides))
	for _, kv := range base {
		if i := strings.Index(kv, "="); i >= 0 {
			if _, ok := overrides[kv[:i]]; ok {
				continue
			}
		}
		out = append(out, kv)
	}
	for k, v := range overrides {
		out = append(out, k+"="+v)
	}
	return out
}
