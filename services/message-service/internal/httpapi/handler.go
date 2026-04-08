package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"user_persona/internal/platform/httpx"
	"user_persona/internal/platform/metrics"
	"user_persona/services/message-service/internal/domain"
	"user_persona/services/message-service/internal/service"
)

type Handler struct {
	service messageServicer
	metrics *metrics.Registry
}

type messageServicer interface {
	Import(ctx context.Context, request service.ImportRequest) (*service.ImportResult, error)
	ImportBatch(ctx context.Context, request service.ImportBatchRequest) (*service.ImportBatchResult, error)
	ImportFile(ctx context.Context, request service.ImportFileRequest) (*service.ImportFileResult, error)
	GetByID(ctx context.Context, messageID int64) (*domain.SmsMessage, error)
	ListByPhone(ctx context.Context, rawPhone string) ([]domain.SmsMessage, error)
}

const importMultipartMaxMemory = 6 << 20

func NewHandler(service messageServicer, registry *metrics.Registry) *Handler {
	return &Handler{
		service: service,
		metrics: registry,
	}
}

func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.Handle("/metrics", h.metrics.Handler())
	mux.HandleFunc("/messages/import/batch", h.handleBatchImport)
	mux.HandleFunc("/messages/import/file", h.handleFileImport)
	mux.HandleFunc("/messages/import", h.handleImport)
	mux.HandleFunc("/messages", h.handleListByPhone)
	mux.HandleFunc("/messages/", h.handleGetByID)
	return mux
}

func (h *Handler) handleImport(w http.ResponseWriter, r *http.Request) {
	h.metrics.Inc("http_requests_total")
	if r.Method != http.MethodPost {
		httpx.WriteError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var request service.ImportRequest
	if err := httpx.DecodeJSON(r, &request); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid json")
		return
	}

	result, err := h.service.Import(r.Context(), request)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	httpx.WriteJSON(w, http.StatusOK, result)
}

func (h *Handler) handleBatchImport(w http.ResponseWriter, r *http.Request) {
	h.metrics.Inc("http_requests_total")
	h.metrics.Inc("batch_import_requests_total")
	if r.Method != http.MethodPost {
		httpx.WriteError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var request service.ImportBatchRequest
	if err := httpx.DecodeJSON(r, &request); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid json")
		return
	}

	result, err := h.service.ImportBatch(r.Context(), request)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	h.metrics.Add("batch_import_items_total", int64(result.Total))
	h.metrics.Add("batch_import_failed_items_total", int64(result.Failed))
	httpx.WriteJSON(w, http.StatusOK, result)
}

func (h *Handler) handleFileImport(w http.ResponseWriter, r *http.Request) {
	h.metrics.Inc("http_requests_total")
	h.metrics.Inc("file_import_requests_total")
	if r.Method != http.MethodPost {
		httpx.WriteError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, importMultipartMaxMemory)
	if err := r.ParseMultipartForm(importMultipartMaxMemory); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid multipart form")
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		if errors.Is(err, http.ErrMissingFile) {
			httpx.WriteError(w, http.StatusBadRequest, "file is required")
			return
		}
		httpx.WriteError(w, http.StatusBadRequest, "invalid file")
		return
	}
	defer file.Close()

	result, err := h.service.ImportFile(r.Context(), service.ImportFileRequest{
		FileName: header.Filename,
		Format:   r.FormValue("format"),
		Reader:   file,
	})
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	h.metrics.Add("file_import_items_total", int64(result.Total))
	h.metrics.Add("file_import_failed_items_total", int64(result.Failed))
	httpx.WriteJSON(w, http.StatusOK, result)
}

func (h *Handler) handleGetByID(w http.ResponseWriter, r *http.Request) {
	h.metrics.Inc("http_requests_total")
	if r.Method != http.MethodGet {
		httpx.WriteError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	messageID, err := strconv.ParseInt(r.URL.Path[len("/messages/"):], 10, 64)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid message id")
		return
	}

	message, err := h.service.GetByID(r.Context(), messageID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if message == nil {
		httpx.WriteError(w, http.StatusNotFound, "message not found")
		return
	}

	httpx.WriteJSON(w, http.StatusOK, message)
}

func (h *Handler) handleListByPhone(w http.ResponseWriter, r *http.Request) {
	h.metrics.Inc("http_requests_total")
	if r.Method != http.MethodGet {
		httpx.WriteError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	phoneValue := r.URL.Query().Get("phone")
	if phoneValue == "" {
		httpx.WriteError(w, http.StatusBadRequest, "phone is required")
		return
	}

	messages, err := h.service.ListByPhone(r.Context(), phoneValue)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"items": messages,
	})
}
