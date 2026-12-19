package runtime

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"syscall"

	"weboniumos/internal/appw"
)

// FindBrowser returns the Chromium-based browser used to show apps.
// WEBONIUM_BROWSER overrides the search.
func FindBrowser() (string, error) {
	if b := os.Getenv("WEBONIUM_BROWSER"); b != "" {
		return b, nil
	}
	for _, name := range []string{"chromium", "chromium-browser", "google-chrome-stable", "google-chrome"} {
		if p, err := exec.LookPath(name); err == nil {
			return p, nil
		}
	}
	return "", fmt.Errorf("no Chromium browser found (install chromium or set WEBONIUM_BROWSER)")
}

// BrowserArgs builds the command line that opens an app in its own window
// with its own private profile.
func BrowserArgs(m *appw.Manifest, url, profileDir string) []string {
	args := []string{
		"--app=" + url,
		"--user-data-dir=" + profileDir,
		"--no-first-run", "--no-default-browser-check",
		"--ozone-platform-hint=auto",
	}
	if w := m.Window; w != nil && w.Width > 0 && w.Height > 0 {
		args = append(args, "--window-size="+strconv.Itoa(w.Width)+","+strconv.Itoa(w.Height))
	}
	return args
}

// Launch starts an installed app in a detached browser window.
func Launch(store *appw.Store, id, appsAddr string) error {
	m, err := store.Manifest(id)
	if err != nil {
		return err
	}
	browser, err := FindBrowser()
	if err != nil {
		return err
	}
	profile := store.ProfileDir(id)
	if err := os.MkdirAll(profile, 0o700); err != nil {
		return err
	}
	cmd := exec.Command(browser, BrowserArgs(m, AppURL(id, appsAddr), profile)...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}
