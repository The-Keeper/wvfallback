# Echo toggle example

A wvfallback window backed by an [Echo](https://echo.labstack.com/) HTTP server.
The page has an on/off button; clicking it calls the Go server, flips state
server-side, and updates the UI without a page reload.

## Run

```sh
cd examples/echo
go run .
```

In a container or other restricted environment, extra browser flags can be
passed through `WVFALLBACK_BROWSER_ARGS`:

```sh
WVFALLBACK_BROWSER_ARGS="--no-sandbox --disable-gpu" go run .
```

## How it works

1. The example starts Echo on an OS-assigned loopback port.
2. `wvfallback.New` opens a native WebView or a Chromium/Chrome window at that
   URL.
3. `GET /` serves the page with the selected backend (`webview` or `cdp`) shown
   in a badge.
4. `POST /toggle` flips a mutex-protected boolean, increments a counter, and
   returns JSON.
5. The page's JavaScript updates the button state from the JSON response.

## Why `127.0.0.1:0`?

```go
listener, err := net.Listen("tcp", "127.0.0.1:0")
```

- `127.0.0.1` binds to the local loopback interface only. The server is not
  reachable from other machines, which is appropriate for a desktop app's
  internal UI server.
- `0` means "let the operating system choose an unused port". The kernel picks a
  free ephemeral port, avoiding collisions with other apps or another copy of
  this example.
- After `net.Listen` succeeds, `listener.Addr().String()` contains the real
  address. The example uses that to build the URL passed to wvfallback.

This pattern is useful whenever you need an internal HTTP server but do not want
to hardcode a port.

## Tests

```sh
go test ./...
```

The tests cover the toggle endpoint, consecutive state changes, and backend
placeholder rendering. They do not open a browser window.
