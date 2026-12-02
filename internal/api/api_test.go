package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHealthAndRequestID(t *testing.T) {
	s := New(nil, nil, nil)
	r := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	r.Header.Set(requestIDHeader, "test-request")
	w := httptest.NewRecorder()

	s.Handler().ServeHTTP(w, r)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}
	if got := w.Header().Get(requestIDHeader); got != "test-request" {
		t.Fatalf("request id = %q", got)
	}
}

func TestInvalidJobValidation(t *testing.T) {
	s := New(nil, nil, nil)
	r := httptest.NewRequest(http.MethodPost, "/api/v1/jobs", strings.NewReader(`{"type":"unknown"}`))
	w := httptest.NewRecorder()

	s.Handler().ServeHTTP(w, r)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusBadRequest)
	}
	if !strings.Contains(w.Body.String(), "invalid_parameter") {
		t.Fatalf("unexpected body: %s", w.Body.String())
	}
}

func TestOpenAPIAndSwagger(t *testing.T) {
	s := New(nil, nil, nil)

	for _, tc := range []struct {
		path        string
		contentType string
		want        string
	}{
		{"/openapi.yaml", "application/yaml; charset=utf-8", "openapi: 3.0.3"},
		{"/docs", "text/html; charset=utf-8", "'/openapi.yaml'"},
		{"/swagger", "text/html; charset=utf-8", "'/openapi.yaml'"},
	} {
		r := httptest.NewRequest(http.MethodGet, tc.path, nil)
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		if w.Code != http.StatusOK {
			t.Errorf("%s status = %d", tc.path, w.Code)
		}
		if got := w.Header().Get("Content-Type"); got != tc.contentType {
			t.Errorf("%s Content-Type = %q, want %q", tc.path, got, tc.contentType)
		}
		if !strings.Contains(w.Body.String(), tc.want) {
			t.Errorf("%s response does not contain %q", tc.path, tc.want)
		}
	}
}

func TestNotFoundErrorFormat(t *testing.T) {
	s := New(nil, nil, nil)
	r := httptest.NewRequest(http.MethodGet, "/missing", nil)
	w := httptest.NewRecorder()

	s.Handler().ServeHTTP(w, r)

	if w.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusNotFound)
	}
	if !strings.Contains(w.Body.String(), `"code":"not_found"`) {
		t.Fatalf("unexpected body: %s", w.Body.String())
	}
}
