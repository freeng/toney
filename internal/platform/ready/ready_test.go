package ready

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestNewHandlerReturns200WhenAllChecksPass(t *testing.T) {
	t.Parallel()

	handler := NewHandler("demo-service", time.Second, map[string]Check{
		"db": func(context.Context) error { return nil },
	})

	request := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recorder.Code)
	}
}

func TestNewHandlerReturns503WhenCheckFails(t *testing.T) {
	t.Parallel()

	handler := NewHandler("demo-service", time.Second, map[string]Check{
		"db": func(context.Context) error { return errors.New("db down") },
	})

	request := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", recorder.Code)
	}
}
