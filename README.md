# wvfallback

A small Go library for showing a web UI in a desktop window.

It tries to use a native WebView first, and falls back to launching a Chromium
or Chrome browser in a **visible but isolated** window driven over the Chrome
DevTools Protocol (CDP). If neither option is available, it returns a clear,
actionable error instead of failing silently.

```
native WebView (opt-in build tag)  ──unavailable──▶  Chromium/Chrome via CDP
                                                              │
                                                     neither found
                                                              ▼
                                              *NoWebUIError (clear wording)
```

## Install

```sh
go get github.com/The-Keeper/wvfallback
```

The default build is pure Go: no cgo, no GTK/WebKit development packages, and it
always uses the CDP fallback. To enable the native WebView backend, build with
the `wv_native` tag:

```sh
go build -tags wv_native ./...
```

Native backend requirements:

- **Linux**: GTK 3 and WebKitGTK 4.0 development packages, plus a C/C++
  toolchain. Package names are typically `libgtk-3-dev` and
  `libwebkit2gtk-4.0-dev` (the underlying
  [`webview_go`](https://github.com/webview/webview_go) project currently links
  against WebKitGTK 4.0).
- **macOS**: no extra packages; WebKit is part of the system.
- **Windows**: a C toolchain for cgo and the Microsoft Edge WebView2 runtime.

The CDP fallback needs no build tag. It uses a Chromium-based browser found in
`PATH` (chromium, chromium-browser, Google Chrome, Microsoft Edge, Brave,
Vivaldi, ungoogled-chromium) or in common install locations.

## Quick start

```go
package main

import (
	"log"

	wv "github.com/The-Keeper/wvfallback"
)

func main() {
	err := wv.Run(wv.Options{
		URL:    "http://127.0.0.1:8080",
		Title:  "My App",
		Width:  1100,
		Height: 760,
	})
	if err != nil {
		log.Fatal(err)
	}
}
```

For JavaScript calls and graceful shutdown, use `New`/`Run`:

```go
app, err := wv.New(wv.Options{URL: "http://127.0.0.1:8080"})
if err != nil {
	log.Fatal(err)
}

go func() {
	time.Sleep(time.Second)
	_ = app.Eval(`document.body.classList.add("ready")`)
}()

if err := app.Run(); err != nil {
	log.Fatal(err)
}
```

The selected implementation is available as `app.Backend()`
(`BackendWebView` or `BackendCDP`).

> **Main-thread note:** the native WebView backend must be created and run from
> the main goroutine, like most GUI toolkits. The CDP backend has no such
> restriction. Builds without `wv_native` are therefore safe to use anywhere.

## Backend selection

`Options.Backend` controls selection:

| Value              | Behaviour                                                                 |
| ------------------ | ------------------------------------------------------------------------- |
| `BackendAuto`      | Use the native WebView if it is compiled in and a display is available; otherwise use CDP. This is the zero value. |
| `BackendWebView`   | Require the native WebView. Return an error if the binary was built without `wv_native`. |
| `BackendCDP`       | Require a Chromium-based browser. Never use the native WebView.            |

In auto mode, a missing native backend is not an error: the library tries CDP
next. Only if both paths fail does it return `ErrNoWebUI`.

## What the CDP fallback does

The fallback launches the browser as a separate, visible application window with:

- a temporary `--user-data-dir`, so it cannot touch your normal browser profile
- `--remote-debugging-port=0`, so an ephemeral local DevTools port is chosen
- `--app=<URL>`, giving a clean app-style window without browser chrome
- `--no-first-run`, `--no-default-browser-check`, and
  `--disable-background-mode`

The temporary profile is deleted when the browser exits. `Run` blocks until the
window is closed, and `Terminate` closes it.

If you want to keep a profile for debugging, set `Options.DataDir` (the directory
is then left in place), or set `Options.KeepDataDir` for the temporary one.

Extra browser flags can be supplied with `Options.BrowserArgs`. This is useful in
containers:

```go
wv.Options{
	URL:         "http://127.0.0.1:8080",
	BrowserArgs: []string{"--no-sandbox", "--disable-gpu"},
}
```

Only disable the sandbox when you understand the security trade-off.

## Options

| Field          | Default     | Meaning |
| -------------- | ----------- | ------- |
| `URL`          | required    | Page to show. |
| `Title`        | `wvfallback`| Native WebView window title. |
| `Width`        | `1024`      | Initial width in pixels. |
| `Height`       | `768`       | Initial height in pixels. |
| `Debug`        | `false`     | Enable developer tools where supported. |
| `Backend`      | `BackendAuto` | Backend selection. |
| `BrowserPath`  | auto        | Explicit Chromium-based browser executable. |
| `BrowserArgs`  | none        | Extra browser flags for the CDP backend. |
| `DataDir`      | temporary   | Browser profile directory; left in place after exit. |
| `KeepDataDir`  | `false`     | Keep the temporary profile after exit. |
| `StartTimeout` | `20s`       | Maximum wait for the DevTools endpoint. |

## JavaScript

`app.Eval(script)` evaluates JavaScript in the page.

- With CDP, it waits for the result and returns JavaScript exceptions wrapped in
  `ErrJSEval`.
- With the native WebView, evaluation is asynchronous; the backend cannot report
  the script's result or exceptions.

## Errors

When there is no way to show the UI, the error unwraps to `ErrNoWebUI` and is a
`*NoWebUIError`. A typical message looks like:

```
wvfallback: no usable web UI backend available: embedded WebView is unavailable
(this binary was built without native WebView support; rebuild with `-tags wv_native`);
CDP fallback failed (wvfallback: no Chromium-based browser found (checked PATH for
chromium, chromium-browser, ...)); browsers searched: ... . To fix this, install
WebKitGTK and rebuild with `-tags wv_native`, install Chromium or Google Chrome in
PATH, or set Options.BrowserPath to a Chromium-based browser executable
```

Check it with:

```go
if errors.Is(err, wv.ErrNoWebUI) {
	// no embedded WebView and no usable browser
}
```

Other sentinel errors: `ErrBrowserNotFound`, `ErrBrowserStart`,
`ErrBrowserExit`, and `ErrJSEval`.

## Examples

### Minimal

```sh
go run ./examples/basic
```

### Echo + on/off button

A Go server built with [Echo](https://echo.labstack.com/) serving an HTTP toggle
button. The button calls a Go handler, which flips server-side state and returns
JSON; the page updates without a reload.

```sh
cd examples/echo
go run .
```

### Datastar + SSE

A [Datastar](https://data-star.dev/) UI where the toggle sends a backend request
and the Go server answers with Server-Sent Events. The SSE stream patches both
Datastar signals (`on`, `toggles`) and a DOM element. Datastar itself is loaded
from its CDN, so this example needs network access.

```sh
cd examples/datastar
go run .
```

The Echo and Datastar examples are separate Go modules so their web-framework
dependencies do not become dependencies of the library itself. Each one uses a
`replace` directive pointing at the repository root.

Both examples accept extra browser flags through an environment variable, which
is useful in containers:

```sh
WVFALLBACK_BROWSER_ARGS="--no-sandbox --disable-gpu" go run .
```

## Tests

Library tests:

```sh
go test ./...
```

Example tests (run from each example directory):

```sh
cd examples/echo && go test ./...
cd examples/datastar && go test ./...
```

The end-to-end test opens a real browser window and is opt-in:

```sh
WVFALLBACK_INTEGRATION=1 go test -run TestIntegrationCDP -v
```

## Limitations

- JavaScript-to-Go bindings are not implemented yet; use `Eval` for now.
- The native backend links against WebKitGTK 4.0 on Linux (a `webview_go`
  constraint).
- The CDP fallback requires a graphical session; it launches a visible window,
  not a headless browser.
