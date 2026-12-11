//go:build !js

package main

import (
	"os/exec"
	"runtime"

	"github.com/ricochet2200/glimmer/browser"
)

// initBrowser wires glimmer's URL-opener seam to the host OS so external links
// (http(s), mailto) open in the user's default browser / mail client. Without
// this adapter glimmer's browser.OpenURL reports "no opener installed" and the
// editor / Link widget leave external links inert.
func initBrowser() {
	browser.SetOpener(func(url string) error {
		var cmd *exec.Cmd
		switch runtime.GOOS {
		case "windows":
			// rundll32 hands the URL to the registered protocol handler.
			cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
		case "darwin":
			cmd = exec.Command("open", url)
		default:
			cmd = exec.Command("xdg-open", url)
		}
		return cmd.Start()
	})
}
