package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHealthHandler(t *testing.T) {
	for _, path := range []string{"/health", "/healthz"} {
		mux := http.NewServeMux()
		mux.HandleFunc("GET /health", healthHandler)
		mux.HandleFunc("GET /healthz", healthHandler)

		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))

		if rec.Code != http.StatusOK || rec.Body.String() != "ok" {
			t.Errorf("%s: got %d %q, want 200 \"ok\"", path, rec.Code, rec.Body.String())
		}
	}
}
