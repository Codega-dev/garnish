package pages

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

var errTestProvision = errors.New("postgres is down")

// stubProjectServerInit swaps the omni CLI seam for the test.
func stubProjectServerInit(url string, err error) func() {
	prev := runProjectServerInit
	runProjectServerInit = func(string) (string, error) { return url, err }
	return func() { runProjectServerInit = prev }
}

func TestProvisionBootstrapServer_Success(t *testing.T) {
	defer stubProjectServerInit("http://127.0.0.1:8082/query", nil)()
	if got := provisionBootstrapServer(t.TempDir()); got != "dev server http://127.0.0.1:8082/query" {
		t.Errorf("status = %q", got)
	}
}

func TestProvisionBootstrapServer_FailureCarriesManualStep(t *testing.T) {
	defer stubProjectServerInit("", errTestProvision)()
	dir := filepath.Join(t.TempDir(), "codega")
	got := provisionBootstrapServer(dir)
	if !strings.HasPrefix(got, "dev server setup failed: ") {
		t.Errorf("status = %q, want the failure up front", got)
	}
	if !strings.Contains(got, "`omni project-server init "+dir+"`") {
		t.Errorf("status = %q, want the manual one-liner", got)
	}
}

func TestServerURLLine_ParsesInitOutput(t *testing.T) {
	out := "project server ready: /tmp/codega\n  database: omni_codega\n  PORT=8082\n  serverURL=http://127.0.0.1:8082/query\n  registered in /home/u/.config/omni/projects\n"
	m := serverURLLine.FindStringSubmatch(out)
	if m == nil || m[1] != "http://127.0.0.1:8082/query" {
		t.Errorf("match = %v", m)
	}
	if serverURLLine.FindStringSubmatch("no machine lines here") != nil {
		t.Error("matched output with no serverURL line")
	}
}

// TestDefaultProjectServerInit_MissingBinary: with OMNI_BIN pointing at
// nothing runnable, the error must say what to run, not dump exec noise.
func TestDefaultProjectServerInit_MissingBinary(t *testing.T) {
	t.Setenv("OMNI_BIN", filepath.Join(t.TempDir(), "no-such-omni"))
	_, err := defaultProjectServerInit(t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "omni project-server init") {
		t.Errorf("err = %v, want the actionable command", err)
	}
}
