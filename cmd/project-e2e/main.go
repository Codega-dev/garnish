// Command project-e2e proves projects in the browser build against a real omni server.
//
//	go run ./cmd/project-e2e [-omni ../omni] [-garnish checkout | -app folder]
//		[-run pattern] [-browser pattern] [-shots folder] [-keep]
//
// It has a server set up with the auth, git and wiki plugins, a repository with wiki
// pages and two small projects, and people of every role (package realomni, and
// testdata/hold_test.go.txt, which is laid over omni's own end-to-end test). It
// publishes the web app of a garnish checkout there with omni's command, as production
// does, and then runs
//
//   - the sync engine from Go: TestReal in app/projectsync, built with the tag wikireal;
//   - the web app in Chromium: browser/steps.mjs, which needs Node and an installed
//     Playwright.
//
// docs/kb/tools/project-e2e.md says what they need and what the steps are.
//
// **invariant:** nothing is left behind, whatever happens: files go to one temporary
// folder, the tests and the browser end with this program, and package realomni ends
// the server.
// **invariant:** the omni and garnish checkouts it is given are only read; -garnish's
// web app is built into the temporary folder.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"example.com/garnish/internal/realomni"
	"example.com/garnish/wikipage/wikireal"
	"example.com/omni/platform"
	"github.com/ricochet2200/glimmer/themes"
)

type options struct {
	omni, garnish, app, shots string
	run, browser              string
	keep                      bool
}

func main() {
	var o options
	flag.StringVar(&o.omni, "omni", filepath.Join("..", "omni"), "omni's checkout")
	flag.StringVar(&o.garnish, "garnish", ".", "the garnish checkout whose web app is built")
	flag.StringVar(&o.app, "app", "", "a folder with a built web app, instead of -garnish")
	flag.StringVar(&o.shots, "shots", "", "a folder for pictures, made when it is not there")
	flag.StringVar(&o.run, "run", ".", "which steps of the sync engine, as go test -run takes the part after TestReal/; \"\" for none")
	flag.StringVar(&o.browser, "browser", ".", "which steps in the browser, a regular expression for their names; \"\" for none")
	flag.BoolVar(&o.keep, "keep", false, "keep the server after the steps, until Ctrl-C or 35 minutes are over")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := e2e(ctx, o); err != nil {
		fmt.Fprintln(os.Stderr, "project-e2e:", err)
		os.Exit(1)
	}
}

const (
	testsWithin = 15 * time.Minute
	pkg         = "app/projectsync"
	here        = "cmd/project-e2e"
)

func e2e(ctx context.Context, o options) (err error) {
	began := time.Now()
	say := func(what string) { fmt.Printf("%s after %v\n", what, time.Since(began).Round(time.Second)) }
	root, err := os.Getwd()
	if err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(root, here, "testdata")); err != nil {
		return fmt.Errorf("run it from garnish's folder: %w", err)
	}
	for _, p := range []*string{&o.omni, &o.garnish, &o.app, &o.shots} {
		if *p != "" {
			if *p, err = filepath.Abs(*p); err != nil {
				return err
			}
		}
	}
	if o.shots != "" {
		if err := os.MkdirAll(o.shots, 0o755); err != nil {
			return err
		}
	}
	if o.browser != "" && os.Getenv("PLAYWRIGHT") == "" {
		return errors.New(`PLAYWRIGHT must name the folder of an installed Playwright, or -browser "" skip the browser`)
	}
	tmp, err := os.MkdirTemp("", "garnish-project-e2e-")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(tmp)) }()

	seed := filepath.Join(tmp, "repo")
	if err := writeSeed(seed, filepath.Join(root, here, "testdata", "repo")); err != nil {
		return err
	}
	overlay, err := os.ReadFile(filepath.Join(root, here, "testdata", "hold_test.go.txt"))
	if err != nil {
		return err
	}
	server := realomni.Test{Omni: o.omni, Dir: tmp, Name: "TestProjectE2EHold", HoldEnv: "PROJECT_E2E_HOLD",
		Env: []string{"PROJECT_E2E_SEED=" + seed}, Overlay: string(overlay)}
	buildServer, err := server.Command()
	if err != nil {
		return err
	}
	builds, tests := []*exec.Cmd{buildServer}, filepath.Join(tmp, "sync.test")
	if o.run != "" {
		builds = append(builds, realomni.In(root, "go", "test", "-c", "-tags", "wikireal", "-o", tests, "./"+pkg))
	}
	if o.browser != "" && o.app == "" {
		o.app = filepath.Join(tmp, "app")
		app := realomni.In(o.garnish, "bash", filepath.Join("scripts", "build-webapp.sh"), o.app)
		app.Env = append(platform.Environ(), "BROTLI_QUALITY=1")
		builds = append(builds, app)
	}
	if err := realomni.Build(ctx, builds); err != nil {
		return err
	}
	say("built")

	details, stopServer, err := server.Hold(ctx)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, stopServer(err != nil && ctx.Err() == nil)) }()
	say("the server is up")

	// All steps run, whichever fails: the two halves do not depend on each other.
	var failed error
	if o.run != "" {
		env, remove, err := realomni.TestHome(runtime.GOOS, filepath.Join(tmp, "home"), wikireal.Handoff{Details: details, Shots: o.shots})
		if err != nil {
			return err
		}
		defer func() { _ = remove() }()
		if err := child(ctx, filepath.Join(root, pkg), env, tests, "-test.run", "^TestReal$/"+o.run, "-test.v", "-test.count=1", "-test.timeout", testsWithin.String()); err != nil {
			failed = fmt.Errorf("the sync engine: %w", err)
		}
		say("the sync engine is done")
	}
	if o.browser != "" && ctx.Err() == nil {
		if err := publish(ctx, details, o.app); err != nil {
			return errors.Join(failed, err)
		}
		say("the web app is published")
		steps := filepath.Join(root, here, "browser", "steps.mjs")
		dark, err := json.Marshal(themes.DarkTokens())
		if err != nil {
			return err
		}
		darkFile := filepath.Join(tmp, "dark.json")
		if err := os.WriteFile(darkFile, dark, 0o600); err != nil {
			return err
		}
		vars := []string{"PROJECT_E2E_DETAILS=" + details, "PROJECT_E2E_DARK=" + darkFile, "PROJECT_E2E_SHOTS=" + o.shots}
		env := append(platform.Environ(), vars...)
		if err := child(ctx, root, env, "node", steps, o.browser); err != nil {
			failed = errors.Join(failed, fmt.Errorf("the browser: %w", err))
		}
		if o.keep {
			fmt.Printf("again: %s node %s <pattern>\n", strings.Join(vars, " "), steps)
		}
	}
	if o.keep && ctx.Err() == nil {
		fmt.Println("the server stays until Ctrl-C; its address and people are in", details)
		select {
		case <-ctx.Done():
		case <-time.After(34 * time.Minute):
		}
		return failed
	}
	say("done")
	return errors.Join(failed, ctx.Err())
}

// child runs a program with this one's output. When ctx ends it is asked to end, which
// a browser script does by closing its browsers, and killed a while after.
func child(ctx context.Context, dir string, env []string, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir, cmd.Env, cmd.Stdout, cmd.Stderr = dir, env, os.Stdout, os.Stderr
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = 15 * time.Second
	return cmd.Run()
}

// publish has omni publish the web app in dir at "/", with its own command.
func publish(ctx context.Context, details, dir string) error {
	var s wikireal.Server
	raw, err := os.ReadFile(details)
	if err == nil {
		err = json.Unmarshal(raw, &s)
	}
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.Control+"/app?"+url.Values{"dir": {dir}}.Encode(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+s.Secret)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		said, _ := io.ReadAll(res.Body)
		return fmt.Errorf("publishing the web app: %s: %s", res.Status, said)
	}
	return nil
}

// writeSeed puts what the repository starts with beside omni's wiki pages into dir: the
// projects in from, and a file larger than the engine loads.
func writeSeed(dir, from string) error {
	if err := os.CopyFS(dir, os.DirFS(from)); err != nil {
		return err
	}
	survey := make([]byte, 5<<20+1)
	rand.New(rand.NewSource(1)).Read(survey) // the same in every run
	return os.WriteFile(filepath.Join(dir, "projects", "tides", "assets", "survey.bin"), survey, 0o600)
}
