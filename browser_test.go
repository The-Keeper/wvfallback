package wvfallback

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestFindBrowserExplicit(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "my-browser")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	got, err := findBrowser(path)
	if err != nil {
		t.Fatalf("findBrowser(%q): %v", path, err)
	}
	if got != path {
		t.Fatalf("findBrowser(%q) = %q, want %q", path, got, path)
	}
}

func TestFindBrowserExplicitMissing(t *testing.T) {
	_, err := findBrowser(filepath.Join(t.TempDir(), "does-not-exist"))
	if !errors.Is(err, ErrBrowserNotFound) {
		t.Fatalf("error = %v, want ErrBrowserNotFound", err)
	}
	if !strings.Contains(err.Error(), "explicitly configured") {
		t.Fatalf("error should mention the explicit path: %v", err)
	}
}

func TestFindBrowserFromPATH(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("uses a Linux layout with no well-known browser install paths")
	}

	dir := t.TempDir()
	name := browserCommands()[0]
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)

	got, err := findBrowser("")
	if err != nil {
		t.Fatalf("findBrowser: %v", err)
	}
	if got != path {
		t.Fatalf("findBrowser = %q, want %q", got, path)
	}
}

func TestFindBrowserNotFound(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("well-known install paths may contain a real browser on this OS")
	}
	t.Setenv("PATH", t.TempDir())

	_, err := findBrowser("")
	if !errors.Is(err, ErrBrowserNotFound) {
		t.Fatalf("error = %v, want ErrBrowserNotFound", err)
	}
	if !strings.Contains(err.Error(), "Options.BrowserPath") {
		t.Fatalf("error should tell the caller how to fix it: %v", err)
	}
}

func TestNewWithoutAnyBackend(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("well-known install paths may contain a real browser on this OS")
	}
	t.Setenv("PATH", t.TempDir())

	_, err := New(Options{URL: "https://example.com", Backend: BackendCDP})
	if !errors.Is(err, ErrNoWebUI) {
		t.Fatalf("error = %v, want ErrNoWebUI", err)
	}

	var noUI *NoWebUIError
	if !errors.As(err, &noUI) {
		t.Fatalf("error type = %T, want *NoWebUIError", err)
	}
	msg := err.Error()
	for _, want := range []string{
		"no usable web UI backend available",
		"CDP fallback failed",
		"browsers searched",
		"Options.BrowserPath",
	} {
		if !strings.Contains(msg, want) {
			t.Errorf("error message missing %q:\n%s", want, msg)
		}
	}
}

func TestNewValidatesURL(t *testing.T) {
	_, err := New(Options{URL: "  "})
	if err == nil || !strings.Contains(err.Error(), "Options.URL is required") {
		t.Fatalf("error = %v, want URL validation error", err)
	}
}

func TestNewRejectsUnknownBackend(t *testing.T) {
	_, err := New(Options{URL: "https://example.com", Backend: Backend("nope")})
	if err == nil || !strings.Contains(err.Error(), "unknown backend") {
		t.Fatalf("error = %v, want unknown backend error", err)
	}
}
