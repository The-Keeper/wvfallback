# Datastar SSE toggle example

A wvfallback window containing a [Datastar](https://data-star.dev/) UI. The
toggle button sends a request to the Go server, which replies with Server-Sent
Events (SSE) that patch Datastar signals and DOM elements.

## Run

```sh
cd examples/datastar
go run .
```

Datastar itself is loaded from its CDN, so this example needs network access
when the window opens. In a container, extra browser flags can be passed through
`WVFALLBACK_BROWSER_ARGS`:

```sh
WVFALLBACK_BROWSER_ARGS="--no-sandbox --disable-gpu" go run .
```

## How it works

1. The example starts a `net/http` server on an OS-assigned loopback port.
2. `wvfallback.New` opens a native WebView or a Chromium/Chrome window at that
   URL.
3. The page initializes Datastar signals (`on`, `toggles`) and renders the
   button and counter from those signals.
4. Clicking the toggle runs `@post('/toggle')`.
5. The Go handler flips server-side state and creates a Datastar SSE response.
   It sends two event types:
   - `datastar-patch-signals` updates `on` and `toggles`.
   - `datastar-patch-elements` replaces the `#last-event` status element.
6. Datastar applies the events, updating the button class, label, counter, and
   status text without a page reload.

The SSE work is done with the official
[`datastar-go`](https://github.com/starfederation/datastar-go) SDK.

## Why `127.0.0.1:0`?

```go
listener, err := net.Listen("tcp", "127.0.0.1:0")
```

- `127.0.0.1` binds only to the local loopback interface, so the UI server is
  not exposed to the network.
- `0` tells the operating system to pick any unused local port. This prevents
  conflicts with another instance or unrelated software.
- `listener.Addr().String()` then reports the actual address, which the example
  passes to wvfallback as the start URL.

A fixed port would also work, but it can fail when the port is already in use.
Letting the OS choose keeps the example self-contained and parallel-safe.

## Tests

```sh
go test ./...
```

The tests cover the SSE response type and payload (`datastar-patch-signals` and
`datastar-patch-elements`), the toggled state, and index rendering. They do not
open a browser window or require network access.
