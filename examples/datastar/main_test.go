package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestToggleStreamsSSE(t *testing.T) {
	handler := newHandler(&toggleState{on: true})

	req := httptest.NewRequest(http.MethodPost, "/toggle", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("Content-Type = %q, want text/event-stream", ct)
	}

	body := rec.Body.String()
	for _, want := range []string{
		"event: datastar-patch-signals",
		"event: datastar-patch-elements",
		`"on":false`,
		`"toggles":1`,
		`id="last-event"`,
		"SSE event #1",
		"<strong>OFF</strong>",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("SSE stream missing %q:\n%s", want, body)
		}
	}
}

func TestIndexRendersBackend(t *testing.T) {
	previous := backendName.Load()
	backendName.Store("webview")
	t.Cleanup(func() { backendName.Store(previous) })

	handler := newHandler(&toggleState{on: true})
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "webview") {
		t.Error("page does not contain the selected backend")
	}
	if strings.Contains(body, "{{BACKEND}}") {
		t.Error("backend placeholder was not replaced")
	}
	if !strings.Contains(body, "datastar.js") {
		t.Error("page does not load Datastar")
	}
}
