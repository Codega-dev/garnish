package realomni

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"example.com/garnish/wikipage/wikireal"
	"example.com/omni/platform"
)

const (
	setUpWithin = 5 * time.Minute // a server, from the built programs
	endWithin   = time.Minute     // the server, once told
)

// Test is the test of omni's cmd/omni that holds a server, and where things go.
type Test struct {
	Omni string // omni's checkout, an absolute path
	Dir  string // an existing folder for the built test, its log and the server's details
	Name string // the test, e.g. "TestWikiE2EHold"
	// HoldEnv is the environment variable that tells the test which file to write the
	// server's details to.
	HoldEnv string
	Env     []string // further variables, as "KEY=value"
	// Overlay is the source of a test file that omni does not have, "" for none.
	Overlay string
}

func (x Test) binary() string { return filepath.Join(x.Dir, "omni.test") }

// Command is the command that builds the test, for Build.
func (x Test) Command() (*exec.Cmd, error) {
	args := []string{"test", "-c", "-tags", "e2e", "-o", x.binary()}
	if x.Overlay != "" {
		// The go command wants the name the folder really has.
		pkg, err := filepath.EvalSymlinks(filepath.Join(x.Omni, "cmd", "omni"))
		if err != nil {
			return nil, err
		}
		src, list := filepath.Join(x.Dir, "overlay_test.go"), filepath.Join(x.Dir, "overlay.json")
		raw, err := json.Marshal(map[string]any{"Replace": map[string]string{filepath.Join(pkg, "garnish_overlay_test.go"): src}})
		if err != nil {
			return nil, err
		}
		if err := errors.Join(os.WriteFile(src, []byte(x.Overlay), 0o600), os.WriteFile(list, raw, 0o600)); err != nil {
			return nil, err
		}
		args = append(args, "-overlay", list)
	}
	return In(x.Omni, "go", append(args, "./cmd/omni")...), nil
}

// In is a command that runs in dir.
func In(dir, name string, args ...string) *exec.Cmd {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	return cmd
}

// Build runs cmds at the same time and returns when all have ended, which it asks them
// to do when ctx is over.
//
// **On error:** every failed command's, with what it said.
func Build(ctx context.Context, cmds []*exec.Cmd) error {
	errs := make([]error, len(cmds))
	var wg sync.WaitGroup
	for i, cmd := range cmds {
		wg.Go(func() {
			if ctx.Err() != nil {
				return
			}
			var out bytes.Buffer
			cmd.Stdout, cmd.Stderr = &out, &out
			err := cmd.Start()
			if err == nil {
				stop := context.AfterFunc(ctx, func() { _ = cmd.Process.Signal(os.Interrupt) })
				err = cmd.Wait()
				stop()
			}
			if err != nil {
				errs[i] = fmt.Errorf("%s: %w\n%s", strings.Join(cmd.Args, " "), err, out.Bytes())
			}
		})
	}
	wg.Wait()
	return errors.Join(append(errs, ctx.Err())...)
}

// Hold starts the built test and waits for the file with the server's details, which
// it answers. stop ends the test and waits until it has cleaned up; with failed it
// shows the end of its log.
func (x Test) Hold(ctx context.Context) (details string, stop func(failed bool) error, err error) {
	details = filepath.Join(x.Dir, "server.json")
	logFile := filepath.Join(x.Dir, "omni.log")
	out, err := os.Create(logFile)
	if err != nil {
		return "", nil, err
	}
	defer out.Close()
	cmd := exec.Command(x.binary(), "-test.run", "^"+x.Name+"$", "-test.v", "-test.timeout", "40m")
	cmd.Dir, cmd.Stdout, cmd.Stderr = filepath.Join(x.Omni, "cmd", "omni"), out, out
	cmd.Env = append(append(platform.Environ(), x.Env...), x.HoldEnv+"="+details)
	cmd.SysProcAttr = ownGroup() // Ctrl-C is for this program, which then ends it
	if err := cmd.Start(); err != nil {
		return "", nil, err
	}
	ended := make(chan error, 1)
	go func() { ended <- cmd.Wait() }()
	log := func() string {
		raw, _ := os.ReadFile(logFile)
		lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
		return strings.Join(lines[max(0, len(lines)-60):], "\n")
	}
	stop = func(failed bool) error {
		if failed {
			fmt.Fprintf(os.Stderr, "--- the end of omni's log\n%s\n", log())
		}
		if askToStop(details) != nil {
			_ = cmd.Process.Signal(syscall.SIGTERM) // its janitor cleans up all the same
		}
		select {
		case err := <-ended:
			if err != nil && !failed {
				return fmt.Errorf("omni's side: %w\n%s", err, log())
			}
			return nil
		case <-time.After(endWithin):
			_ = cmd.Process.Kill()
			return errors.New("omni's side did not end when told to")
		}
	}
	for limit := time.After(setUpWithin); ; {
		if _, err := os.Stat(details); err == nil {
			return details, stop, nil
		}
		select {
		case err := <-ended:
			return "", nil, fmt.Errorf("omni's side ended before the server was up: %w\n%s", errors.Join(err, errors.New("no connection details")), log())
		case <-limit:
			return "", nil, errors.Join(errors.New("the server was not up in time"), stop(true))
		case <-ctx.Done():
			return "", nil, errors.Join(ctx.Err(), stop(false))
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func askToStop(details string) error {
	var s wikireal.Server
	raw, err := os.ReadFile(details)
	if err == nil {
		err = json.Unmarshal(raw, &s)
	}
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPost, s.Control+"/stop", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+s.Secret)
	res, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		return err
	}
	return res.Body.Close()
}

// WriteHandoff writes h as JSON at path (wikireal.HandoffFile), creating the folders
// above it.
func WriteHandoff(path string, h wikireal.Handoff) error {
	raw, err := json.Marshal(h)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o600)
}

// TestHome makes a home folder at home with h handed off in it, for tests that shall
// neither find nor leave anything in the user's own, and answers their environment.
// remove takes back what had to go elsewhere.
func TestHome(goos, home string, h wikireal.Handoff) (env []string, remove func() error, err error) {
	if err := os.Mkdir(home, 0o700); err != nil {
		return nil, nil, err
	}
	var own string
	if goos == "windows" || goos == "plan9" {
		if own, err = platform.UserCacheDir(); err != nil {
			return nil, nil, err
		}
	}
	file := wikireal.HandoffFile(childrenCacheDir(goos, home, own))
	if err := WriteHandoff(file, h); err != nil {
		return nil, nil, err
	}
	env = append(platform.Environ(), "HOME="+home, "XDG_CONFIG_HOME="+filepath.Join(home, ".config"), "XDG_CACHE_HOME="+filepath.Join(home, ".cache"))
	return env, func() error { return os.Remove(file) }, nil
}

// childrenCacheDir is the cache directory the test binaries resolve through
// Go's os.UserCacheDir, given the HOME and XDG_* values TestHome gives them and
// this program's own cache directory.
func childrenCacheDir(goos, home, own string) string {
	switch goos {
	case "darwin", "ios":
		return filepath.Join(home, "Library", "Caches")
	case "windows", "plan9":
		return own
	default:
		return filepath.Join(home, ".cache")
	}
}
