package service

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	"user_persona/services/message-service/internal/domain"
)

const (
	maxBatchImportItems = 500
	maxImportFileBytes  = 5 << 20
)

type ImportBatchRequest struct {
	Items []ImportRequest `json:"items"`
}

type ImportBatchItemResult struct {
	Index      int                `json:"index"`
	Status     string             `json:"status"`
	Message    *domain.SmsMessage `json:"message,omitempty"`
	Duplicated bool               `json:"duplicated,omitempty"`
	Error      string             `json:"error,omitempty"`
}

type ImportBatchResult struct {
	Total      int                     `json:"total"`
	Accepted   int                     `json:"accepted"`
	Duplicated int                     `json:"duplicated"`
	Failed     int                     `json:"failed"`
	Items      []ImportBatchItemResult `json:"items"`
}

type ImportFileRequest struct {
	FileName string
	Format   string
	Reader   io.Reader
}

type ImportFileResult struct {
	FileName   string                  `json:"file_name"`
	Format     string                  `json:"format"`
	Total      int                     `json:"total"`
	Accepted   int                     `json:"accepted"`
	Duplicated int                     `json:"duplicated"`
	Failed     int                     `json:"failed"`
	Items      []ImportBatchItemResult `json:"items"`
}

func (s *MessageService) ImportBatch(ctx context.Context, request ImportBatchRequest) (*ImportBatchResult, error) {
	if err := validateBatchImportRequest(request); err != nil {
		return nil, err
	}
	return s.importBatchItems(ctx, request.Items)
}

func (s *MessageService) ImportFile(ctx context.Context, request ImportFileRequest) (*ImportFileResult, error) {
	items, format, err := parseImportFileRequest(request)
	if err != nil {
		return nil, err
	}

	batchResult, err := s.importBatchItems(ctx, items)
	if err != nil {
		return nil, err
	}

	return &ImportFileResult{
		FileName:   request.FileName,
		Format:     format,
		Total:      batchResult.Total,
		Accepted:   batchResult.Accepted,
		Duplicated: batchResult.Duplicated,
		Failed:     batchResult.Failed,
		Items:      batchResult.Items,
	}, nil
}

func (s *MessageService) importBatchItems(ctx context.Context, items []ImportRequest) (*ImportBatchResult, error) {
	result := &ImportBatchResult{
		Total: len(items),
		Items: make([]ImportBatchItemResult, 0, len(items)),
	}

	for index, item := range items {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		itemResult := ImportBatchItemResult{Index: index}
		importResult, err := s.Import(ctx, item)
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return nil, err
			}

			itemResult.Status = "failed"
			itemResult.Error = err.Error()
			result.Failed++
			result.Items = append(result.Items, itemResult)
			continue
		}

		itemResult.Message = importResult.Message
		itemResult.Duplicated = importResult.Duplicated
		if importResult.Duplicated {
			itemResult.Status = "duplicated"
			result.Duplicated++
		} else {
			itemResult.Status = "accepted"
			result.Accepted++
		}
		result.Items = append(result.Items, itemResult)
	}

	return result, nil
}

func validateBatchImportRequest(request ImportBatchRequest) error {
	switch {
	case len(request.Items) == 0:
		return errors.New("items is required")
	case len(request.Items) > maxBatchImportItems:
		return fmt.Errorf("batch import size exceeds limit %d", maxBatchImportItems)
	default:
		return nil
	}
}

func parseImportFileRequest(request ImportFileRequest) ([]ImportRequest, string, error) {
	if request.Reader == nil {
		return nil, "", errors.New("file is required")
	}

	format, err := normalizeImportFileFormat(request.Format, request.FileName)
	if err != nil {
		return nil, "", err
	}

	payload, err := readImportFilePayload(request.Reader)
	if err != nil {
		return nil, "", err
	}

	var items []ImportRequest
	switch format {
	case "json":
		items, err = parseJSONImportRequests(payload)
	case "csv":
		items, err = parseCSVImportRequests(payload)
	default:
		err = fmt.Errorf("unsupported import format: %s", format)
	}
	if err != nil {
		return nil, "", err
	}

	if err := validateBatchImportRequest(ImportBatchRequest{Items: items}); err != nil {
		return nil, "", err
	}

	return items, format, nil
}

func normalizeImportFileFormat(format, fileName string) (string, error) {
	normalized := strings.ToLower(strings.TrimSpace(format))
	if normalized == "" {
		switch strings.ToLower(filepath.Ext(strings.TrimSpace(fileName))) {
		case ".csv":
			normalized = "csv"
		case ".json":
			normalized = "json"
		default:
			return "", errors.New("format is required for files without .csv or .json extension")
		}
	}

	switch normalized {
	case "csv", "json":
		return normalized, nil
	default:
		return "", fmt.Errorf("unsupported import format: %s", normalized)
	}
}

func readImportFilePayload(reader io.Reader) ([]byte, error) {
	payload, err := io.ReadAll(io.LimitReader(reader, maxImportFileBytes+1))
	if err != nil {
		return nil, err
	}
	if len(payload) > maxImportFileBytes {
		return nil, fmt.Errorf("import file exceeds %d bytes", maxImportFileBytes)
	}
	return payload, nil
}

func parseJSONImportRequests(payload []byte) ([]ImportRequest, error) {
	payload = bytes.TrimPrefix(payload, []byte("\xef\xbb\xbf"))

	var wrapped ImportBatchRequest
	if err := json.Unmarshal(payload, &wrapped); err == nil && wrapped.Items != nil {
		return wrapped.Items, nil
	}

	var items []ImportRequest
	if err := json.Unmarshal(payload, &items); err == nil {
		return items, nil
	}

	var item ImportRequest
	if err := json.Unmarshal(payload, &item); err == nil {
		return []ImportRequest{item}, nil
	}

	return nil, errors.New("invalid json import file")
}

func parseCSVImportRequests(payload []byte) ([]ImportRequest, error) {
	reader := csv.NewReader(bytes.NewReader(payload))
	reader.FieldsPerRecord = -1

	header, err := reader.Read()
	if err != nil {
		if errors.Is(err, io.EOF) {
			return nil, errors.New("csv file is empty")
		}
		return nil, err
	}

	indexes, err := buildCSVHeaderIndexes(header)
	if err != nil {
		return nil, err
	}

	items := make([]ImportRequest, 0)
	rowNumber := 1
	for {
		rowNumber++
		record, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		if isBlankCSVRecord(record) {
			continue
		}

		sentAt, err := parseCSVSentAt(valueAt(record, indexes["sent_at"]))
		if err != nil {
			return nil, fmt.Errorf("invalid sent_at at row %d", rowNumber)
		}

		items = append(items, ImportRequest{
			Phone:   valueAt(record, indexes["phone"]),
			Content: valueAt(record, indexes["content"]),
			SentAt:  sentAt,
		})
	}

	return items, nil
}

func buildCSVHeaderIndexes(header []string) (map[string]int, error) {
	indexes := make(map[string]int, len(header))
	for index, value := range header {
		name := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(value, "\ufeff")))
		if name != "" {
			indexes[name] = index
		}
	}

	required := []string{"phone", "content", "sent_at"}
	for _, key := range required {
		if _, ok := indexes[key]; !ok {
			return nil, errors.New("csv header must include phone, content, sent_at")
		}
	}

	return indexes, nil
}

func valueAt(record []string, index int) string {
	if index < 0 || index >= len(record) {
		return ""
	}
	return strings.TrimSpace(record[index])
}

func isBlankCSVRecord(record []string) bool {
	for _, value := range record {
		if strings.TrimSpace(value) != "" {
			return false
		}
	}
	return true
}

func parseCSVSentAt(raw string) (time.Time, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return time.Time{}, errors.New("sent_at is required")
	}

	layouts := []struct {
		layout   string
		withZone bool
	}{
		{layout: time.RFC3339Nano, withZone: true},
		{layout: time.RFC3339, withZone: true},
		{layout: "2006-01-02 15:04:05", withZone: false},
		{layout: "2006-01-02T15:04:05", withZone: false},
	}

	for _, candidate := range layouts {
		var (
			parsed time.Time
			err    error
		)
		if candidate.withZone {
			parsed, err = time.Parse(candidate.layout, value)
		} else {
			parsed, err = time.ParseInLocation(candidate.layout, value, time.Local)
		}
		if err == nil {
			return parsed, nil
		}
	}

	return time.Time{}, errors.New("unsupported sent_at format")
}
