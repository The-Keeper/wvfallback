package wvfallback

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

// TestIntegrationCDP is an opt-in end-to-end check. It opens a real, visible
// browser window, so it is disabled by default:
//
//	WVFALLBACK_INTEGRATION=1 go test -run TestIntegrationCDP -v
func TestIntegrationCDP(t *testing.T) {
	if os.Getenv("WVFALLBACK_INTEGRATION") != "1" {
		t.Skip("set WVFALLBACK_INTEGRATION=1 to run the visible-browser integration test")
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><head><title>wvfallback test</title></head><body><h1>ready</h1></body></html>`))
	}))
	defer server.Close()

	var extraArgs []string
	if s := os.Getenv("WVFALLBACK_TEST_BROWSER_ARGS"); s != "" {
		extraArgs = strings.Fields(s)
	}

	app, err := New(Options{
		URL:          server.URL,
		Backend:      BackendCDP,
		Width:        480,
		Height:       320,
		StartTimeout: 30 * time.Second,
		BrowserArgs:  extraArgs,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if app.Backend() != BackendCDP {
		t.Fatalf("Backend() = %q, want %q", app.Backend(), BackendCDP)
	}

	done := make(chan error, 1)
	go func() { done <- app.Run() }()
	defer app.Terminate()

	deadline := time.Now().Add(20 * time.Second)
	for {
		err := app.Eval(`new Promise(resolve => {
			if (document.readyState === "complete") return resolve();
			window.addEventListener("load", () => resolve(), {once: true});
		})`)
		if err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("page never became ready: %v", err)
		}
		time.Sleep(100 * time.Millisecond)
	}

	if err := app.Eval(`if (document.querySelector("h1")?.textContent !== "ready") {
		throw new Error("unexpected page content");
	}`); err != nil {
		t.Fatalf("Eval: %v", err)
	}

	err = app.Eval(`throw new Error("expected failure")`)
	if !errors.Is(err, ErrJSEval) {
		t.Fatalf("throwing script error = %v, want ErrJSEval", err)
	}

	app.Terminate()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("browser did not exit after Terminate")
	}
}
