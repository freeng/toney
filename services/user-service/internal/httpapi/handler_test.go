package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"user_persona/internal/platform/metrics"
	"user_persona/services/user-service/internal/domain"
)

type fakeUserService struct{}

func (f fakeUserService) Init(_ context.Context, _ string) (*domain.User, error) {
	return &domain.User{ID: 1, Phone: "13800138000", Status: 1, CreatedAt: time.Now(), UpdatedAt: time.Now()}, nil
}

func (f fakeUserService) GetByID(_ context.Context, userID int64) (*domain.User, error) {
	return &domain.User{ID: userID, Phone: "13800138000", Status: 1, CreatedAt: time.Now(), UpdatedAt: time.Now()}, nil
}

func (f fakeUserService) GetByPhone(_ context.Context, rawPhone string) (*domain.User, error) {
	return &domain.User{ID: 1, Phone: rawPhone, Status: 1, CreatedAt: time.Now(), UpdatedAt: time.Now()}, nil
}

func TestHandleInit(t *testing.T) {
	t.Parallel()

	handler := NewHandler(fakeUserService{}, metrics.NewRegistry())
	req := httptest.NewRequest(http.MethodPost, "/users/init", strings.NewReader(`{"phone":"13800138000"}`))
	rec := httptest.NewRecorder()

	handler.Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}
}
