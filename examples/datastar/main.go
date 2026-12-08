// Command datastar demonstrates a wvfallback window with a Datastar UI. The
// toggle button sends a request to the Go server, which responds with
// Server-Sent Events (SSE) that patch signals and DOM elements.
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

	"github.com/starfederation/datastar-go/datastar"

	wv "github.com/The-Keeper/wvfallback"
)

//go:embed index.html
var indexHTML []byte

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

	server := &http.Server{
		Handler:           newHandler(state),
		ReadHeaderTimeout: 5 * time.Second,
	}
	serveErr := make(chan error, 1)
	go func() { serveErr <- server.Serve(listener) }()

	var browserArgs []string
	if raw := os.Getenv("WVFALLBACK_BROWSER_ARGS"); raw != "" {
		browserArgs = strings.Fields(raw)
	}

	app, err := wv.New(wv.Options{
		URL:         url,
		Title:       "Datastar toggle",
		Width:       720,
		Height:      520,
		BrowserArgs: browserArgs,
	})
	if err != nil {
		_ = server.Shutdown(context.Background())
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
				log.Printf("http server: %v", err)
				app.Terminate()
			}
		}
	}()

	runErr := app.Run()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = server.Shutdown(ctx)

	return runErr
}

func newHandler(state *toggleState) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		page := strings.ReplaceAll(string(indexHTML), "{{BACKEND}}", backendName.Load().(string))
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(page))
	})

	mux.HandleFunc("POST /toggle", func(w http.ResponseWriter, r *http.Request) {
		on, changes := state.toggle()
		label := "OFF"
		if on {
			label = "ON"
		}

		sse := datastar.NewSSE(w, r)
		if err := sse.MarshalAndPatchSignals(map[string]any{
			"on":      on,
			"toggles": changes,
		}); err != nil {
			log.Printf("datastar signals: %v", err)
			return
		}
		if err := sse.PatchElementf(
			`<div id="last-event">SSE event #%d · server state is now <strong>%s</strong></div>`,
			changes, label,
		); err != nil {
			log.Printf("datastar elements: %v", err)
		}
	})

	return mux
}
