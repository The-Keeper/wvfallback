# Basic example

The smallest wvfallback application: open `https://example.com` in a native
WebView or, when that backend is unavailable, in a visible Chromium/Chrome
window driven over CDP.

## Run

```sh
go run ./examples/basic
```

To compile the native WebView backend into the binary:

```sh
go run -tags wv_native ./examples/basic
```

The default build has no cgo or GTK/WebKit dependency and uses the CDP fallback.

## Notes

- With `wv_native`, create the window on the main goroutine.
- The example handles Ctrl+C/SIGTERM and calls `app.Terminate()` so the browser
  process and temporary profile are cleaned up.
- If neither a WebView nor a Chromium-based browser is available, the program
  exits with wvfallback's descriptive `ErrNoWebUI` error.
