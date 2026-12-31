package auth

import (
	"os/exec"
	"runtime"
)

// openURL opens u in the user's default browser via OS-specific helper.
// Best-effort: caller falls back to printing the URL on error. A var so tests
// can stub the browser.
var openURL = func(u string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", u) //nolint:gosec // intentionally launches OS browser helper for an OAuth URL
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", u) //nolint:gosec // intentionally launches OS browser helper for an OAuth URL
	default:
		cmd = exec.Command("xdg-open", u) //nolint:gosec // intentionally launches OS browser helper for an OAuth URL
	}
	return cmd.Start()
}
