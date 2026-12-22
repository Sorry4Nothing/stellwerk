package server

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHealth(t *testing.T) {
	rec := httptest.NewRecorder()
	Health(nil)(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != `{"status":"ok"}` {
		t.Fatalf("unerwartet: %d %s", rec.Code, rec.Body.String())
	}
}

func TestHealthMeldetDatenbankFehler(t *testing.T) {
	rec := httptest.NewRecorder()
	Health(func(context.Context) error { return errors.New("db weg") })(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("erwartet 503, bekam %d", rec.Code)
	}
}
