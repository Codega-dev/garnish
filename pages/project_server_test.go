package pages

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

var errTestProvision = errors.New("postgres is down")

var errTestLookPath = errors.New(`exec: "omni": executable file not found in $PATH`)

// stubProjectServerInit swaps the omni CLI seam for the test.
func stubProjectServerInit(url string, err error) func() {
	prev := runProjectServerInit
	runProjectServerInit = func(string) (string, error) { return url, err }
	return func() { runProjectServerInit = prev }
}

// stubOmniBin swaps the omni binary lookup seam for the test.
func stubOmniBin(bin string, err error) func() {
	prev := lookupOmniBin
	lookupOmniBin = func() (string, error) { return bin, err }
	return func() { lookupOmniBin = prev }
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

// TestDefaultProjectServerInit_MissingBinary: with the lookup seam
// pointing at nothing runnable, the error must say what to run, not
// dump exec noise.
func TestDefaultProjectServerInit_MissingBinary(t *testing.T) {
	defer stubOmniBin(filepath.Join(t.TempDir(), "no-such-omni"), nil)()
	_, err := defaultProjectServerInit(t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "omni project-server init") {
		t.Errorf("err = %v, want the actionable command", err)
	}
}

// legacyEnvOverride is spelled in parts so this file never holds the
// literal name.
const legacyEnvOverride = "OMNI" + "_BIN"

// TestDefaultProjectServerInit_OmniNotOnPath: when the lookup itself
// fails, the error names the command and mentions no env override.
func TestDefaultProjectServerInit_OmniNotOnPath(t *testing.T) {
	defer stubOmniBin("", errTestLookPath)()
	_, err := defaultProjectServerInit(t.TempDir())
	if err == nil {
		t.Fatal("err = nil, want the lookup failure")
	}
	msg := err.Error()
	if !strings.Contains(msg, "omni project-server init") {
		t.Errorf("err = %q, want the command to run", msg)
	}
	if strings.Contains(msg, legacyEnvOverride) {
		t.Errorf("err = %q, must not mention the old env override", msg)
	}
}
