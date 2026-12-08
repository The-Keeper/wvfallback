package wvfallback

import (
	"errors"
	"fmt"
	"strings"
)

var (
	// ErrNoWebUI is returned when neither the embedded WebView backend nor a
	// Chromium-based browser is available to render the UI.
	ErrNoWebUI = errors.New("wvfallback: no usable web UI backend available")

	// ErrBrowserNotFound is returned when browser discovery cannot find a
	// Chromium-based browser.
	ErrBrowserNotFound = errors.New("wvfallback: no Chromium-based browser found")

	// ErrBrowserStart is returned when a browser was found but could not be
	// started or did not expose a usable DevTools endpoint.
	ErrBrowserStart = errors.New("wvfallback: failed to start browser")

	// ErrBrowserExit is returned when the browser exits unexpectedly after the
	// UI was already running.
	ErrBrowserExit = errors.New("wvfallback: browser exited unexpectedly")

	// ErrJSEval is returned when JavaScript evaluation fails in the CDP
	// backend.
	ErrJSEval = errors.New("wvfallback: JavaScript evaluation failed")
)

// NoWebUIError explains exactly which UI backends were tried and what the
// caller can do about it. It unwraps to ErrNoWebUI.
type NoWebUIError struct {
	// NativeReason describes why the embedded WebView backend was not used.
	NativeReason string
	// BrowserErr is the discovery or startup error for the CDP fallback.
	BrowserErr error
	// Searched lists the browser executable names (and well-known locations)
	// that were checked.
	Searched []string
}

func (e *NoWebUIError) Error() string {
	var b strings.Builder
	b.WriteString(ErrNoWebUI.Error())

	if reason := strings.TrimSpace(e.NativeReason); reason != "" {
		b.WriteString(": embedded WebView is unavailable (")
		b.WriteString(strings.TrimSuffix(reason, "."))
		b.WriteString(")")
	} else {
		b.WriteString(": embedded WebView is unavailable")
	}

	if e.BrowserErr != nil {
		b.WriteString("; CDP fallback failed (")
		b.WriteString(strings.TrimSuffix(e.BrowserErr.Error(), "."))
		b.WriteString(")")
	} else {
		b.WriteString("; CDP fallback was not attempted")
	}

	if len(e.Searched) > 0 {
		b.WriteString("; browsers searched: ")
		b.WriteString(strings.Join(e.Searched, ", "))
	}

	switch {
	case e.BrowserErr == nil:
		b.WriteString(". Rebuild with `-tags wv_native`, or allow the CDP fallback ")
		b.WriteString("(BackendAuto or BackendCDP)")
	case errors.Is(e.BrowserErr, ErrBrowserStart):
		b.WriteString(". The browser executable was found but could not be started; ")
		b.WriteString("check the browser output above, or pass Options.BrowserArgs ")
		b.WriteString("(for example --no-sandbox when running in a container)")
	default:
		b.WriteString(". To fix this, install WebKitGTK and rebuild with `-tags wv_native`, ")
		b.WriteString("install Chromium or Google Chrome in PATH, or set Options.BrowserPath ")
		b.WriteString("to a Chromium-based browser executable")
	}

	return b.String()
}

// Unwrap makes errors.Is(err, ErrNoWebUI) work for all backend failures.
func (e *NoWebUIError) Unwrap() error { return ErrNoWebUI }

func withBrowserLogs(err error, logs string) error {
	if tail := strings.TrimSpace(logs); tail != "" {
		return fmt.Errorf("%w\nbrowser output:\n%s", err, tail)
	}
	return err
}

func browserStartError(path string, err error, logs string) error {
	return withBrowserLogs(fmt.Errorf("%w %q: %v", ErrBrowserStart, path, err), logs)
}

func browserTimeoutError(path string, timeout string, logs string) error {
	return withBrowserLogs(
		fmt.Errorf("%w %q: DevTools endpoint did not become ready within %s", ErrBrowserStart, path, timeout),
		logs,
	)
}

func browserEndpointError(path string, err error, logs string) error {
	return withBrowserLogs(fmt.Errorf("%w %q: %v", ErrBrowserStart, path, err), logs)
}
