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
// folder of their own inside a temporary one, and package realomni ends the server.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"example.com/garnish/internal/realomni"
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

const testsWithin = 10 * time.Minute // one package's tests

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
	server := realomni.Test{Omni: omni, Dir: tmp, Name: "TestWikiE2EHold", HoldEnv: "OMNI_E2E_HOLD"}
	buildServer, err := server.Command()
	if err != nil {
		return err
	}
	builds := []*exec.Cmd{buildServer}
	packages := []string{"pages", "wikipage"} // wikipage's ends with the server's wiki changed for good
	if len(command) > 0 {
		packages = nil
	}
	for _, pkg := range packages {
		builds = append(builds, realomni.In(root, "go", "test", "-c", "-tags", "wikireal", "-o", bin(pkg), "./"+pkg))
	}
	if err := realomni.Build(ctx, builds); err != nil {
		return err
	}
	fmt.Printf("built in %v\n", time.Since(began).Round(time.Second))

	details, stopServer, err := server.Hold(ctx)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, stopServer(err != nil)) }()
	fmt.Printf("the server is up after %v\n", time.Since(began).Round(time.Second))

	handed := wikireal.Handoff{Details: details, Shots: shots}
	if len(command) > 0 {
		dir, err := platform.UserCacheDir()
		if err != nil {
			return err
		}
		handoff := wikireal.HandoffFile(dir)
		if err := realomni.WriteHandoff(handoff, handed); err != nil {
			return err
		}
		defer func() { err = errors.Join(err, os.Remove(handoff)) }()
		cmd := exec.CommandContext(ctx, command[0], command[1:]...)
		cmd.Env, cmd.Stdout, cmd.Stderr = platform.Environ(), os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("%s: %w", command[0], err)
		}
		fmt.Printf("done after %v\n", time.Since(began).Round(time.Second))
		return nil
	}
	env, remove, err := realomni.TestHome(runtime.GOOS, filepath.Join(tmp, "home"), handed)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, remove()) }()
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
