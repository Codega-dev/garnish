package pages

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"time"
)

// This file is the designer's half of new-project server provisioning: a
// Bootstrap project needs a dev server (database, port, .env binding,
// workspace registration), and the omni CLI owns that knowledge —
// including Postgres credentials the designer never sees. So the dialog
// shells `omni project-server init` instead of reimplementing it.
//
// runProjectServerInit is the seam: tests override it, production shells
// the CLI. It returns the provisioned query URL.
var runProjectServerInit = defaultProjectServerInit

// projectServerInitTimeout bounds the provision: a local CREATE DATABASE
// plus file writes — anything slower is a broken Postgres, not patience.
const projectServerInitTimeout = 60 * time.Second

// serverURLLine matches the machine line `omni project-server init`
// prints last (see cmd/omni/projectserver.go).
var serverURLLine = regexp.MustCompile(`(?m)^\s*serverURL=(\S+)\s*$`)

// lookupOmniBin resolves the omni binary; tests replace it to point at
// a fixed path or to fail the lookup.
var lookupOmniBin = func() (string, error) { return exec.LookPath("omni") }

// defaultProjectServerInit runs `omni project-server init <dir>` and
// reports the provisioned query URL. OMNI_BIN overrides the binary path
// (tests, hermetic dev); otherwise "omni" resolves from PATH.
func defaultProjectServerInit(dir string) (string, error) {
	bin, err := lookupOmniBin()
	if err != nil {
		return "", fmt.Errorf("omni not on PATH: run `omni project-server init` once it is installed: %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), projectServerInitTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "project-server", "init", dir)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		tail := stderr.String()
		if tail == "" {
			tail = stdout.String()
		}
		return "", fmt.Errorf("omni project-server init: %v: %s", err, tail)
	}
	m := serverURLLine.FindStringSubmatch(stdout.String())
	if m == nil {
		return "", fmt.Errorf("omni project-server init printed no serverURL line")
	}
	return m[1], nil
}

// provisionBootstrapServer provisions the dev server for a freshly
// scaffolded Bootstrap project. It never fails the creation — the
// project stands on its own — so it returns a status suffix carrying
// either the URL or the one-liner that finishes the job by hand.
func provisionBootstrapServer(dir string) string {
	url, err := runProjectServerInit(dir)
	if err != nil {
		return "dev server setup failed: " + err.Error() +
			" — run `omni project-server init " + dir + "` once Postgres is up"
	}
	return "dev server " + url
}
