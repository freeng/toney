package service

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/rabbitmq/amqp091-go"

	"user_persona/internal/contracts/events"
	"user_persona/internal/platform/broker"
	"user_persona/internal/platform/metrics"
	"user_persona/services/tag-service/internal/domain"
	"user_persona/services/tag-service/internal/repository"
	"user_persona/services/tag-service/internal/rules"
)

type TagService struct {
	repo                *repository.Repository
	publisher           *broker.Publisher
	engine              *rules.Engine
	registry            *metrics.Registry
	userTagRoutingKey   string
	maintenanceInterval time.Duration
	rebuildTaskTimeout  time.Duration
	rebuildTaskMaxRetry int
	batchRebuildLimit   int
	tagRuleCacheTTL     time.Duration
	tagRuleCacheMu      sync.RWMutex
	tagRuleCacheAt      time.Time
	tagRuleCache        []domain.TagRule
}

const (
	defaultTagUserQueryLimit   = 5000
	tagRebuildTaskPollInterval = time.Second
	defaultTagRuleCacheTTL     = 30 * time.Second
)

func NewTagService(
	repo *repository.Repository,
	publisher *broker.Publisher,
	engine *rules.Engine,
	registry *metrics.Registry,
	userTagRoutingKey string,
	maintenanceInterval time.Duration,
	rebuildTaskTimeout time.Duration,
	rebuildTaskMaxRetry int,
	batchRebuildLimit int,
) *TagService {
	return &TagService{
		repo:                repo,
		publisher:           publisher,
		engine:              engine,
		registry:            registry,
		userTagRoutingKey:   userTagRoutingKey,
		maintenanceInterval: maintenanceInterval,
		rebuildTaskTimeout:  rebuildTaskTimeout,
		rebuildTaskMaxRetry: rebuildTaskMaxRetry,
		batchRebuildLimit:   batchRebuildLimit,
		tagRuleCacheTTL:     defaultTagRuleCacheTTL,
	}
}

func (s *TagService) RunConsumer(ctx context.Context, consumer *broker.Consumer, logger *slog.Logger) {
	deliveries, err := consumer.Consume()
	if err != nil {
		logger.Error("start consumer failed", "error", err)
		return
	}

	for {
		select {
		case <-ctx.Done():
			return
		case delivery, ok := <-deliveries:
			if !ok {
				return
			}
			if err := s.handleDelivery(ctx, delivery); err != nil {
				logger.Error("process delivery failed", "error", err)
				s.incMetric("consumer_failures_total")
				_ = delivery.Nack(false, true)
				continue
			}
			s.incMetric("consumer_messages_total")
			_ = delivery.Ack(false)
		}
	}
}

func (s *TagService) RunMaintenanceLoop(ctx context.Context, logger *slog.Logger) {
	ticker := time.NewTicker(s.maintenanceInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.incMetric("maintenance_runs_total")
			userIDs, err := s.repo.CleanupExpiredTags(ctx, 200)
			if err != nil {
				s.incMetric("maintenance_failures_total")
				logger.Error("cleanup expired tags failed", "error", err)
				continue
			}
			s.addMetric("tag_cleanup_users_total", int64(len(userIDs)))
			for _, userID := range userIDs {
				if err := s.syncDerivedTags(ctx, userID); err != nil {
					s.incMetric("maintenance_failures_total")
					logger.Error("refresh derived tags after cleanup failed", "user_id", userID, "error", err)
					continue
				}
				if err := s.publishUserTagChanged(ctx, events.UserTagChanged{
					UserID:    userID,
					Reason:    "tag_cleanup",
					ChangedAt: time.Now(),
				}); err != nil {
					s.incMetric("publisher_failures_total")
					logger.Error("publish cleanup event failed", "user_id", userID, "error", err)
				}
			}
		}
	}
}

func (s *TagService) RunRebuildTaskLoop(ctx context.Context, logger *slog.Logger) {
	ticker := time.NewTicker(tagRebuildTaskPollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			requeued, failed, err := s.repo.RecoverStaleTagRebuildTasks(ctx, s.rebuildTaskTimeout, s.rebuildTaskMaxRetry, 20)
			if err != nil {
				logger.Error("recover stale tag rebuild tasks failed", "error", err)
			} else if requeued > 0 || failed > 0 {
				s.addMetric("tag_rebuild_tasks_requeued_total", int64(requeued))
				s.addMetric("tag_rebuild_tasks_timeout_failed_total", int64(failed))
				s.addMetric("tag_rebuild_tasks_failed_total", int64(failed))
				logger.Info("recovered stale tag rebuild tasks", "requeued", requeued, "failed", failed)
			}

			taskIDs, err := s.repo.ListTagRebuildTaskIDsByStatus(ctx, "pending", 10)
			if err != nil {
				logger.Error("list pending tag rebuild tasks failed", "error", err)
				continue
			}
			for _, taskID := range taskIDs {
				claimed, err := s.repo.UpdateTagRebuildTaskStatus(ctx, taskID, "pending", "running")
				if err != nil {
					logger.Error("claim tag rebuild task failed", "task_id", taskID, "error", err)
					continue
				}
				if !claimed {
					continue
				}
				s.incMetric("tag_rebuild_tasks_claimed_total")

				_, userIDs, scope, err := s.repo.GetTagRebuildTaskExecution(ctx, taskID)
				if err != nil {
					logger.Error("load tag rebuild task request failed", "task_id", taskID, "error", err)
					if failErr := s.repo.FailTagRebuildTask(ctx, taskID, err.Error()); failErr == nil {
						s.incMetric("tag_rebuild_tasks_failed_total")
					}
					continue
				}
				if scope == "" {
					if failErr := s.repo.FailTagRebuildTask(ctx, taskID, "tag rebuild task not found"); failErr == nil {
						s.incMetric("tag_rebuild_tasks_failed_total")
					}
					continue
				}

				response, err := s.executeTagRebuildTask(ctx, taskID, userIDs, scope)
				if err != nil {
					logger.Error("execute tag rebuild task failed", "task_id", taskID, "error", err)
					if failErr := s.repo.FailTagRebuildTask(ctx, taskID, err.Error()); failErr == nil {
						s.incMetric("tag_rebuild_tasks_failed_total")
					}
					continue
				}
				s.recordTagRebuildCompletionMetrics(response)
			}
		}
	}
}

func (s *TagService) GetTagsByUserID(ctx context.Context, userID int64) ([]domain.UserTag, error) {
	return s.repo.ListActiveTags(ctx, userID)
}

func (s *TagService) GetTagState(ctx context.Context, userID int64) (*domain.TagState, error) {
	return s.repo.GetTagState(ctx, userID)
}

func (s *TagService) RebuildTags(ctx context.Context, userID int64) (*domain.TagState, error) {
	eventsToReplay, err := s.repo.ListMessageEventsByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if err := s.repo.ResetUserDerivedState(ctx, userID); err != nil {
		return nil, err
	}
	for _, event := range eventsToReplay {
		result, err := s.evaluateMessage(ctx, event)
		if err != nil {
			return nil, err
		}
		if err := s.repo.ReplayMessage(ctx, event, result); err != nil {
			return nil, err
		}
	}

	if err := s.syncDerivedTags(ctx, userID); err != nil {
		return nil, err
	}

	state, err := s.repo.GetTagState(ctx, userID)
	if err != nil {
		return nil, err
	}
	if err := s.publishUserTagChanged(ctx, events.UserTagChanged{
		UserID:    userID,
		Reason:    "manual_rebuild",
		ChangedAt: time.Now(),
	}); err != nil {
		return nil, err
	}
	s.incMetric("rebuild_requests_total")
	return state, nil
}

func (s *TagService) RebuildTagsBatch(ctx context.Context, request domain.TagRebuildBatchRequest, actor string) (*domain.TagRebuildBatchResponse, error) {
	normalized, userIDs, scope, err := s.resolveBatchRebuildRequest(ctx, request)
	if err != nil {
		return nil, err
	}

	if normalized.Async {
		taskID, err := s.repo.CreateTagRebuildTask(ctx, actor, scope, normalized, userIDs, "pending")
		if err != nil {
			return nil, err
		}
		s.incMetric("tag_rebuild_tasks_created_total")
		return &domain.TagRebuildBatchResponse{
			TaskID:    taskID,
			Status:    "pending",
			Scope:     scope,
			Requested: len(userIDs),
			Succeeded: 0,
			Failed:    0,
			UserIDs:   append([]int64{}, userIDs...),
			Failures:  []domain.TagRebuildBatchFailure{},
		}, nil
	}

	taskID, err := s.repo.CreateTagRebuildTask(ctx, actor, scope, normalized, userIDs, "running")
	if err != nil {
		return nil, err
	}
	s.incMetric("tag_rebuild_tasks_created_total")

	response, err := s.executeTagRebuildTask(ctx, taskID, userIDs, scope)
	if err != nil {
		if failErr := s.repo.FailTagRebuildTask(ctx, taskID, err.Error()); failErr != nil {
			return nil, errors.Join(err, failErr)
		}
		s.incMetric("tag_rebuild_tasks_failed_total")
		return nil, err
	}
	s.recordTagRebuildCompletionMetrics(response)
	return response, nil
}

func (s *TagService) ListTagRebuildTasks(ctx context.Context, request domain.TagRebuildTaskListRequest) (*domain.TagRebuildTaskListResponse, error) {
	normalized, err := normalizeTagRebuildTaskListRequest(request)
	if err != nil {
		return nil, err
	}
	return s.repo.ListTagRebuildTasks(ctx, normalized)
}

func (s *TagService) GetTagRebuildTaskStats(ctx context.Context, request domain.TagRebuildTaskStatsRequest) (*domain.TagRebuildTaskStatsResponse, error) {
	normalized, err := normalizeTagRebuildTaskStatsRequest(request)
	if err != nil {
		return nil, err
	}
	return s.repo.GetTagRebuildTaskStats(ctx, normalized)
}

func (s *TagService) GetTagRebuildTask(ctx context.Context, taskID int64) (*domain.TagRebuildTaskDetail, error) {
	return s.repo.GetTagRebuildTask(ctx, taskID)
}

func (s *TagService) GetTagRebuildTaskFailuresPage(ctx context.Context, taskID int64, page, size int) (*domain.TagRebuildTaskFailurePage, error) {
	page, size, err := normalizeTagRebuildFailurePage(page, size)
	if err != nil {
		return nil, err
	}
	return s.repo.GetTagRebuildTaskFailuresPage(ctx, taskID, page, size)
}

func (s *TagService) CancelTagRebuildTask(ctx context.Context, taskID int64, actor string) (*domain.TagRebuildTaskDetail, error) {
	detail, err := s.repo.GetTagRebuildTask(ctx, taskID)
	if err != nil || detail == nil {
		return detail, err
	}

	switch detail.Status {
	case "pending":
		changed, err := s.repo.UpdateTagRebuildTaskStatus(ctx, taskID, "pending", "cancelled")
		if err != nil {
			return nil, err
		}
		if !changed {
			detail, err = s.repo.GetTagRebuildTask(ctx, taskID)
			if err != nil || detail == nil {
				return detail, err
			}
			if detail.Status != "running" {
				return detail, nil
			}
			changed, err = s.repo.MarkTagRebuildTaskCancelled(ctx, taskID, "running", actor)
			if err != nil {
				return nil, err
			}
			if !changed {
				return s.repo.GetTagRebuildTask(ctx, taskID)
			}
			break
		}
		if detail.Status != "running" {
			response := domain.TagRebuildBatchResponse{
				TaskID:           taskID,
				Status:           "cancelled",
				Scope:            detail.Scope,
				Requested:        len(detail.UserIDs),
				Cancelled:        len(detail.UserIDs),
				UserIDs:          append([]int64{}, detail.UserIDs...),
				CancelledUserIDs: append([]int64{}, detail.UserIDs...),
				Failures:         []domain.TagRebuildBatchFailure{},
			}
			if err := s.repo.CompleteTagRebuildTask(ctx, taskID, response); err != nil {
				return nil, err
			}
			s.recordTagRebuildCompletionMetrics(&response)
			break
		}
	case "running":
		changed, err := s.repo.MarkTagRebuildTaskCancelled(ctx, taskID, "running", actor)
		if err != nil {
			return nil, err
		}
		if !changed {
			return s.repo.GetTagRebuildTask(ctx, taskID)
		}
	case "completed", "failed", "cancelled":
		return nil, errors.New("tag rebuild task is not cancellable")
	default:
		return nil, errors.New("unsupported tag rebuild task status")
	}

	return s.repo.GetTagRebuildTask(ctx, taskID)
}

func (s *TagService) GetTagRebuildTaskItemsPage(ctx context.Context, taskID int64, page, size int, statusFilter string) (*domain.TagRebuildTaskItemPage, error) {
	page, size, err := normalizeTagRebuildItemPage(page, size)
	if err != nil {
		return nil, err
	}
	statusFilter, err = normalizeTagRebuildItemStatusFilter(statusFilter)
	if err != nil {
		return nil, err
	}
	return s.repo.GetTagRebuildTaskItemsPage(ctx, taskID, page, size, statusFilter)
}

func (s *TagService) ExportTagRebuildTaskCSV(ctx context.Context, taskID int64, statusFilter string) (*domain.TagRebuildExport, error) {
	statusFilter, err := normalizeTagRebuildItemStatusFilter(statusFilter)
	if err != nil {
		return nil, err
	}

	detail, err := s.repo.GetTagRebuildTask(ctx, taskID)
	if err != nil || detail == nil {
		return nil, err
	}
	if detail.Status == "pending" || detail.Status == "running" {
		return nil, errors.New("tag rebuild task is not finished")
	}

	items, err := s.repo.ListTagRebuildTaskItems(ctx, taskID, statusFilter)
	if err != nil {
		return nil, err
	}
	payload, err := buildTagRebuildCSV(items)
	if err != nil {
		return nil, err
	}

	filename := fmt.Sprintf("tag-rebuild-task-%d.csv", taskID)
	if statusFilter != "" {
		filename = fmt.Sprintf("tag-rebuild-task-%d-%s.csv", taskID, statusFilter)
	}
	return &domain.TagRebuildExport{
		Filename: filename,
		Content:  payload,
	}, nil
}

func (s *TagService) QueryUserIDs(ctx context.Context, request domain.TagUserQueryRequest) (*domain.TagUserQueryResponse, error) {
	normalized, err := normalizeTagUserQueryRequest(request)
	if err != nil {
		return nil, err
	}

	userIDs, total, err := s.repo.QueryUserIDs(ctx, normalized)
	if err != nil {
		return nil, err
	}

	return &domain.TagUserQueryResponse{
		Total:   total,
		UserIDs: userIDs,
	}, nil
}

func (s *TagService) ListRecentActiveUserIDs(ctx context.Context, limit int) (*domain.RecentActiveUsersResponse, error) {
	if limit <= 0 {
		limit = 100
	}
	if limit > 1000 {
		limit = 1000
	}

	userIDs, err := s.repo.ListRecentActiveUserIDs(ctx, limit)
	if err != nil {
		return nil, err
	}

	return &domain.RecentActiveUsersResponse{
		Limit:   limit,
		UserIDs: userIDs,
	}, nil
}

func (s *TagService) handleDelivery(ctx context.Context, delivery amqp091.Delivery) error {
	var event events.SmsMessageCreated
	if err := json.Unmarshal(delivery.Body, &event); err != nil {
		return err
	}

	result, err := s.evaluateMessage(ctx, event)
	if err != nil {
		return err
	}
	duplicate, err := s.repo.ProcessMessage(ctx, event, result)
	if err != nil {
		return err
	}
	if duplicate {
		return nil
	}

	if err := s.syncDerivedTags(ctx, event.UserID); err != nil {
		return err
	}

	return s.publishUserTagChanged(ctx, events.UserTagChanged{
		UserID:    event.UserID,
		MessageID: event.MessageID,
		Reason:    "message_processed",
		ChangedAt: time.Now(),
	})
}

func (s *TagService) publishUserTagChanged(ctx context.Context, event events.UserTagChanged) error {
	if err := s.publisher.Publish(ctx, s.userTagRoutingKey, event); err != nil {
		return err
	}
	s.incMetric("publisher_messages_total")
	return nil
}

func (s *TagService) incMetric(name string) {
	if s.registry == nil {
		return
	}
	s.registry.Inc(name)
}

func (s *TagService) addMetric(name string, delta int64) {
	if s.registry == nil {
		return
	}
	s.registry.Add(name, delta)
}

func (s *TagService) syncDerivedTags(ctx context.Context, userID int64) error {
	state, err := s.repo.GetTagState(ctx, userID)
	if err != nil {
		return err
	}
	if state == nil || state.Stats == nil {
		return nil
	}

	now := time.Now()
	stats := state.Stats
	activityLevel := classifyActivity(stats.MsgCount7D)
	lastGapDays := int(now.Sub(stats.LastMessageAt).Hours() / 24)
	if lastGapDays < 0 {
		lastGapDays = 0
	}
	nightRatioHigh := isNightMessageRatioHigh(stats.NightMessageCount30D, stats.MsgCount30D)

	if err := s.repo.ReplaceSingleTag(ctx, domain.UserTag{
		UserID:     userID,
		TagCode:    "message_activity_level",
		TagValue:   activityLevel,
		Score:      scoreByActivity(activityLevel),
		Confidence: 0.95,
		Source:     "aggregated",
		IsPrimary:  true,
		UpdatedAt:  now,
	}); err != nil {
		return err
	}

	if err := s.repo.ReplaceSingleTag(ctx, domain.UserTag{
		UserID:     userID,
		TagCode:    "msg_count_7d",
		TagValue:   formatInt(stats.MsgCount7D),
		Score:      1,
		Confidence: 1,
		Source:     "aggregated",
		IsPrimary:  true,
		UpdatedAt:  now,
	}); err != nil {
		return err
	}

	if err := s.repo.ReplaceSingleTag(ctx, domain.UserTag{
		UserID:     userID,
		TagCode:    "msg_count_30d",
		TagValue:   formatInt(stats.MsgCount30D),
		Score:      1,
		Confidence: 1,
		Source:     "aggregated",
		IsPrimary:  true,
		UpdatedAt:  now,
	}); err != nil {
		return err
	}

	if err := s.repo.ReplaceSingleTag(ctx, domain.UserTag{
		UserID:     userID,
		TagCode:    "message_days_30d",
		TagValue:   formatInt(stats.MessageDays30D),
		Score:      1,
		Confidence: 1,
		Source:     "aggregated",
		IsPrimary:  true,
		UpdatedAt:  now,
	}); err != nil {
		return err
	}

	if err := s.repo.ReplaceSingleTag(ctx, domain.UserTag{
		UserID:     userID,
		TagCode:    "last_message_gap_days",
		TagValue:   formatInt(lastGapDays),
		Score:      1,
		Confidence: 1,
		Source:     "aggregated",
		IsPrimary:  true,
		UpdatedAt:  now,
	}); err != nil {
		return err
	}

	dominantSlot := state.Stats.DominantSlot
	if dominantSlot == "" {
		dominantSlot = "morning"
	}
	if err := s.repo.ReplaceSingleTag(ctx, domain.UserTag{
		UserID:     userID,
		TagCode:    "dominant_time_slot",
		TagValue:   dominantSlot,
		Score:      1,
		Confidence: 0.9,
		Source:     "aggregated",
		IsPrimary:  true,
		UpdatedAt:  now,
	}); err != nil {
		return err
	}

	if nightRatioHigh {
		if err := s.repo.ReplaceSingleTag(ctx, domain.UserTag{
			UserID:     userID,
			TagCode:    "night_message_ratio_high",
			TagValue:   "true",
			Score:      0.78,
			Confidence: 0.8,
			Source:     "aggregated",
			IsPrimary:  true,
			UpdatedAt:  now,
		}); err != nil {
			return err
		}
	} else {
		if err := s.repo.DeleteTagCode(ctx, userID, "night_message_ratio_high"); err != nil {
			return err
		}
	}

	if stats.RecentAuthCount >= 5 {
		expiresAt := now.Add(72 * time.Hour)
		if err := s.repo.ReplaceSingleTag(ctx, domain.UserTag{
			UserID:     userID,
			TagCode:    "risk_high_verification_code_rate",
			TagValue:   "true",
			Score:      0.95,
			Confidence: 0.9,
			Source:     "aggregated",
			IsPrimary:  true,
			UpdatedAt:  now,
			ExpiresAt:  &expiresAt,
		}); err != nil {
			return err
		}
	} else {
		if err := s.repo.DeleteTagCode(ctx, userID, "risk_high_verification_code_rate"); err != nil {
			return err
		}
	}

	if stats.RecentAuthCount >= 3 && stats.RecentAuthPlatformCount >= 3 {
		expiresAt := now.Add(72 * time.Hour)
		if err := s.repo.ReplaceSingleTag(ctx, domain.UserTag{
			UserID:     userID,
			TagCode:    "risk_multi_platform_code",
			TagValue:   "true",
			Score:      0.93,
			Confidence: 0.88,
			Source:     "aggregated",
			IsPrimary:  true,
			UpdatedAt:  now,
			ExpiresAt:  &expiresAt,
		}); err != nil {
			return err
		}
	} else {
		if err := s.repo.DeleteTagCode(ctx, userID, "risk_multi_platform_code"); err != nil {
			return err
		}
	}

	if stats.DominantSlot == "night" && stats.NightMessageCount30D >= 3 && nightRatioHigh {
		if err := s.repo.ReplaceSingleTag(ctx, domain.UserTag{
			UserID:     userID,
			TagCode:    "risk_abnormal_night",
			TagValue:   "true",
			Score:      0.82,
			Confidence: 0.8,
			Source:     "aggregated",
			IsPrimary:  true,
			UpdatedAt:  now,
		}); err != nil {
			return err
		}
	} else {
		if err := s.repo.DeleteTagCode(ctx, userID, "risk_abnormal_night"); err != nil {
			return err
		}
	}

	stage := firstTagValue(state.Tags, "journey_stage")
	if lastGapDays > 30 {
		stage = "silent"
	}
	if stage == "" {
		stage = "active"
	}
	if err := s.repo.ReplaceSingleTag(ctx, domain.UserTag{
		UserID:     userID,
		TagCode:    "journey_stage",
		TagValue:   stage,
		Score:      0.8,
		Confidence: 0.75,
		Source:     "aggregated",
		IsPrimary:  true,
		UpdatedAt:  now,
	}); err != nil {
		return err
	}

	return nil
}

func isNightMessageRatioHigh(nightCount, totalCount int) bool {
	if totalCount < 4 {
		return false
	}
	return nightCount*2 >= totalCount
}

func firstTagValue(tags []domain.UserTag, tagCode string) string {
	for _, tag := range tags {
		if tag.TagCode == tagCode {
			return tag.TagValue
		}
	}
	return ""
}

func classifyActivity(count int) string {
	switch {
	case count >= 10:
		return "high"
	case count >= 3:
		return "medium"
	default:
		return "low"
	}
}

func scoreByActivity(level string) float64 {
	switch level {
	case "high":
		return 1
	case "medium":
		return 0.7
	default:
		return 0.4
	}
}

func formatInt(value int) string {
	return fmt.Sprintf("%d", value)
}

func (s *TagService) executeTagRebuildTask(ctx context.Context, taskID int64, userIDs []int64, scope string) (*domain.TagRebuildBatchResponse, error) {
	response := &domain.TagRebuildBatchResponse{
		TaskID:    taskID,
		Status:    "completed",
		Scope:     scope,
		Requested: len(userIDs),
		Succeeded: 0,
		Failed:    0,
		UserIDs:   append([]int64{}, userIDs...),
		Failures:  make([]domain.TagRebuildBatchFailure, 0),
	}

	for _, userID := range userIDs {
		status, err := s.repo.GetTagRebuildTaskStatus(ctx, taskID)
		if err != nil {
			return nil, err
		}
		if status == "cancelled" {
			remaining := append([]int64{}, userIDs[response.Succeeded+response.Failed:]...)
			response.Status = "cancelled"
			response.Cancelled = len(remaining)
			response.CancelledUserIDs = remaining
			break
		}
		if status != "running" {
			return nil, fmt.Errorf("tag rebuild task is no longer running")
		}

		state, err := s.RebuildTags(ctx, userID)
		if err != nil {
			response.Failed++
			response.Failures = append(response.Failures, domain.TagRebuildBatchFailure{UserID: userID, Error: err.Error()})
			continue
		}
		if state == nil {
			response.Failed++
			response.Failures = append(response.Failures, domain.TagRebuildBatchFailure{UserID: userID, Error: "tag state not found"})
			continue
		}
		response.Succeeded++
	}

	if err := s.repo.CompleteTagRebuildTask(ctx, taskID, *response); err != nil {
		return nil, err
	}
	return response, nil
}

func (s *TagService) recordTagRebuildCompletionMetrics(response *domain.TagRebuildBatchResponse) {
	if response == nil {
		return
	}
	switch response.Status {
	case "completed":
		s.incMetric("tag_rebuild_tasks_completed_total")
	case "failed":
		s.incMetric("tag_rebuild_tasks_failed_total")
	case "cancelled":
		s.incMetric("tag_rebuild_tasks_cancelled_total")
	}
	s.addMetric("tag_rebuild_items_success_total", int64(response.Succeeded))
	s.addMetric("tag_rebuild_items_failed_total", int64(response.Failed))
	s.addMetric("tag_rebuild_items_cancelled_total", int64(response.Cancelled))
}

func normalizeTaskListPage(page, size int) (int, int, error) {
	if page <= 0 {
		page = 1
	}
	if size <= 0 {
		size = 20
	}
	if size > 200 {
		return 0, 0, errors.New("size must be <= 200")
	}
	return page, size, nil
}

func normalizeTagRebuildTaskListRequest(request domain.TagRebuildTaskListRequest) (domain.TagRebuildTaskListRequest, error) {
	request.Actor = strings.TrimSpace(request.Actor)
	request.Status = strings.ToLower(strings.TrimSpace(request.Status))
	request.Scope = strings.ToLower(strings.TrimSpace(request.Scope))

	page, size, err := normalizeTaskListPage(request.Page, request.Size)
	if err != nil {
		return domain.TagRebuildTaskListRequest{}, err
	}
	request.Page = page
	request.Size = size

	switch request.Status {
	case "", "pending", "running", "completed", "failed", "cancelled":
	default:
		return domain.TagRebuildTaskListRequest{}, errors.New("unsupported status")
	}
	switch request.Scope {
	case "", "explicit_user_ids", "recent_active_users":
	default:
		return domain.TagRebuildTaskListRequest{}, errors.New("unsupported scope")
	}
	if request.CreatedFrom != nil && request.CreatedTo != nil && request.CreatedFrom.After(*request.CreatedTo) {
		return domain.TagRebuildTaskListRequest{}, errors.New("created_from must be <= created_to")
	}
	return request, nil
}

func normalizeTagRebuildTaskStatsRequest(request domain.TagRebuildTaskStatsRequest) (domain.TagRebuildTaskStatsRequest, error) {
	request.Actor = strings.TrimSpace(request.Actor)
	request.Status = strings.ToLower(strings.TrimSpace(request.Status))
	request.Scope = strings.ToLower(strings.TrimSpace(request.Scope))

	switch request.Status {
	case "", "pending", "running", "completed", "failed", "cancelled":
	default:
		return domain.TagRebuildTaskStatsRequest{}, errors.New("unsupported status")
	}
	switch request.Scope {
	case "", "explicit_user_ids", "recent_active_users":
	default:
		return domain.TagRebuildTaskStatsRequest{}, errors.New("unsupported scope")
	}
	if request.CreatedFrom != nil && request.CreatedTo != nil && request.CreatedFrom.After(*request.CreatedTo) {
		return domain.TagRebuildTaskStatsRequest{}, errors.New("created_from must be <= created_to")
	}
	return request, nil
}

func normalizeBatchRebuildRequest(request domain.TagRebuildBatchRequest, fallbackLimit int) (domain.TagRebuildBatchRequest, error) {
	seen := make(map[int64]struct{}, len(request.UserIDs))
	userIDs := make([]int64, 0, len(request.UserIDs))
	for _, userID := range request.UserIDs {
		if userID <= 0 {
			continue
		}
		if _, ok := seen[userID]; ok {
			continue
		}
		seen[userID] = struct{}{}
		userIDs = append(userIDs, userID)
	}
	request.UserIDs = userIDs

	if request.Limit <= 0 {
		request.Limit = fallbackLimit
	}
	if request.Limit <= 0 {
		request.Limit = 100
	}
	if request.Limit > 1000 {
		return domain.TagRebuildBatchRequest{}, errors.New("limit must be <= 1000")
	}
	if len(request.UserIDs) == 0 && request.Limit <= 0 {
		return domain.TagRebuildBatchRequest{}, errors.New("limit is required")
	}
	return request, nil
}

func normalizeTagRebuildFailurePage(page, size int) (int, int, error) {
	if page <= 0 {
		page = 1
	}
	if size <= 0 {
		size = 50
	}
	if size > 200 {
		return 0, 0, errors.New("size must be <= 200")
	}
	return page, size, nil
}

func normalizeTagRebuildItemPage(page, size int) (int, int, error) {
	if page <= 0 {
		page = 1
	}
	if size <= 0 {
		size = 100
	}
	if size > 200 {
		return 0, 0, errors.New("size must be <= 200")
	}
	return page, size, nil
}

func normalizeTagRebuildItemStatusFilter(status string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "":
		return "", nil
	case "success":
		return "success", nil
	case "failed":
		return "failed", nil
	case "cancelled":
		return "cancelled", nil
	default:
		return "", errors.New("unsupported item status")
	}
}

func (s *TagService) resolveBatchRebuildRequest(ctx context.Context, request domain.TagRebuildBatchRequest) (domain.TagRebuildBatchRequest, []int64, string, error) {
	normalized, err := normalizeBatchRebuildRequest(request, s.batchRebuildLimit)
	if err != nil {
		return domain.TagRebuildBatchRequest{}, nil, "", err
	}
	if len(normalized.UserIDs) > 0 {
		return normalized, normalized.UserIDs, "explicit_user_ids", nil
	}

	response, err := s.ListRecentActiveUserIDs(ctx, normalized.Limit)
	if err != nil {
		return domain.TagRebuildBatchRequest{}, nil, "", err
	}
	return normalized, response.UserIDs, "recent_active_users", nil
}

func buildTagRebuildCSV(items []domain.TagRebuildTaskItem) ([]byte, error) {
	buffer := &bytes.Buffer{}
	writer := csv.NewWriter(buffer)
	if err := writer.Write([]string{"user_id", "status", "error", "updated_at"}); err != nil {
		return nil, err
	}

	for _, item := range items {
		row := []string{
			fmt.Sprintf("%d", item.UserID),
			item.Status,
			item.Error,
			item.UpdatedAt.Format(time.RFC3339),
		}
		if err := writer.Write(row); err != nil {
			return nil, err
		}
	}

	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

func normalizeTagUserQueryRequest(request domain.TagUserQueryRequest) (domain.TagUserQueryRequest, error) {
	if len(request.Conditions) == 0 {
		return domain.TagUserQueryRequest{}, fmt.Errorf("conditions is required")
	}

	if strings.EqualFold(strings.TrimSpace(request.MatchType), "any") {
		request.MatchType = "any"
	} else {
		request.MatchType = "all"
	}
	if request.Limit <= 0 {
		request.Limit = defaultTagUserQueryLimit
	}
	if request.Limit > defaultTagUserQueryLimit {
		request.Limit = defaultTagUserQueryLimit
	}

	for index, condition := range request.Conditions {
		condition.TagCode = strings.TrimSpace(condition.TagCode)
		condition.Op = strings.ToLower(strings.TrimSpace(condition.Op))
		condition.Value = strings.TrimSpace(condition.Value)
		for valueIndex, value := range condition.Values {
			condition.Values[valueIndex] = strings.TrimSpace(value)
		}
		switch condition.Op {
		case "eq", "in", "exists", "not_exists", "gt", "gte", "lt", "lte":
		default:
			return domain.TagUserQueryRequest{}, fmt.Errorf("unsupported op")
		}
		if condition.TagCode == "" {
			return domain.TagUserQueryRequest{}, fmt.Errorf("tag_code is required")
		}
		request.Conditions[index] = condition
	}

	return request, nil
}
