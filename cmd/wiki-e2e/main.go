// Command wiki-e2e runs the wiki pages against a real omni server.
//
//	go run ./cmd/wiki-e2e [-omni ../omni] [-shots folder] [-run pattern]
//	go run example.com/garnish/cmd/wiki-e2e [-omni ../omni] [-shots folder] command...
//
// It has omni's own end-to-end test set up a server with its auth, git and wiki
// plugins, a repository and people of every role (TestWikiE2EHold in omni's
// cmd/omni), and then runs garnish's tests with the build tag wikireal against it:
// TestRealWiki in wikipage and TestRealWikiEntry in pages. omni's test needs a
// Postgres server it may create databases on, see OMNI_E2E_DATABASE_URL there.
//
// With a command it runs that instead, for another application on wikipage: here, in
// this program's own environment.
//
// Once the server is up, this program writes a handoff file at
// <user cache dir>/garnish-wiki-e2e/server.json, holding the path of the
// file with the server's details in "details" and the folder for pictures
// of the pages in "shots"; package wikireal reads it, and skips when it is
// absent. The handoff file is removed when this program ends.
//
// **invariant:** nothing is left behind, whatever happens. The tests run in a home
// folder of their own inside a temporary one. omni's test ends when it is told to,
// or when this program is gone, and its janitor then removes its processes,
// databases and files.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"example.com/garnish/wikipage/wikireal"
	"example.com/omni/platform"
)

func main() {
	omni := flag.String("omni", filepath.Join("..", "omni"), "omni's checkout")
	shots := flag.String("shots", "", "an existing folder for pictures of the pages")
	run := flag.String("run", "^TestRealWiki", "which tests, as go test -run takes them")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := e2e(ctx, *omni, *shots, *run, flag.Args()); err != nil {
		fmt.Fprintln(os.Stderr, "wiki-e2e:", err)
		os.Exit(1)
	}
}

const (
	setUpWithin = 5 * time.Minute  // a server, from the built programs
	testsWithin = 10 * time.Minute // one package's tests
	endWithin   = time.Minute      // the server, once told
)

func e2e(ctx context.Context, omni, shots, run string, command []string) (err error) {
	began := time.Now()
	root, err := os.Getwd()
	if err != nil {
		return err
	}
	if omni, err = filepath.Abs(omni); err != nil {
		return err
	}
	if shots != "" {
		if shots, err = filepath.Abs(shots); err != nil {
			return err
		}
		if st, err := os.Stat(shots); err != nil || !st.IsDir() {
			return fmt.Errorf("-shots %s: no such folder", shots)
		}
	}
	tmp, err := os.MkdirTemp("", "garnish-wiki-e2e-")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(tmp)) }()
	bin := func(name string) string { return filepath.Join(tmp, name+".test") }
	builds := []*exec.Cmd{in(omni, "go", "test", "-c", "-tags", "e2e", "-o", bin("omni"), "./cmd/omni")}
	packages := []string{"pages", "wikipage"} // wikipage's ends with the server's wiki changed for good
	if len(command) > 0 {
		packages = nil
	}
	for _, pkg := range packages {
		builds = append(builds, in(root, "go", "test", "-c", "-tags", "wikireal", "-o", bin(pkg), "./"+pkg))
	}
	if err := build(ctx, builds); err != nil {
		return err
	}
	fmt.Printf("built in %v\n", time.Since(began).Round(time.Second))

	details, stopServer, err := hold(ctx, bin("omni"), omni, tmp)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, stopServer(err != nil)) }()
	fmt.Printf("the server is up after %v\n", time.Since(began).Round(time.Second))

	home := filepath.Join(tmp, "home")
	if len(command) == 0 {
		if err := os.Mkdir(home, 0o700); err != nil {
			return err
		}
	}
	var handoff string
	if len(command) > 0 {
		dir, err := platform.UserCacheDir()
		if err != nil {
			return err
		}
		handoff = wikireal.HandoffFile(dir)
	} else {
		var own string
		if runtime.GOOS == "windows" || runtime.GOOS == "plan9" {
			if own, err = platform.UserCacheDir(); err != nil {
				return err
			}
		}
		handoff = wikireal.HandoffFile(childrenCacheDir(runtime.GOOS, home, own))
	}
	if err := writeHandoff(handoff, wikireal.Handoff{Details: details, Shots: shots}); err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.Remove(handoff)) }()
	if len(command) > 0 {
		cmd := exec.CommandContext(ctx, command[0], command[1:]...)
		cmd.Env, cmd.Stdout, cmd.Stderr = platform.Environ(), os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("%s: %w", command[0], err)
		}
		fmt.Printf("done after %v\n", time.Since(began).Round(time.Second))
		return nil
	}
	env := append(platform.Environ(), "HOME="+home, "XDG_CONFIG_HOME="+filepath.Join(home, ".config"), "XDG_CACHE_HOME="+filepath.Join(home, ".cache"))
	for _, pkg := range packages {
		cmd := exec.CommandContext(ctx, bin(pkg), "-test.run", run, "-test.v", "-test.count=1", "-test.timeout", testsWithin.String())
		cmd.Dir, cmd.Env, cmd.Stdout, cmd.Stderr = filepath.Join(root, pkg), env, os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("%s: %w", pkg, err)
		}
	}
	fmt.Printf("done after %v\n", time.Since(began).Round(time.Second))
	return nil
}

// childrenCacheDir is the cache directory the test binaries resolve through
// Go's os.UserCacheDir, given the HOME and XDG_* values e2e gives them and
// wiki-e2e's own cache directory.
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

// writeHandoff writes h as JSON at path, creating parent directories.
func writeHandoff(path string, h wikireal.Handoff) error {
	raw, err := json.Marshal(h)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o600)
}

func in(dir, name string, args ...string) *exec.Cmd {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	return cmd
}

// build runs cmds at the same time.
func build(ctx context.Context, cmds []*exec.Cmd) error {
	errs := make([]error, len(cmds))
	var wg sync.WaitGroup
	for i, cmd := range cmds {
		wg.Go(func() {
			if ctx.Err() != nil {
				return
			}
			if out, err := cmd.CombinedOutput(); err != nil {
				errs[i] = fmt.Errorf("%s: %w\n%s", strings.Join(cmd.Args, " "), err, out)
			}
		})
	}
	wg.Wait()
	return errors.Join(append(errs, ctx.Err())...)
}

// hold starts omni's test and waits for the file it writes. stop has it end and
// waits until it has cleaned up; with failed it shows the end of its log.
func hold(ctx context.Context, test, omni, tmp string) (details string, stop func(failed bool) error, err error) {
	details = filepath.Join(tmp, "server.json")
	logFile := filepath.Join(tmp, "omni.log")
	out, err := os.Create(logFile)
	if err != nil {
		return "", nil, err
	}
	defer out.Close()
	cmd := exec.Command(test, "-test.run", "^TestWikiE2EHold$", "-test.v", "-test.timeout", "40m")
	cmd.Dir, cmd.Stdout, cmd.Stderr = filepath.Join(omni, "cmd", "omni"), out, out
	cmd.Env = append(platform.Environ(), "OMNI_E2E_HOLD="+details)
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
