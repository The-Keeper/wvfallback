package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestToggleEndpoint(t *testing.T) {
	e := newEcho(nil, &toggleState{on: true})

	for i, wantOn := range []bool{false, true} {
		req := httptest.NewRequest(http.MethodPost, "/toggle", nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("request %d: status = %d, want 200", i, rec.Code)
		}

		var got struct {
			On      bool   `json:"on"`
			Label   string `json:"label"`
			Changes int    `json:"changes"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatalf("request %d: decode response: %v", i, err)
		}
		if got.On != wantOn {
			t.Errorf("request %d: on = %v, want %v", i, got.On, wantOn)
		}
		wantLabel := map[bool]string{true: "ON", false: "OFF"}[wantOn]
		if got.Label != wantLabel {
			t.Errorf("request %d: label = %q, want %q", i, got.Label, wantLabel)
		}
		if got.Changes != i+1 {
			t.Errorf("request %d: changes = %d, want %d", i, got.Changes, i+1)
		}
	}
}

func TestIndexRendersBackend(t *testing.T) {
	previous := backendName.Load()
	backendName.Store("cdp")
	t.Cleanup(func() { backendName.Store(previous) })

	e := newEcho(nil, &toggleState{on: true})
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "cdp") {
		t.Error("page does not contain the selected backend")
	}
	if strings.Contains(body, "{{BACKEND}}") {
		t.Error("backend placeholder was not replaced")
	}
}
