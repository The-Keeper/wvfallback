// Command echo demonstrates a wvfallback window backed by an Echo HTTP server
// and a button that toggles state on the Go side.
package main

import (
	"context"
	_ "embed"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/labstack/echo/v4"

	wv "github.com/The-Keeper/wvfallback"
)

//go:embed index.html
var indexHTML []byte

// backendName is filled in after wv.New selects a backend, so the page can show
// whether it is running in a native WebView or in the CDP fallback.
var backendName atomic.Value

func init() { backendName.Store("unknown") }

type toggleState struct {
	mu      sync.Mutex
	on      bool
	changes int
}

func (s *toggleState) toggle() (on bool, changes int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.on = !s.on
	s.changes++
	return s.on, s.changes
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer listener.Close()

	url := "http://" + listener.Addr().String()
	state := &toggleState{on: true}
	backendName.Store("starting")

	e := newEcho(listener, state)

	serveErr := make(chan error, 1)
	go func() { serveErr <- e.Start("") }()

	var browserArgs []string
	if raw := os.Getenv("WVFALLBACK_BROWSER_ARGS"); raw != "" {
		browserArgs = strings.Fields(raw)
	}

	app, err := wv.New(wv.Options{
		URL:         url,
		Title:       "Echo toggle",
		Width:       720,
		Height:      520,
		BrowserArgs: browserArgs,
	})
	if err != nil {
		_ = e.Shutdown(context.Background())
		return err
	}
	backendName.Store(string(app.Backend()))

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(signals)

	go func() {
		select {
		case <-signals:
			app.Terminate()
		case err := <-serveErr:
			if err != nil && !errors.Is(err, http.ErrServerClosed) {
				log.Printf("echo server: %v", err)
				app.Terminate()
			}
		}
	}()

	runErr := app.Run()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = e.Shutdown(ctx)

	return runErr
}

func newEcho(listener net.Listener, state *toggleState) *echo.Echo {
	e := echo.New()
	e.HideBanner = true
	e.HidePort = true
	e.Listener = listener

	e.GET("/", func(c echo.Context) error {
		page := strings.ReplaceAll(string(indexHTML), "{{BACKEND}}", backendName.Load().(string))
		return c.HTMLBlob(http.StatusOK, []byte(page))
	})

	e.POST("/toggle", func(c echo.Context) error {
		on, changes := state.toggle()
		label := "OFF"
		if on {
			label = "ON"
		}
		return c.JSON(http.StatusOK, map[string]any{
			"on":      on,
			"label":   label,
			"changes": changes,
		})
	})

	return e
}
