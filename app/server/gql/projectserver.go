package gql

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"example.com/garnish/app/appsettings"
)

// This file owns the per-project omni server binding: which GraphQL server
// the designer talks to follows the open project, not the app-global
// setting. A project binds its server by writing configs/server.json (the
// New Project wizard writes it for existing-server projects); projects
// without one use the global appsettings ServerURL.
//
// The browser build talks to the server its page came from, whatever a project
// says: that server holds the project itself (app/serverproject), and the page's
// content security policy lets it reach no other.
//
// The bearer still comes from app settings in all cases — one SSO identity
// across servers — so a per-server operator token is not supported.

var (
	projectMu  sync.RWMutex
	projectDir string

	// projectsBind is false in the browser build. Tests set it to pose as that.
	projectsBind = !appsettings.InBrowser()
)

// SetProjectDir binds subsequent server resolution to dir's
// configs/server.json. Empty dir clears back to the global setting.
func SetProjectDir(dir string) {
	projectMu.Lock()
	defer projectMu.Unlock()
	projectDir = dir
}

// ProjectDir returns the bound project root, or "" when unbound.
func ProjectDir() string {
	projectMu.RLock()
	defer projectMu.RUnlock()
	return projectDir
}

// ServerURLForProject reads dir's server binding. Empty when the file is
// missing, unreadable, invalid, or blank, and always in the browser build —
// the caller falls back to the app-global setting.
func ServerURLForProject(dir string) string {
	if dir == "" || !projectsBind {
		return ""
	}
	raw, err := os.ReadFile(filepath.Join(dir, "configs", "server.json"))
	if err != nil {
		return ""
	}
	var binding struct {
		ServerURL string `json:"serverURL"`
	}
	if err := json.Unmarshal(raw, &binding); err != nil {
		return ""
	}
	return strings.TrimSpace(binding.ServerURL)
}

// CurrentServerURL resolves the omni server URL for this process: the open
// project's binding wins, the app-global setting is the fallback. Use it
// wherever a server URL is needed so a project switch retargets every
// consumer built from it.
func CurrentServerURL() string {
	if dir := ProjectDir(); dir != "" {
		if url := ServerURLForProject(dir); url != "" {
			return url
		}
	}
	return appsettings.Load().ServerURL
}
