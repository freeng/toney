package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/go-redis/redis/v8"

	"user_persona/internal/contracts/events"
	"user_persona/internal/platform/broker"
	"user_persona/internal/platform/hashing"
	"user_persona/internal/platform/phone"
	"user_persona/services/message-service/internal/domain"
	"user_persona/services/message-service/internal/repository"
	"user_persona/services/message-service/internal/userclient"
)

type MessageService struct {
	repo        *repository.MessageRepository
	userClient  *userclient.Client
	redis       *redis.Client
	publisher   *broker.Publisher
	exchange    string
	environment string
}

func NewMessageService(
	repo *repository.MessageRepository,
	userClient *userclient.Client,
	redisClient *redis.Client,
	publisher *broker.Publisher,
	exchange string,
	environment string,
) *MessageService {
	return &MessageService{
		repo:        repo,
		userClient:  userClient,
		redis:       redisClient,
		publisher:   publisher,
		exchange:    exchange,
		environment: environment,
	}
}

type ImportRequest struct {
	Phone   string    `json:"phone"`
	Content string    `json:"content"`
	SentAt  time.Time `json:"sent_at"`
}

type ImportResult struct {
	Message    *domain.SmsMessage `json:"message"`
	Duplicated bool               `json:"duplicated"`
}

func (s *MessageService) Import(ctx context.Context, request ImportRequest) (*ImportResult, error) {
	if err := validateImportRequest(request); err != nil {
		return nil, err
	}

	normalizedPhone, err := phone.Normalize(request.Phone)
	if err != nil {
		return nil, err
	}

	dedupKey := BuildDedupKey(normalizedPhone, request.Content, request.SentAt)
	cacheKey := fmt.Sprintf("msg:dedup:%s", dedupKey)
	if set, err := s.redis.SetNX(ctx, cacheKey, "1", 24*time.Hour).Result(); err == nil && !set {
		if existing, err := s.repo.GetByDedupKey(ctx, dedupKey); err == nil && existing != nil {
			_ = s.repo.SaveImportLog(ctx, dedupKey, normalizedPhone, "duplicate", "")
			return &ImportResult{Message: existing, Duplicated: true}, nil
		}
	}

	user, err := s.userClient.InitUser(ctx, normalizedPhone)
	if err != nil {
		_ = s.repo.SaveImportLog(ctx, dedupKey, normalizedPhone, "failed", err.Error())
		return nil, err
	}

	message := &domain.SmsMessage{
		UserID:   user.ID,
		Phone:    normalizedPhone,
		Content:  request.Content,
		SentAt:   request.SentAt,
		DedupKey: dedupKey,
	}
	if err := s.repo.Save(ctx, message); err != nil {
		if err == repository.ErrDuplicateMessage {
			existing, loadErr := s.repo.GetByDedupKey(ctx, dedupKey)
			if loadErr != nil {
				return nil, loadErr
			}
			_ = s.repo.SaveImportLog(ctx, dedupKey, normalizedPhone, "duplicate", "")
			return &ImportResult{Message: existing, Duplicated: true}, nil
		}
		_ = s.repo.SaveImportLog(ctx, dedupKey, normalizedPhone, "failed", err.Error())
		return nil, err
	}

	event := events.SmsMessageCreated{
		MessageID: message.ID,
		UserID:    user.ID,
		Phone:     normalizedPhone,
		Content:   request.Content,
		SentAt:    request.SentAt,
		CreatedAt: message.CreatedAt,
	}
	if err := s.publisher.Publish(ctx, events.SmsMessageCreatedRoutingKey, event); err != nil {
		_ = s.repo.SaveImportLog(ctx, dedupKey, normalizedPhone, "failed", err.Error())
		return nil, err
	}

	_ = s.repo.SaveImportLog(ctx, dedupKey, normalizedPhone, "accepted", "")

	return &ImportResult{Message: message, Duplicated: false}, nil
}

func (s *MessageService) GetByID(ctx context.Context, messageID int64) (*domain.SmsMessage, error) {
	return s.repo.GetByID(ctx, messageID)
}

func (s *MessageService) ListByPhone(ctx context.Context, rawPhone string) ([]domain.SmsMessage, error) {
	normalizedPhone, err := phone.Normalize(rawPhone)
	if err != nil {
		return nil, err
	}

	return s.repo.ListByPhone(ctx, normalizedPhone, 100)
}

func BuildDedupKey(phoneValue, content string, sentAt time.Time) string {
	return hashing.SHA256(phoneValue + "|" + content + "|" + sentAt.UTC().Format(time.RFC3339Nano))
}

func validateImportRequest(request ImportRequest) error {
	if strings.TrimSpace(request.Phone) == "" {
		return errors.New("phone is required")
	}
	if strings.TrimSpace(request.Content) == "" {
		return errors.New("content is required")
	}
	if request.SentAt.IsZero() {
		return errors.New("sent_at is required")
	}

	return nil
}
