package remote

import (
	"fmt"
	"net/url"
	"os/exec"
	"runtime"
)

// OpenBrowser opens link in the user's browser.
func OpenBrowser(link string) error {
	if err := browserLink(link); err != nil {
		return err
	}
	var cmd *exec.Cmd
	// #nosec G204 -- fixed binaries, no shell; browserLink allows only an absolute http(s) URL.
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", link)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", link)
	default:
		cmd = exec.Command("xdg-open", link)
	}
	return cmd.Start()
}

// browserLink refuses anything but an absolute http(s) URL: the link comes from the server's metadata, and the
// openers above would also launch file:// paths or other schemes' handlers.
func browserLink(link string) error {
	u, err := url.Parse(link)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return fmt.Errorf("sign-in: refusing to open %q in the browser: not an http(s) URL", link)
	}
	return nil
}
