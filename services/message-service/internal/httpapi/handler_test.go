package httpapi

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"user_persona/internal/platform/metrics"
	"user_persona/services/message-service/internal/domain"
	"user_persona/services/message-service/internal/service"
)

type fakeMessageService struct{}

func (f fakeMessageService) Import(_ context.Context, request service.ImportRequest) (*service.ImportResult, error) {
	return &service.ImportResult{
		Message: &domain.SmsMessage{
			ID:        1,
			UserID:    100,
			Phone:     request.Phone,
			Content:   request.Content,
			SentAt:    request.SentAt,
			CreatedAt: time.Now(),
		},
	}, nil
}

func (f fakeMessageService) ImportBatch(_ context.Context, request service.ImportBatchRequest) (*service.ImportBatchResult, error) {
	items := make([]service.ImportBatchItemResult, 0, len(request.Items))
	for index, item := range request.Items {
		items = append(items, service.ImportBatchItemResult{
			Index:  index,
			Status: "accepted",
			Message: &domain.SmsMessage{
				ID:        int64(index + 1),
				UserID:    100,
				Phone:     item.Phone,
				Content:   item.Content,
				SentAt:    item.SentAt,
				CreatedAt: time.Now(),
			},
		})
	}
	return &service.ImportBatchResult{
		Total:    len(request.Items),
		Accepted: len(request.Items),
		Items:    items,
	}, nil
}

func (f fakeMessageService) ImportFile(_ context.Context, request service.ImportFileRequest) (*service.ImportFileResult, error) {
	return &service.ImportFileResult{
		FileName: request.FileName,
		Format:   "csv",
		Total:    1,
		Accepted: 1,
		Items: []service.ImportBatchItemResult{
			{
				Index:  0,
				Status: "accepted",
				Message: &domain.SmsMessage{
					ID:        1,
					UserID:    100,
					Phone:     "13800138000",
					SentAt:    time.Now(),
					CreatedAt: time.Now(),
				},
			},
		},
	}, nil
}

func (f fakeMessageService) GetByID(_ context.Context, messageID int64) (*domain.SmsMessage, error) {
	return &domain.SmsMessage{ID: messageID, UserID: 100, Phone: "13800138000", SentAt: time.Now(), CreatedAt: time.Now()}, nil
}

func (f fakeMessageService) ListByPhone(_ context.Context, rawPhone string) ([]domain.SmsMessage, error) {
	return []domain.SmsMessage{{ID: 1, UserID: 100, Phone: rawPhone, SentAt: time.Now(), CreatedAt: time.Now()}}, nil
}

func TestHandleImport(t *testing.T) {
	t.Parallel()

	handler := NewHandler(fakeMessageService{}, metrics.NewRegistry())
	req := httptest.NewRequest(http.MethodPost, "/messages/import", strings.NewReader(`{"phone":"13800138000","content":"test","sent_at":"2026-04-07T10:30:00+08:00"}`))
	rec := httptest.NewRecorder()

	handler.Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}
}

func TestHandleBatchImport(t *testing.T) {
	t.Parallel()

	handler := NewHandler(fakeMessageService{}, metrics.NewRegistry())
	req := httptest.NewRequest(http.MethodPost, "/messages/import/batch", strings.NewReader(`{"items":[{"phone":"13800138000","content":"test","sent_at":"2026-04-07T10:30:00+08:00"}]}`))
	rec := httptest.NewRecorder()

	handler.Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"accepted":1`) {
		t.Fatalf("expected accepted count in response, got %s", rec.Body.String())
	}
}

func TestHandleFileImport(t *testing.T) {
	t.Parallel()

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	fileWriter, err := writer.CreateFormFile("file", "messages.csv")
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	if _, err := fileWriter.Write([]byte("phone,content,sent_at\n13800138000,test,2026-04-07T10:30:00+08:00\n")); err != nil {
		t.Fatalf("write form file: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close writer: %v", err)
	}

	handler := NewHandler(fakeMessageService{}, metrics.NewRegistry())
	req := httptest.NewRequest(http.MethodPost, "/messages/import/file", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rec := httptest.NewRecorder()

	handler.Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"file_name":"messages.csv"`) {
		t.Fatalf("expected file_name in response, got %s", rec.Body.String())
	}
}
