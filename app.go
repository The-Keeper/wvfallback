// Package wvfallback renders a web UI in a native WebView when possible and
// transparently falls back to a Chromium-based browser driven over the Chrome
// DevTools Protocol (CDP).
//
// The embedded WebView backend is only compiled in when the "wv_native" build
// tag is used. Without that tag the package has no cgo or native GUI
// dependencies and always uses the CDP fallback.
package wvfallback

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"
)

// Backend selects which web UI implementation to use.
type Backend string

const (
	// BackendAuto uses the native WebView if it is compiled in and a display is
	// available, otherwise it falls back to CDP. This is the zero value.
	BackendAuto Backend = ""

	// BackendWebView requires the native WebView backend. It fails instead of
	// falling back when the backend was not compiled in.
	BackendWebView Backend = "webview"

	// BackendCDP requires the Chromium/Chrome CDP backend. It never uses the
	// native WebView.
	BackendCDP Backend = "cdp"
)

// Options configures a web UI window.
type Options struct {
	// URL is the page to display. It is required.
	URL string

	// Title is the initial window title for the native WebView. The CDP backend
	// uses the document title instead.
	Title string

	// Width and Height are the initial window size in pixels. They default to
	// 1024x768.
	Width  int
	Height int

	// Debug enables developer tools where the backend supports it.
	Debug bool

	// Backend selects the implementation. The zero value is BackendAuto.
	Backend Backend

	// BrowserPath is an optional path to a Chromium-based browser. When empty,
	// the CDP backend searches PATH and common install locations.
	BrowserPath string

	// BrowserArgs are extra command-line arguments for the CDP browser. The
	// isolation and DevTools arguments managed by this package are appended
	// afterwards.
	BrowserArgs []string

	// DataDir is the browser profile directory for the CDP backend. When empty a
	// temporary, isolated profile is created and removed on exit. Supplying a
	// directory leaves it in place after exit.
	DataDir string

	// KeepDataDir keeps the automatically created temporary profile for
	// debugging. It has no effect when DataDir is set.
	KeepDataDir bool

	// StartTimeout bounds how long the CDP backend waits for the browser's
	// DevTools endpoint. It defaults to 20 seconds.
	StartTimeout time.Duration
}

func (o Options) withDefaults() Options {
	if o.Width == 0 {
		o.Width = 1024
	}
	if o.Height == 0 {
		o.Height = 768
	}
	if o.StartTimeout <= 0 {
		o.StartTimeout = 20 * time.Second
	}
	if o.Title == "" {
		o.Title = "wvfallback"
	}
	return o
}

func (o Options) validate() error {
	if strings.TrimSpace(o.URL) == "" {
		return errors.New("wvfallback: Options.URL is required")
	}
	if o.Width < 0 || o.Height < 0 {
		return errors.New("wvfallback: Options.Width and Options.Height must not be negative")
	}
	switch o.Backend {
	case BackendAuto, BackendWebView, BackendCDP:
	default:
		return fmt.Errorf("wvfallback: unknown backend %q (use BackendAuto, BackendWebView, or BackendCDP)", o.Backend)
	}
	return nil
}

// backend is the common implementation interface.
type backend interface {
	name() Backend
	run() error
	eval(ctx context.Context, script string) error
	terminate()
}

// App is a running, or ready-to-run, web UI window.
type App struct {
	opts Options
	impl backend

	mu      sync.Mutex
	running bool
	ran     bool

	terminateOnce sync.Once
}

// New creates the web UI using the best available backend.
//
// With the native WebView backend, call New and Run from the main goroutine:
// GUI toolkits generally require it. The CDP backend has no such restriction.
func New(opts Options) (*App, error) {
	opts = opts.withDefaults()
	if err := opts.validate(); err != nil {
		return nil, err
	}

	impl, err := selectBackend(opts)
	if err != nil {
		return nil, err
	}

	return &App{opts: opts, impl: impl}, nil
}

// Run creates the web UI and blocks until its window is closed.
func Run(opts Options) error {
	app, err := New(opts)
	if err != nil {
		return err
	}
	return app.Run()
}

// Run blocks until the window is closed. It may only be called once.
func (a *App) Run() error {
	a.mu.Lock()
	if a.ran {
		a.mu.Unlock()
		return errors.New("wvfallback: Run has already been called")
	}
	a.ran = true
	a.running = true
	a.mu.Unlock()

	err := a.impl.run()

	a.mu.Lock()
	a.running = false
	a.mu.Unlock()
	return err
}

// Eval evaluates JavaScript in the page. With the native WebView backend the
// script is queued on the UI thread and the result is not returned. With the
// CDP backend it waits for the result and reports JavaScript exceptions.
func (a *App) Eval(script string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return a.EvalContext(ctx, script)
}

// EvalContext is like Eval but respects ctx.
func (a *App) EvalContext(ctx context.Context, script string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return a.impl.eval(ctx, script)
}

// Terminate asks the window to close. It is safe to call from any goroutine and
// more than once.
func (a *App) Terminate() {
	a.terminateOnce.Do(a.impl.terminate)
}

// Backend reports the backend that was selected.
func (a *App) Backend() Backend {
	return a.impl.name()
}

func selectBackend(opts Options) (backend, error) {
	switch opts.Backend {
	case BackendWebView:
		impl, err := newNativeBackend(opts)
		if err != nil {
			return nil, &NoWebUIError{NativeReason: nativeFailureReason(err)}
		}
		return impl, nil
	case BackendCDP:
		impl, err := newCDPBackend(opts)
		if err != nil {
			return nil, &NoWebUIError{BrowserErr: err, Searched: browserSearchList()}
		}
		return impl, nil
	}

	var nativeReason string
	if !nativeCompiled {
		nativeReason = nativeUnavailableReason()
	} else if !displayAvailable() {
		nativeReason = "no graphical display was detected (DISPLAY and WAYLAND_DISPLAY are unset)"
	} else {
		impl, err := newNativeBackend(opts)
		if err == nil {
			return impl, nil
		}
		nativeReason = nativeFailureReason(err)
	}

	impl, err := newCDPBackend(opts)
	if err == nil {
		return impl, nil
	}
	return nil, &NoWebUIError{
		NativeReason: nativeReason,
		BrowserErr:   err,
		Searched:     browserSearchList(),
	}
}

func nativeFailureReason(err error) string {
	if err == nil {
		return ""
	}
	return strings.TrimPrefix(err.Error(), "wvfallback: ")
}

func displayAvailable() bool {
	if runtime.GOOS != "linux" && runtime.GOOS != "freebsd" && runtime.GOOS != "openbsd" && runtime.GOOS != "netbsd" {
		return true
	}
	return os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != ""
}
