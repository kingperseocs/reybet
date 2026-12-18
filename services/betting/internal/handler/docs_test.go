package handler

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOpenAPISpecHandler(t *testing.T) {
	spec := []byte("openapi: 3.1.0\ninfo:\n  title: prueba\n")
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	rec := httptest.NewRecorder()
	OpenAPISpec(spec, logger).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/openapi.yaml", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, se esperaba 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/yaml") {
		t.Errorf("Content-Type = %q, se esperaba application/yaml", ct)
	}
	if rec.Body.String() != string(spec) {
		t.Errorf("el cuerpo no es el contrato que se pasó")
	}
}

func TestSwaggerUIHandler(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	rec := httptest.NewRecorder()
	SwaggerUI(logger).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/docs", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, se esperaba 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Errorf("Content-Type = %q, se esperaba text/html", ct)
	}

	body := rec.Body.String()
	for _, want := range []string{`url: "/openapi.yaml"`, `integrity="sha384-`, "swagger-ui-dist@"} {
		if !strings.Contains(body, want) {
			t.Errorf("la página no contiene %q", want)
		}
	}
}
