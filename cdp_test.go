package wvfallback

import (
	"strings"
	"testing"
)

func TestParseDevToolsActivePort(t *testing.T) {
	port, err := parseDevToolsActivePort([]byte("9222\n/devtools/browser/abc-123\n"))
	if err != nil {
		t.Fatal(err)
	}
	if port != 9222 {
		t.Fatalf("port = %d, want 9222", port)
	}
}

func TestParseDevToolsActivePortRejectsIncomplete(t *testing.T) {
	if _, err := parseDevToolsActivePort([]byte("9222\n")); err == nil {
		t.Fatal("expected an error for an incomplete file")
	}
}

func TestParseDevToolsActivePortRejectsBadPort(t *testing.T) {
	for _, input := range []string{
		"not-a-port\n/devtools/browser/x\n",
		"0\n/devtools/browser/x\n",
		"70000\n/devtools/browser/x\n",
	} {
		if _, err := parseDevToolsActivePort([]byte(input)); err == nil {
			t.Errorf("expected an error for %q", input)
		}
	}
}

func TestBuildBrowserArgs(t *testing.T) {
	args := buildBrowserArgs(Options{
		URL:         "https://example.com/app",
		Width:       800,
		Height:      600,
		Debug:       true,
		BrowserArgs: []string{"--lang=en-US"},
	}, "/tmp/profile")

	joined := strings.Join(args, "\n")
	for _, want := range []string{
		"--lang=en-US",
		"--user-data-dir=/tmp/profile",
		"--remote-debugging-port=0",
		"--remote-debugging-address=127.0.0.1",
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-background-mode",
		"--window-size=800,600",
		"--auto-open-devtools-for-tabs",
		"--app=https://example.com/app",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("arguments missing %q:\n%s", want, joined)
		}
	}
}

func TestTailBufferKeepsEnd(t *testing.T) {
	buf := newTailBuffer(8)
	if _, err := buf.Write([]byte("0123456789")); err != nil {
		t.Fatal(err)
	}
	if got := buf.String(); got != "23456789" {
		t.Fatalf("String() = %q, want %q", got, "23456789")
	}
}

func TestNoWebUIError(t *testing.T) {
	err := &NoWebUIError{
		NativeReason: "built without native support; rebuild with -tags wv_native",
		BrowserErr:   &testError{"no browser"},
		Searched:     []string{"chromium", "google-chrome"},
	}
	msg := err.Error()
	for _, want := range []string{
		"embedded WebView is unavailable",
		"no browser",
		"chromium, google-chrome",
		"-tags wv_native",
		"Options.BrowserPath",
	} {
		if !strings.Contains(msg, want) {
			t.Errorf("error message missing %q:\n%s", want, msg)
		}
	}
}

type testError struct{ msg string }

func (e *testError) Error() string { return e.msg }
