package voice

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The web app build must serve the capture worklet under exactly the name the
// browser asks for. This runs the build script's own copy step, so a change to
// either side's naming fails here and not in the browser.
func TestCaptureWorkletServedUnderItsPath(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash is not installed")
	}
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	script, err := os.ReadFile(filepath.Join(root, "scripts", "build-webapp.sh"))
	if err != nil {
		t.Fatal(err)
	}
	var step []string
	for _, line := range strings.Split(string(script), "\n") {
		if strings.HasPrefix(line, "WORKLET_") || strings.HasPrefix(line, `cp "${WORKLET_`) {
			step = append(step, line)
		}
	}
	if len(step) == 0 {
		t.Fatal("build-webapp.sh has no worklet copy step")
	}
	out := t.TempDir()
	cmd := exec.Command(bash, "-euo", "pipefail", "-c", strings.Join(step, "\n"))
	cmd.Env = append(os.Environ(), "REPO_ROOT="+root, "OUT_DIR="+out)
	if msg, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("worklet copy step: %v\n%s", err, msg)
	}
	got, err := os.ReadFile(filepath.Join(out, captureWorkletPath()))
	if err != nil {
		t.Fatalf("the build does not serve the worklet at the path the browser loads: %v", err)
	}
	if string(got) != string(captureWorkletSource) {
		t.Error("the served worklet differs from the embedded source")
	}
}
