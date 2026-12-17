//go:build !js

package openurl

import (
	"os"
	"os/exec"
	"runtime"

	"example.com/omni/platform"
)

// windowsHandler is Windows' protocol handler as WSL sees it, by full path:
// the Windows folders are not on every WSL PATH.
const windowsHandler = "/mnt/c/Windows/System32/rundll32.exe"

// Open hands url to the operating system and does not wait for it.
func Open(url string) error {
	_, err := os.Stat(windowsHandler)
	name, args := command(runtime.GOOS, platform.IsWSL() && err == nil, url)
	return exec.Command(name, args...).Start()
}

// command is the program that opens url. Under WSL that is Windows' own
// handler: the browser lives there, and a WSL distribution usually has no
// xdg-open.
func command(goos string, wsl bool, url string) (string, []string) {
	const handler = "url.dll,FileProtocolHandler"
	switch {
	case goos == "windows":
		return "rundll32", []string{handler, url}
	case goos == "darwin":
		return "open", []string{url}
	case wsl:
		return windowsHandler, []string{handler, url}
	default:
		return "xdg-open", []string{url}
	}
}
