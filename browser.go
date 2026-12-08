package wvfallback

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// browserCommands are executable names looked up in PATH, in preference order.
func browserCommands() []string {
	switch runtime.GOOS {
	case "windows":
		return []string{
			"chrome.exe",
			"chromium.exe",
			"msedge.exe",
			"brave.exe",
			"vivaldi.exe",
		}
	case "darwin":
		return []string{
			"chromium",
			"google-chrome",
			"google-chrome-stable",
			"microsoft-edge",
			"brave-browser",
			"vivaldi",
		}
	default:
		return []string{
			"chromium",
			"chromium-browser",
			"google-chrome",
			"google-chrome-stable",
			"google-chrome-beta",
			"google-chrome-unstable",
			"microsoft-edge",
			"microsoft-edge-stable",
			"brave-browser",
			"vivaldi",
			"ungoogled-chromium",
			"chrome",
		}
	}
}

// browserAbsolutePaths are common install locations that are not normally on
// PATH (mainly macOS app bundles and Windows Program Files).
func browserAbsolutePaths() []string {
	var paths []string

	switch runtime.GOOS {
	case "darwin":
		apps := [][2]string{
			{"Google Chrome", "Google Chrome"},
			{"Chromium", "Chromium"},
			{"Microsoft Edge", "Microsoft Edge"},
			{"Brave Browser", "Brave Browser"},
			{"Vivaldi", "Vivaldi"},
		}
		roots := []string{"/Applications"}
		if home, err := os.UserHomeDir(); err == nil {
			roots = append(roots, filepath.Join(home, "Applications"))
		}
		for _, root := range roots {
			for _, app := range apps {
				paths = append(paths, filepath.Join(root, app[0]+".app", "Contents", "MacOS", app[1]))
			}
		}
	case "windows":
		roots := []string{
			os.Getenv("PROGRAMFILES"),
			os.Getenv("PROGRAMFILES(X86)"),
			os.Getenv("LOCALAPPDATA"),
		}
		relatives := []string{
			filepath.Join("Google", "Chrome", "Application", "chrome.exe"),
			filepath.Join("Chromium", "Application", "chrome.exe"),
			filepath.Join("Microsoft", "Edge", "Application", "msedge.exe"),
			filepath.Join("BraveSoftware", "Brave-Browser", "Application", "brave.exe"),
			filepath.Join("Vivaldi", "Application", "vivaldi.exe"),
		}
		for _, root := range roots {
			if strings.TrimSpace(root) == "" {
				continue
			}
			for _, rel := range relatives {
				paths = append(paths, filepath.Join(root, rel))
			}
		}
	}

	return paths
}

// browserSearchList returns a human-readable list of what discovery checked.
func browserSearchList() []string {
	list := append([]string{}, browserCommands()...)
	list = append(list, browserAbsolutePaths()...)
	return list
}

// findBrowser returns an executable path for a Chromium-based browser. When
// explicit is set it is the only candidate.
func findBrowser(explicit string) (string, error) {
	if explicit != "" {
		path, err := exec.LookPath(explicit)
		if err != nil {
			return "", fmt.Errorf("%w at explicitly configured path %q: %v", ErrBrowserNotFound, explicit, err)
		}
		return path, nil
	}

	for _, name := range browserCommands() {
		if path, err := exec.LookPath(name); err == nil {
			return path, nil
		}
	}
	for _, path := range browserAbsolutePaths() {
		if isExecutable(path) {
			return path, nil
		}
	}

	return "", fmt.Errorf(
		"%w (checked PATH for %s and common install locations); "+
			"install Chromium or Google Chrome, or set Options.BrowserPath",
		ErrBrowserNotFound,
		strings.Join(browserCommands(), ", "),
	)
}

func isExecutable(path string) bool {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return false
	}
	if runtime.GOOS == "windows" {
		return true
	}
	return info.Mode()&0o111 != 0
}
