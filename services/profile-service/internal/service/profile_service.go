package service

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/rabbitmq/amqp091-go"

	"user_persona/internal/contracts/events"
	"user_persona/internal/platform/broker"
	"user_persona/internal/platform/metrics"
	"user_persona/internal/platform/phone"
	"user_persona/services/profile-service/internal/domain"
	"user_persona/services/profile-service/internal/profilecache"
	"user_persona/services/profile-service/internal/repository"
	"user_persona/services/profile-service/internal/tagclient"
	"user_persona/services/profile-service/internal/userclient"
)

const segmentSnapshotLimit = 2000
const segmentTaskPollInterval = 2 * time.Second
const segmentCandidateFetchLimit = 5000

type ProfileService struct {
	repo                       *repository.Repository
	cache                      *profilecache.Cache
	userClient                 *userclient.Client
	tagClient                  *tagclient.Client
	registry                   *metrics.Registry
	maintenanceInterval        time.Duration
	segmentTaskTimeout         time.Duration
	segmentTaskMaxRetry        int
	profileRebuildTaskTimeout  time.Duration
	profileRebuildTaskMaxRetry int
	batchRebuildLimit          int
}

func NewProfileService(
	repo *repository.Repository,
	cache *profilecache.Cache,
	userClient *userclient.Client,
	tagClient *tagclient.Client,
	registry *metrics.Registry,
	maintenanceInterval time.Duration,
	segmentTaskTimeout time.Duration,
	segmentTaskMaxRetry int,
	profileRebuildTaskTimeout time.Duration,
	profileRebuildTaskMaxRetry int,
	batchRebuildLimit int,
) *ProfileService {
	return &ProfileService{
		repo:                       repo,
		cache:                      cache,
		userClient:                 userClient,
		tagClient:                  tagClient,
		registry:                   registry,
		maintenanceInterval:        maintenanceInterval,
		segmentTaskTimeout:         segmentTaskTimeout,
		segmentTaskMaxRetry:        segmentTaskMaxRetry,
		profileRebuildTaskTimeout:  profileRebuildTaskTimeout,
		profileRebuildTaskMaxRetry: profileRebuildTaskMaxRetry,
		batchRebuildLimit:          batchRebuildLimit,
	}
}

func (s *ProfileService) RunConsumer(ctx context.Context, consumer *broker.Consumer, logger *slog.Logger) {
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

func (s *ProfileService) RunMaintenanceLoop(ctx context.Context, logger *slog.Logger) {
	logger.Info("profile-service maintenance loop is disabled; tag cleanup is owned by tag-service")
	<-ctx.Done()
}

func (s *ProfileService) RunSegmentTaskLoop(ctx context.Context, logger *slog.Logger) {
	ticker := time.NewTicker(segmentTaskPollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			requeued, failed, err := s.repo.RecoverStaleSegmentTasks(ctx, s.segmentTaskTimeout, s.segmentTaskMaxRetry, 20)
			if err != nil {
				logger.Error("recover stale segment tasks failed", "error", err)
			} else if requeued > 0 || failed > 0 {
				s.addMetric("segment_tasks_requeued_total", int64(requeued))
				s.addMetric("segment_tasks_timeout_failed_total", int64(failed))
				s.addMetric("segment_tasks_failed_total", int64(failed))
				logger.Info("recovered stale segment tasks", "requeued", requeued, "failed", failed)
			}

			taskIDs, err := s.repo.ListSegmentTaskIDsByStatus(ctx, "pending", 10)
			if err != nil {
				logger.Error("list pending segment tasks failed", "error", err)
				continue
			}
			for _, taskID := range taskIDs {
				claimed, err := s.repo.UpdateSegmentTaskStatus(ctx, taskID, "pending", "running")
				if err != nil {
					logger.Error("claim segment task failed", "task_id", taskID, "error", err)
					continue
				}
				if !claimed {
					continue
				}
				s.incMetric("segment_tasks_claimed_total")

				request, err := s.repo.GetSegmentTaskRequest(ctx, taskID)
				if err != nil {
					logger.Error("load segment task request failed", "task_id", taskID, "error", err)
					if failErr := s.repo.FailSegmentTask(ctx, taskID, err.Error()); failErr == nil {
						s.incMetric("segment_tasks_failed_total")
					}
					continue
				}

				response, err := s.executeSegmentTask(ctx, taskID, request)
				if err != nil {
					logger.Error("execute segment task failed", "task_id", taskID, "error", err)
					if failErr := s.repo.FailSegmentTask(ctx, taskID, err.Error()); failErr == nil {
						s.incMetric("segment_tasks_failed_total")
					}
					continue
				}
				s.recordSegmentCompletionMetrics(response)
			}
		}
	}
}

func (s *ProfileService) RunProfileRebuildTaskLoop(ctx context.Context, logger *slog.Logger) {
	ticker := time.NewTicker(segmentTaskPollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			requeued, failed, err := s.repo.RecoverStaleProfileRebuildTasks(ctx, s.profileRebuildTaskTimeout, s.profileRebuildTaskMaxRetry, 20)
			if err != nil {
				logger.Error("recover stale profile rebuild tasks failed", "error", err)
			} else if requeued > 0 || failed > 0 {
				s.addMetric("profile_rebuild_tasks_requeued_total", int64(requeued))
				s.addMetric("profile_rebuild_tasks_timeout_failed_total", int64(failed))
				s.addMetric("profile_rebuild_tasks_failed_total", int64(failed))
				logger.Info("recovered stale profile rebuild tasks", "requeued", requeued, "failed", failed)
			}

			taskIDs, err := s.repo.ListProfileRebuildTaskIDsByStatus(ctx, "pending", 10)
			if err != nil {
				logger.Error("list pending profile rebuild tasks failed", "error", err)
				continue
			}
			for _, taskID := range taskIDs {
				claimed, err := s.repo.UpdateProfileRebuildTaskStatus(ctx, taskID, "pending", "running")
				if err != nil {
					logger.Error("claim profile rebuild task failed", "task_id", taskID, "error", err)
					continue
				}
				if !claimed {
					continue
				}
				s.incMetric("profile_rebuild_tasks_claimed_total")

				_, userIDs, scope, err := s.repo.GetProfileRebuildTaskExecution(ctx, taskID)
				if err != nil {
					logger.Error("load profile rebuild task request failed", "task_id", taskID, "error", err)
					if failErr := s.repo.FailProfileRebuildTask(ctx, taskID, err.Error()); failErr == nil {
						s.incMetric("profile_rebuild_tasks_failed_total")
					}
					continue
				}
				if scope == "" {
					if failErr := s.repo.FailProfileRebuildTask(ctx, taskID, "profile rebuild task not found"); failErr == nil {
						s.incMetric("profile_rebuild_tasks_failed_total")
					}
					continue
				}

				response, err := s.executeProfileRebuildTask(ctx, taskID, userIDs, scope)
				if err != nil {
					logger.Error("execute profile rebuild task failed", "task_id", taskID, "error", err)
					if failErr := s.repo.FailProfileRebuildTask(ctx, taskID, err.Error()); failErr == nil {
						s.incMetric("profile_rebuild_tasks_failed_total")
					}
					continue
				}
				s.recordProfileRebuildCompletionMetrics(response)
			}
		}
	}
}

func (s *ProfileService) GetProfileByUserID(ctx context.Context, userID int64, actor string) (*domain.Profile, error) {
	if err := s.repo.RecordAuditLog(ctx, actor, "by_user_id", userID, ""); err != nil {
		return nil, err
	}

	if profile, err := s.cache.GetProfile(ctx, userID); err == nil && profile != nil {
		return profile, nil
	} else if err != nil {
		return nil, err
	}

	profile, err := s.repo.GetLatestProfile(ctx, userID)
	if err != nil {
		return nil, err
	}
	if profile == nil {
		return s.RebuildProfile(ctx, userID)
	}

	if err := s.cache.SetProfile(ctx, profile); err != nil {
		return nil, err
	}
	return profile, nil
}

func (s *ProfileService) GetProfileByPhone(ctx context.Context, phoneValue, actor string) (*domain.Profile, error) {
	user, err := s.userClient.GetByPhone(ctx, phoneValue)
	if err != nil {
		return nil, err
	}
	if err := s.repo.RecordAuditLog(ctx, actor, "by_phone", user.ID, user.Phone); err != nil {
		return nil, err
	}

	if profile, err := s.cache.GetProfile(ctx, user.ID); err == nil && profile != nil {
		return profile, nil
	} else if err != nil {
		return nil, err
	}

	profile, err := s.repo.GetLatestProfile(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	if profile == nil {
		return s.RebuildProfile(ctx, user.ID)
	}

	if err := s.cache.SetProfile(ctx, profile); err != nil {
		return nil, err
	}
	return profile, nil
}

func (s *ProfileService) GetTagsByUserID(ctx context.Context, userID int64) ([]domain.UserTag, error) {
	if tags, err := s.cache.GetTags(ctx, userID); err == nil && tags != nil {
		return tags, nil
	} else if err != nil {
		return nil, err
	}

	tags, err := s.tagClient.GetTagsByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if err := s.cache.SetTags(ctx, userID, tags); err != nil {
		return nil, err
	}

	return tags, nil
}

func (s *ProfileService) RebuildProfile(ctx context.Context, userID int64) (*domain.Profile, error) {
	state, err := s.tagClient.GetTagState(ctx, userID)
	if err != nil {
		return nil, err
	}
	return s.rebuildProfileFromState(ctx, userID, state)
}

func (s *ProfileService) rebuildProfileFromState(ctx context.Context, userID int64, state *domain.TagState) (*domain.Profile, error) {
	profile := buildProfileFromTagState(userID, state, time.Now())
	if profile == nil {
		if err := s.refreshCaches(ctx, userID, nil, nil); err != nil {
			return nil, err
		}
		return nil, nil
	}

	if err := s.repo.SaveProfileSnapshot(ctx, profile); err != nil {
		return nil, err
	}
	if err := s.refreshCaches(ctx, userID, profile, state.Tags); err != nil {
		return nil, err
	}
	return profile, nil
}

func (s *ProfileService) RebuildProfilesBatch(ctx context.Context, request domain.ProfileRebuildBatchRequest, actor string) (*domain.ProfileRebuildBatchResponse, error) {
	normalized, userIDs, scope, err := s.resolveBatchRebuildRequest(ctx, request)
	if err != nil {
		return nil, err
	}

	if normalized.Async {
		taskID, err := s.repo.CreateProfileRebuildTask(ctx, actor, scope, normalized, userIDs, "pending")
		if err != nil {
			return nil, err
		}
		s.incMetric("profile_rebuild_tasks_created_total")
		return &domain.ProfileRebuildBatchResponse{
			TaskID:    taskID,
			Status:    "pending",
			Scope:     scope,
			Requested: len(userIDs),
			Succeeded: 0,
			Failed:    0,
			UserIDs:   append([]int64{}, userIDs...),
			Failures:  []domain.ProfileRebuildBatchFailure{},
		}, nil
	}

	taskID, err := s.repo.CreateProfileRebuildTask(ctx, actor, scope, normalized, userIDs, "running")
	if err != nil {
		return nil, err
	}
	s.incMetric("profile_rebuild_tasks_created_total")

	response, err := s.executeProfileRebuildTask(ctx, taskID, userIDs, scope)
	if err != nil {
		if failErr := s.repo.FailProfileRebuildTask(ctx, taskID, err.Error()); failErr != nil {
			return nil, errors.Join(err, failErr)
		}
		s.incMetric("profile_rebuild_tasks_failed_total")
		return nil, err
	}
	s.recordProfileRebuildCompletionMetrics(response)
	return response, nil
}

func (s *ProfileService) ListProfileRebuildTasks(ctx context.Context, request domain.ProfileRebuildTaskListRequest, actor string) (*domain.ProfileRebuildTaskListResponse, error) {
	normalized, err := normalizeProfileRebuildTaskListRequest(request)
	if err != nil {
		return nil, err
	}

	result, err := s.repo.ListProfileRebuildTasks(ctx, normalized)
	if err != nil {
		return nil, err
	}
	if err := s.repo.RecordAuditLog(ctx, actor, "profile_rebuild_tasks", 0, ""); err != nil {
		return nil, err
	}

	return result, nil
}

func (s *ProfileService) GetProfileRebuildTaskStats(ctx context.Context, request domain.ProfileRebuildTaskStatsRequest, actor string) (*domain.ProfileRebuildTaskStatsResponse, error) {
	normalized, err := normalizeProfileRebuildTaskStatsRequest(request)
	if err != nil {
		return nil, err
	}

	result, err := s.repo.GetProfileRebuildTaskStats(ctx, normalized)
	if err != nil {
		return nil, err
	}
	if err := s.repo.RecordAuditLog(ctx, actor, "profile_rebuild_stats", 0, ""); err != nil {
		return nil, err
	}
	return result, nil
}

func (s *ProfileService) GetProfileRebuildTask(ctx context.Context, taskID int64, actor string) (*domain.ProfileRebuildTaskDetail, error) {
	detail, err := s.repo.GetProfileRebuildTask(ctx, taskID)
	if err != nil || detail == nil {
		return detail, err
	}
	if err := s.repo.RecordAuditLog(ctx, actor, "profile_rebuild_task", 0, ""); err != nil {
		return nil, err
	}
	return detail, nil
}

func (s *ProfileService) GetProfileRebuildTaskFailuresPage(ctx context.Context, taskID int64, page, size int, actor string) (*domain.ProfileRebuildTaskFailurePage, error) {
	page, size, err := normalizeProfileRebuildFailurePage(page, size)
	if err != nil {
		return nil, err
	}

	result, err := s.repo.GetProfileRebuildTaskFailuresPage(ctx, taskID, page, size)
	if err != nil || result == nil {
		return result, err
	}
	if err := s.repo.RecordAuditLog(ctx, actor, "profile_rebuild_failures", 0, ""); err != nil {
		return nil, err
	}
	return result, nil
}

func (s *ProfileService) CancelProfileRebuildTask(ctx context.Context, taskID int64, actor string) (*domain.ProfileRebuildTaskDetail, error) {
	detail, err := s.repo.GetProfileRebuildTask(ctx, taskID)
	if err != nil || detail == nil {
		return detail, err
	}

	switch detail.Status {
	case "pending":
		changed, err := s.repo.UpdateProfileRebuildTaskStatus(ctx, taskID, "pending", "cancelled")
		if err != nil {
			return nil, err
		}
		if !changed {
			detail, err = s.repo.GetProfileRebuildTask(ctx, taskID)
			if err != nil || detail == nil {
				return detail, err
			}
			if detail.Status != "running" {
				if err := s.repo.RecordAuditLog(ctx, actor, "profile_rebuild_cancel", 0, ""); err != nil {
					return nil, err
				}
				return detail, nil
			}
			changed, err = s.repo.MarkProfileRebuildTaskCancelled(ctx, taskID, "running", actor)
			if err != nil {
				return nil, err
			}
			if !changed {
				return s.repo.GetProfileRebuildTask(ctx, taskID)
			}
			break
		}
		if detail.Status != "running" {
			response := domain.ProfileRebuildBatchResponse{
				TaskID:           taskID,
				Status:           "cancelled",
				Scope:            detail.Scope,
				Requested:        len(detail.UserIDs),
				Cancelled:        len(detail.UserIDs),
				UserIDs:          append([]int64{}, detail.UserIDs...),
				CancelledUserIDs: append([]int64{}, detail.UserIDs...),
				Failures:         []domain.ProfileRebuildBatchFailure{},
			}
			if err := s.repo.CompleteProfileRebuildTask(ctx, taskID, response); err != nil {
				return nil, err
			}
			s.recordProfileRebuildCompletionMetrics(&response)
			break
		}
	case "running":
		changed, err := s.repo.MarkProfileRebuildTaskCancelled(ctx, taskID, "running", actor)
		if err != nil {
			return nil, err
		}
		if !changed {
			return s.repo.GetProfileRebuildTask(ctx, taskID)
		}
	case "completed", "failed", "cancelled":
		return nil, errors.New("profile rebuild task is not cancellable")
	default:
		return nil, errors.New("unsupported profile rebuild task status")
	}

	result, err := s.repo.GetProfileRebuildTask(ctx, taskID)
	if err != nil || result == nil {
		return result, err
	}
	if err := s.repo.RecordAuditLog(ctx, actor, "profile_rebuild_cancel", 0, ""); err != nil {
		return nil, err
	}
	return result, nil
}

func (s *ProfileService) GetProfileRebuildTaskItemsPage(ctx context.Context, taskID int64, page, size int, statusFilter, actor string) (*domain.ProfileRebuildTaskItemPage, error) {
	page, size, err := normalizeProfileRebuildItemPage(page, size)
	if err != nil {
		return nil, err
	}
	statusFilter, err = normalizeProfileRebuildItemStatusFilter(statusFilter)
	if err != nil {
		return nil, err
	}

	result, err := s.repo.GetProfileRebuildTaskItemsPage(ctx, taskID, page, size, statusFilter)
	if err != nil || result == nil {
		return result, err
	}
	if err := s.repo.RecordAuditLog(ctx, actor, "profile_rebuild_items", 0, ""); err != nil {
		return nil, err
	}
	return result, nil
}

func (s *ProfileService) ExportProfileRebuildTaskCSV(ctx context.Context, taskID int64, statusFilter, actor string) (*domain.ProfileRebuildExport, error) {
	statusFilter, err := normalizeProfileRebuildItemStatusFilter(statusFilter)
	if err != nil {
		return nil, err
	}

	detail, err := s.repo.GetProfileRebuildTask(ctx, taskID)
	if err != nil || detail == nil {
		return nil, err
	}
	if detail.Status == "pending" || detail.Status == "running" {
		return nil, errors.New("profile rebuild task is not finished")
	}

	items, err := s.repo.ListProfileRebuildTaskItems(ctx, taskID, statusFilter)
	if err != nil {
		return nil, err
	}
	payload, err := buildProfileRebuildCSV(items)
	if err != nil {
		return nil, err
	}
	if err := s.repo.RecordAuditLog(ctx, actor, "profile_rebuild_export", 0, ""); err != nil {
		return nil, err
	}

	filename := fmt.Sprintf("profile-rebuild-task-%d.csv", taskID)
	if statusFilter != "" {
		filename = fmt.Sprintf("profile-rebuild-task-%d-%s.csv", taskID, statusFilter)
	}
	return &domain.ProfileRebuildExport{
		Filename: filename,
		Content:  payload,
	}, nil
}

func (s *ProfileService) executeProfileRebuildTask(ctx context.Context, taskID int64, userIDs []int64, scope string) (*domain.ProfileRebuildBatchResponse, error) {
	response := &domain.ProfileRebuildBatchResponse{
		TaskID:    taskID,
		Status:    "completed",
		Scope:     scope,
		Requested: len(userIDs),
		UserIDs:   append([]int64{}, userIDs...),
		Failures:  make([]domain.ProfileRebuildBatchFailure, 0),
	}

	for index, userID := range userIDs {
		status, err := s.repo.GetProfileRebuildTaskStatus(ctx, taskID)
		if err != nil {
			return nil, err
		}
		if status == "cancelled" {
			remaining := append([]int64{}, userIDs[index:]...)
			response.Status = "cancelled"
			response.Cancelled = len(remaining)
			response.CancelledUserIDs = remaining
			break
		}

		profile, err := s.RebuildProfile(ctx, userID)
		if err != nil {
			response.Failed++
			response.Failures = append(response.Failures, domain.ProfileRebuildBatchFailure{UserID: userID, Error: err.Error()})
			continue
		}
		if profile == nil {
			response.Failed++
			response.Failures = append(response.Failures, domain.ProfileRebuildBatchFailure{UserID: userID, Error: "profile not found"})
			continue
		}
		response.Succeeded++
	}

	if err := s.repo.CompleteProfileRebuildTask(ctx, taskID, *response); err != nil {
		return nil, err
	}

	return response, nil
}

func (s *ProfileService) QuerySegments(ctx context.Context, request domain.SegmentQueryRequest, actor string) (*domain.SegmentQueryResponse, error) {
	normalized, err := normalizeSegmentQuery(request)
	if err != nil {
		return nil, err
	}

	if normalized.Async {
		taskID, err := s.repo.CreateSegmentTask(ctx, actor, normalized, "pending")
		if err != nil {
			return nil, err
		}
		s.incMetric("segment_tasks_created_total")
		return &domain.SegmentQueryResponse{
			TaskID:    taskID,
			Status:    "pending",
			MatchType: normalized.MatchType,
			SortBy:    normalized.SortBy,
			SortOrder: normalized.SortOrder,
			Fields:    append([]string{}, normalized.Fields...),
			Page:      normalized.Page,
			Size:      normalized.Size,
			Items:     []domain.SegmentResultItem{},
		}, nil
	}

	taskID, err := s.repo.CreateSegmentTask(ctx, actor, normalized, "running")
	if err != nil {
		return nil, err
	}
	s.incMetric("segment_tasks_created_total")

	response, err := s.executeSegmentTask(ctx, taskID, normalized)
	if err != nil {
		if failErr := s.repo.FailSegmentTask(ctx, taskID, err.Error()); failErr == nil {
			s.incMetric("segment_tasks_failed_total")
		}
		return nil, err
	}
	s.recordSegmentCompletionMetrics(response)
	response.TaskID = taskID
	return response, nil
}

func (s *ProfileService) GetSegmentTask(ctx context.Context, taskID int64, actor string) (*domain.SegmentTaskDetail, error) {
	detail, err := s.repo.GetSegmentTask(ctx, taskID)
	if err != nil || detail == nil {
		return detail, err
	}
	detail.Items = applySegmentFieldSelection(detail.Items, detail.Fields)

	if err := s.repo.RecordAuditLog(ctx, actor, "segment_task", 0, ""); err != nil {
		return nil, err
	}

	return detail, nil
}

func (s *ProfileService) GetSegmentResultsPage(ctx context.Context, taskID int64, page, size int, actor string) (*domain.SegmentResultPage, error) {
	page, size, err := normalizeSegmentPage(page, size)
	if err != nil {
		return nil, err
	}

	result, err := s.repo.GetSegmentResultsPage(ctx, taskID, page, size)
	if err != nil || result == nil {
		return result, err
	}

	if err := s.repo.RecordAuditLog(ctx, actor, "segment_results", 0, ""); err != nil {
		return nil, err
	}

	result.Items = applySegmentFieldSelection(result.Items, result.Fields)
	return result, nil
}

func (s *ProfileService) ExportSegmentResultsCSV(ctx context.Context, taskID int64, actor string) (*domain.SegmentExport, error) {
	detail, err := s.repo.GetSegmentTask(ctx, taskID)
	if err != nil || detail == nil {
		return nil, err
	}
	if detail.Status != "completed" {
		return nil, errors.New("segment task is not completed")
	}

	payload, err := buildSegmentCSV(detail)
	if err != nil {
		return nil, err
	}
	if err := s.repo.RecordAuditLog(ctx, actor, "segment_export", 0, ""); err != nil {
		return nil, err
	}

	return &domain.SegmentExport{
		Filename: fmt.Sprintf("segment-task-%d.csv", taskID),
		Content:  payload,
	}, nil
}

func (s *ProfileService) ListSegmentTasks(ctx context.Context, request domain.SegmentTaskListRequest, actor string) (*domain.SegmentTaskListResponse, error) {
	normalized, err := normalizeSegmentTaskListRequest(request)
	if err != nil {
		return nil, err
	}

	result, err := s.repo.ListSegmentTasks(ctx, normalized)
	if err != nil {
		return nil, err
	}
	if err := s.repo.RecordAuditLog(ctx, actor, "segment_tasks", 0, ""); err != nil {
		return nil, err
	}

	return result, nil
}

func (s *ProfileService) handleDelivery(ctx context.Context, delivery amqp091.Delivery) error {
	var event events.UserTagChanged
	if err := json.Unmarshal(delivery.Body, &event); err != nil {
		return err
	}

	state, err := s.tagClient.GetTagState(ctx, event.UserID)
	if err != nil {
		return err
	}

	_, err = s.rebuildProfileFromState(ctx, event.UserID, state)
	return err
}

func (s *ProfileService) refreshCaches(ctx context.Context, userID int64, profile *domain.Profile, tags []domain.UserTag) error {
	if profile != nil {
		if err := s.cache.SetProfile(ctx, profile); err != nil {
			return err
		}
	} else {
		if err := s.cache.DeleteProfile(ctx, userID); err != nil {
			return err
		}
	}

	if len(tags) == 0 {
		return s.cache.DeleteTags(ctx, userID)
	}

	return s.cache.SetTags(ctx, userID, tags)
}

func buildProfileFromTagState(userID int64, state *domain.TagState, now time.Time) *domain.Profile {
	if state == nil {
		return nil
	}

	tags := state.Tags
	stats := state.Stats
	if len(tags) == 0 && stats == nil && strings.TrimSpace(state.Phone) == "" {
		return nil
	}

	lastGapDays := firstIntTagValue(tags, "last_message_gap_days")
	if lastGapDays < 0 && stats != nil && !stats.LastMessageAt.IsZero() {
		lastGapDays = int(now.Sub(stats.LastMessageAt).Hours() / 24)
	}
	if lastGapDays < 0 {
		lastGapDays = 0
	}

	messageActivityLevel := firstTagValue(tags, "message_activity_level")
	if messageActivityLevel == "" && stats != nil {
		messageActivityLevel = classifyActivity(stats.MsgCount7D)
	}

	msgCount7D := firstIntTagValue(tags, "msg_count_7d")
	if msgCount7D < 0 && stats != nil {
		msgCount7D = stats.MsgCount7D
	}
	if msgCount7D < 0 {
		msgCount7D = 0
	}

	msgCount30D := firstIntTagValue(tags, "msg_count_30d")
	if msgCount30D < 0 && stats != nil {
		msgCount30D = stats.MsgCount30D
	}
	if msgCount30D < 0 {
		msgCount30D = 0
	}

	messageDays30D := firstIntTagValue(tags, "message_days_30d")
	if messageDays30D < 0 && stats != nil {
		messageDays30D = stats.MessageDays30D
	}
	if messageDays30D < 0 {
		messageDays30D = 0
	}

	nightMessageRatioHigh := firstBoolTagValue(tags, "night_message_ratio_high")
	if !nightMessageRatioHigh && stats != nil {
		nightMessageRatioHigh = isNightMessageRatioHigh(stats.NightMessageCount30D, stats.MsgCount30D)
	}

	dominantTimeSlot := firstTagValue(tags, "dominant_time_slot")
	if dominantTimeSlot == "" && stats != nil {
		dominantTimeSlot = strings.TrimSpace(stats.DominantSlot)
	}
	if dominantTimeSlot == "" {
		dominantTimeSlot = "morning"
	}

	journeyStage := firstTagValue(tags, "journey_stage")
	if journeyStage == "" {
		if lastGapDays > 30 {
			journeyStage = "silent"
		} else {
			journeyStage = "active"
		}
	}

	var lastMessageAt time.Time
	if stats != nil {
		lastMessageAt = stats.LastMessageAt
	}

	return &domain.Profile{
		UserID:                userID,
		Phone:                 state.Phone,
		PhoneMasked:           phone.Mask(state.Phone),
		MsgCount7D:            msgCount7D,
		MsgCount30D:           msgCount30D,
		MessageDays30D:        messageDays30D,
		MessageActivityLevel:  messageActivityLevel,
		LastMessageGapDays:    lastGapDays,
		NightMessageRatioHigh: nightMessageRatioHigh,
		DominantTimeSlot:      dominantTimeSlot,
		TopBizThemes:          collectTagSuffixes(tags, "biz_theme_"),
		Intents:               collectTagSuffixes(tags, "intent_"),
		JourneyStage:          journeyStage,
		RiskLevel:             riskLevelFromTags(tags, nightMessageRatioHigh),
		LastMessageAt:         lastMessageAt,
		UpdatedAt:             now,
	}
}

func firstTagValue(tags []domain.UserTag, tagCode string) string {
	for _, tag := range tags {
		if tag.TagCode == tagCode {
			return strings.TrimSpace(tag.TagValue)
		}
	}
	return ""
}

func firstIntTagValue(tags []domain.UserTag, tagCode string) int {
	value := firstTagValue(tags, tagCode)
	if value == "" {
		return -1
	}

	parsed, err := strconv.Atoi(value)
	if err != nil {
		return -1
	}
	return parsed
}

func firstBoolTagValue(tags []domain.UserTag, tagCode string) bool {
	return strings.EqualFold(firstTagValue(tags, tagCode), "true")
}

func collectTagSuffixes(tags []domain.UserTag, prefix string) []string {
	if len(tags) == 0 {
		return nil
	}

	values := make([]string, 0)
	seen := make(map[string]struct{})
	for _, tag := range tags {
		if !strings.HasPrefix(tag.TagCode, prefix) {
			continue
		}
		value := strings.TrimSpace(strings.TrimPrefix(tag.TagCode, prefix))
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		values = append(values, value)
	}
	return values
}

func riskLevelFromTags(tags []domain.UserTag, nightMessageRatioHigh bool) string {
	if firstBoolTagValue(tags, "risk_high_verification_code_rate") ||
		firstBoolTagValue(tags, "risk_multi_platform_code") ||
		firstBoolTagValue(tags, "risk_sensitive_keywords") {
		return "high"
	}
	if firstBoolTagValue(tags, "risk_abnormal_night") || nightMessageRatioHigh {
		return "medium"
	}
	return "low"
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

func isNightMessageRatioHigh(nightCount, totalCount int) bool {
	if totalCount < 4 {
		return false
	}
	return nightCount*2 >= totalCount
}

func splitSegmentConditions(conditions []domain.SegmentCondition) ([]domain.SegmentCondition, []domain.SegmentCondition) {
	tagConditions := make([]domain.SegmentCondition, 0)
	profileConditions := make([]domain.SegmentCondition, 0)

	for _, condition := range conditions {
		if strings.EqualFold(strings.TrimSpace(condition.Scope), "profile") {
			profileConditions = append(profileConditions, condition)
			continue
		}
		tagConditions = append(tagConditions, condition)
	}

	return tagConditions, profileConditions
}

func mergeUniqueUserIDs(groups ...[]int64) []int64 {
	seen := make(map[int64]struct{})
	userIDs := make([]int64, 0)
	for _, group := range groups {
		for _, userID := range group {
			if _, ok := seen[userID]; ok {
				continue
			}
			seen[userID] = struct{}{}
			userIDs = append(userIDs, userID)
		}
	}
	return userIDs
}

func (s *ProfileService) incMetric(name string) {
	if s.registry == nil {
		return
	}
	s.registry.Inc(name)
}

func (s *ProfileService) addMetric(name string, delta int64) {
	if s.registry == nil {
		return
	}
	s.registry.Add(name, delta)
}

func (s *ProfileService) recordSegmentCompletionMetrics(response *domain.SegmentQueryResponse) {
	if response == nil {
		return
	}
	if response.Status == "completed" {
		s.incMetric("segment_tasks_completed_total")
	}
	s.addMetric("segment_query_hits_total", int64(response.Total))
}

func (s *ProfileService) recordProfileRebuildCompletionMetrics(response *domain.ProfileRebuildBatchResponse) {
	if response == nil {
		return
	}

	switch response.Status {
	case "completed":
		s.incMetric("profile_rebuild_tasks_completed_total")
	case "cancelled":
		s.incMetric("profile_rebuild_tasks_cancelled_total")
	case "failed":
		s.incMetric("profile_rebuild_tasks_failed_total")
	}

	s.addMetric("profile_rebuild_items_success_total", int64(response.Succeeded))
	s.addMetric("profile_rebuild_items_failed_total", int64(response.Failed))
	s.addMetric("profile_rebuild_items_cancelled_total", int64(response.Cancelled))
}

func normalizeSegmentQuery(request domain.SegmentQueryRequest) (domain.SegmentQueryRequest, error) {
	if len(request.Conditions) == 0 {
		return domain.SegmentQueryRequest{}, errors.New("conditions is required")
	}
	page, size, err := normalizeSegmentPage(request.Page, request.Size)
	if err != nil {
		return domain.SegmentQueryRequest{}, err
	}
	request.Page = page
	request.Size = size

	for index, condition := range request.Conditions {
		condition.Scope = strings.ToLower(strings.TrimSpace(condition.Scope))
		if condition.Scope == "" {
			condition.Scope = "tag"
		}
		condition.TagCode = strings.TrimSpace(condition.TagCode)
		condition.Op = strings.ToLower(strings.TrimSpace(condition.Op))
		condition.Value = strings.TrimSpace(condition.Value)
		for valueIndex, value := range condition.Values {
			condition.Values[valueIndex] = strings.TrimSpace(value)
		}
		if condition.Scope != "tag" && condition.Scope != "profile" {
			return domain.SegmentQueryRequest{}, errors.New("unsupported scope")
		}
		if condition.TagCode == "" {
			return domain.SegmentQueryRequest{}, errors.New("tag_code is required")
		}
		if condition.Scope == "profile" && !isSupportedSegmentProfileField(condition.TagCode) {
			return domain.SegmentQueryRequest{}, errors.New("unsupported profile field")
		}
		switch condition.Op {
		case "eq", "in", "exists", "not_exists", "gt", "gte", "lt", "lte":
		default:
			return domain.SegmentQueryRequest{}, errors.New("unsupported op")
		}
		request.Conditions[index] = condition
	}

	request.MatchType = strings.ToLower(strings.TrimSpace(request.MatchType))
	if request.MatchType == "" {
		request.MatchType = "all"
	}
	switch request.MatchType {
	case "all", "any":
	default:
		return domain.SegmentQueryRequest{}, errors.New("unsupported match_type")
	}

	fields, err := normalizeSegmentFields(request.Fields)
	if err != nil {
		return domain.SegmentQueryRequest{}, err
	}
	request.Fields = fields

	request.SortBy = strings.ToLower(strings.TrimSpace(request.SortBy))
	if request.SortBy == "" {
		request.SortBy = "user_id"
	}
	switch request.SortBy {
	case "user_id", "msg_count_7d", "msg_count_30d", "message_days_30d", "updated_at", "last_message_gap_days", "last_message_at", "night_message_ratio_high", "journey_stage", "risk_level", "message_activity_level":
	default:
		return domain.SegmentQueryRequest{}, errors.New("unsupported sort_by")
	}

	request.SortOrder = strings.ToLower(strings.TrimSpace(request.SortOrder))
	if request.SortOrder == "" {
		request.SortOrder = "asc"
	}
	switch request.SortOrder {
	case "asc", "desc":
	default:
		return domain.SegmentQueryRequest{}, errors.New("unsupported sort_order")
	}

	return request, nil
}

func normalizeSegmentPage(page, size int) (int, int, error) {
	if page <= 0 {
		page = 1
	}
	if size <= 0 {
		size = 100
	}
	if size > 500 {
		return 0, 0, errors.New("size must be <= 500")
	}
	if (page-1)*size >= segmentSnapshotLimit {
		return 0, 0, errors.New("requested page exceeds stored result window")
	}
	return page, size, nil
}

func paginateSegmentItems(items []domain.SegmentResultItem, page, size int) []domain.SegmentResultItem {
	offset := (page - 1) * size
	if offset >= len(items) {
		return []domain.SegmentResultItem{}
	}

	end := offset + size
	if end > len(items) {
		end = len(items)
	}

	return items[offset:end]
}

func normalizeSegmentTaskListRequest(request domain.SegmentTaskListRequest) (domain.SegmentTaskListRequest, error) {
	request.Actor = strings.TrimSpace(request.Actor)
	request.Status = strings.ToLower(strings.TrimSpace(request.Status))
	request.SortBy = strings.ToLower(strings.TrimSpace(request.SortBy))
	request.SortOrder = strings.ToLower(strings.TrimSpace(request.SortOrder))

	page, size, err := normalizeTaskListPage(request.Page, request.Size)
	if err != nil {
		return domain.SegmentTaskListRequest{}, err
	}
	request.Page = page
	request.Size = size

	switch request.Status {
	case "", "pending", "completed", "running", "failed":
	default:
		return domain.SegmentTaskListRequest{}, errors.New("unsupported status")
	}

	if request.SortBy == "" {
		request.SortBy = "created_at"
	}
	switch request.SortBy {
	case "created_at", "total", "returned":
	default:
		return domain.SegmentTaskListRequest{}, errors.New("unsupported sort_by")
	}

	if request.SortOrder == "" {
		request.SortOrder = "desc"
	}
	switch request.SortOrder {
	case "asc", "desc":
	default:
		return domain.SegmentTaskListRequest{}, errors.New("unsupported sort_order")
	}

	if request.CreatedFrom != nil && request.CreatedTo != nil && request.CreatedFrom.After(*request.CreatedTo) {
		return domain.SegmentTaskListRequest{}, errors.New("created_from must be <= created_to")
	}

	return request, nil
}

func normalizeTaskListPage(page, size int) (int, int, error) {
	if page <= 0 {
		page = 1
	}
	if size <= 0 {
		size = 20
	}
	if size > 100 {
		return 0, 0, errors.New("size must be <= 100")
	}
	return page, size, nil
}

func normalizeProfileRebuildTaskListRequest(request domain.ProfileRebuildTaskListRequest) (domain.ProfileRebuildTaskListRequest, error) {
	request.Actor = strings.TrimSpace(request.Actor)
	request.Status = strings.ToLower(strings.TrimSpace(request.Status))
	request.Scope = strings.ToLower(strings.TrimSpace(request.Scope))

	page, size, err := normalizeTaskListPage(request.Page, request.Size)
	if err != nil {
		return domain.ProfileRebuildTaskListRequest{}, err
	}
	request.Page = page
	request.Size = size

	switch request.Status {
	case "", "pending", "running", "completed", "failed", "cancelled":
	default:
		return domain.ProfileRebuildTaskListRequest{}, errors.New("unsupported status")
	}

	switch request.Scope {
	case "", "explicit_user_ids", "recent_active_users":
	default:
		return domain.ProfileRebuildTaskListRequest{}, errors.New("unsupported scope")
	}

	if request.CreatedFrom != nil && request.CreatedTo != nil && request.CreatedFrom.After(*request.CreatedTo) {
		return domain.ProfileRebuildTaskListRequest{}, errors.New("created_from must be <= created_to")
	}

	return request, nil
}

func normalizeProfileRebuildTaskStatsRequest(request domain.ProfileRebuildTaskStatsRequest) (domain.ProfileRebuildTaskStatsRequest, error) {
	request.Actor = strings.TrimSpace(request.Actor)
	request.Status = strings.ToLower(strings.TrimSpace(request.Status))
	request.Scope = strings.ToLower(strings.TrimSpace(request.Scope))

	switch request.Status {
	case "", "pending", "running", "completed", "failed", "cancelled":
	default:
		return domain.ProfileRebuildTaskStatsRequest{}, errors.New("unsupported status")
	}

	switch request.Scope {
	case "", "explicit_user_ids", "recent_active_users":
	default:
		return domain.ProfileRebuildTaskStatsRequest{}, errors.New("unsupported scope")
	}

	if request.CreatedFrom != nil && request.CreatedTo != nil && request.CreatedFrom.After(*request.CreatedTo) {
		return domain.ProfileRebuildTaskStatsRequest{}, errors.New("created_from must be <= created_to")
	}
	return request, nil
}

func normalizeBatchRebuildRequest(request domain.ProfileRebuildBatchRequest, fallbackLimit int) (domain.ProfileRebuildBatchRequest, error) {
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
		return domain.ProfileRebuildBatchRequest{}, errors.New("limit must be <= 1000")
	}

	if len(request.UserIDs) == 0 && request.Limit <= 0 {
		return domain.ProfileRebuildBatchRequest{}, errors.New("limit is required")
	}
	return request, nil
}

func normalizeProfileRebuildFailurePage(page, size int) (int, int, error) {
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

func normalizeProfileRebuildItemPage(page, size int) (int, int, error) {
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

func normalizeProfileRebuildItemStatusFilter(status string) (string, error) {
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

func (s *ProfileService) resolveBatchRebuildRequest(ctx context.Context, request domain.ProfileRebuildBatchRequest) (domain.ProfileRebuildBatchRequest, []int64, string, error) {
	normalized, err := normalizeBatchRebuildRequest(request, s.batchRebuildLimit)
	if err != nil {
		return domain.ProfileRebuildBatchRequest{}, nil, "", err
	}
	if len(normalized.UserIDs) > 0 {
		return normalized, normalized.UserIDs, "explicit_user_ids", nil
	}

	userIDs, err := s.tagClient.ListRecentActiveUserIDs(ctx, normalized.Limit)
	if err != nil {
		return domain.ProfileRebuildBatchRequest{}, nil, "", err
	}
	return normalized, userIDs, "recent_active_users", nil
}

func normalizeSegmentFields(fields []string) ([]string, error) {
	if len(fields) == 0 {
		return nil, nil
	}

	seen := make(map[string]struct{}, len(fields))
	normalized := make([]string, 0, len(fields))
	for _, field := range fields {
		field = strings.ToLower(strings.TrimSpace(field))
		if field == "" {
			continue
		}
		if !isSupportedSegmentProfileField(field) {
			return nil, errors.New("unsupported field")
		}
		if _, ok := seen[field]; ok {
			continue
		}
		seen[field] = struct{}{}
		normalized = append(normalized, field)
	}

	return normalized, nil
}

func isSupportedSegmentProfileField(field string) bool {
	switch strings.ToLower(strings.TrimSpace(field)) {
	case "msg_count_7d", "msg_count_30d", "message_days_30d", "message_activity_level", "last_message_gap_days", "night_message_ratio_high", "dominant_time_slot", "journey_stage", "risk_level", "last_message_at", "updated_at", "top_biz_themes", "intents", "phone_masked":
		return true
	default:
		return false
	}
}

func applySegmentFieldSelection(items []domain.SegmentResultItem, fields []string) []domain.SegmentResultItem {
	if len(fields) == 0 {
		return items
	}

	projected := make([]domain.SegmentResultItem, 0, len(items))
	for _, item := range items {
		clone := item
		clone.SelectedProfile = selectProfileFields(item.Profile, fields)
		clone.Profile = nil
		projected = append(projected, clone)
	}

	return projected
}

func selectProfileFields(profile *domain.Profile, fields []string) map[string]any {
	selected := make(map[string]any, len(fields))
	if profile == nil {
		return selected
	}

	for _, field := range fields {
		switch field {
		case "msg_count_7d":
			selected[field] = profile.MsgCount7D
		case "msg_count_30d":
			selected[field] = profile.MsgCount30D
		case "message_days_30d":
			selected[field] = profile.MessageDays30D
		case "message_activity_level":
			selected[field] = profile.MessageActivityLevel
		case "last_message_gap_days":
			selected[field] = profile.LastMessageGapDays
		case "night_message_ratio_high":
			selected[field] = profile.NightMessageRatioHigh
		case "dominant_time_slot":
			selected[field] = profile.DominantTimeSlot
		case "journey_stage":
			selected[field] = profile.JourneyStage
		case "risk_level":
			selected[field] = profile.RiskLevel
		case "last_message_at":
			selected[field] = profile.LastMessageAt
		case "updated_at":
			selected[field] = profile.UpdatedAt
		case "top_biz_themes":
			selected[field] = profile.TopBizThemes
		case "intents":
			selected[field] = profile.Intents
		case "phone_masked":
			selected[field] = profile.PhoneMasked
		}
	}

	return selected
}

func (s *ProfileService) executeSegmentTask(ctx context.Context, taskID int64, request domain.SegmentQueryRequest) (*domain.SegmentQueryResponse, error) {
	snapshotItems, total, err := s.loadSegmentSnapshot(ctx, request, segmentSnapshotLimit)
	if err != nil {
		return nil, err
	}

	items := paginateSegmentItems(snapshotItems, request.Page, request.Size)
	response := &domain.SegmentQueryResponse{
		TaskID:    taskID,
		Status:    "completed",
		MatchType: request.MatchType,
		SortBy:    request.SortBy,
		SortOrder: request.SortOrder,
		Fields:    append([]string{}, request.Fields...),
		Total:     total,
		Page:      request.Page,
		Size:      request.Size,
		Items:     applySegmentFieldSelection(items, request.Fields),
	}

	persisted := *response
	persisted.Items = snapshotItems
	if err := s.repo.CompleteSegmentTask(ctx, taskID, persisted); err != nil {
		return nil, err
	}

	return response, nil
}

func (s *ProfileService) loadSegmentSnapshot(ctx context.Context, request domain.SegmentQueryRequest, limit int) ([]domain.SegmentResultItem, int, error) {
	tagConditions, profileConditions := splitSegmentConditions(request.Conditions)

	switch {
	case len(tagConditions) == 0:
		return s.repo.ExecuteSegmentSnapshot(ctx, domain.SegmentQueryRequest{
			Conditions: profileConditions,
			MatchType:  request.MatchType,
			SortBy:     request.SortBy,
			SortOrder:  request.SortOrder,
		}, limit)
	case len(profileConditions) == 0:
		candidateIDs, _, err := s.tagClient.QueryUserIDs(ctx, tagConditions, request.MatchType, segmentCandidateFetchLimit)
		if err != nil {
			return nil, 0, err
		}
		return s.repo.ExecuteSegmentSnapshotWithUserIDs(ctx, domain.SegmentQueryRequest{
			SortBy:    request.SortBy,
			SortOrder: request.SortOrder,
		}, candidateIDs, limit)
	case !strings.EqualFold(strings.TrimSpace(request.MatchType), "any"):
		candidateIDs, _, err := s.tagClient.QueryUserIDs(ctx, tagConditions, "all", segmentCandidateFetchLimit)
		if err != nil {
			return nil, 0, err
		}
		return s.repo.ExecuteSegmentSnapshotWithUserIDs(ctx, domain.SegmentQueryRequest{
			Conditions: profileConditions,
			MatchType:  "all",
			SortBy:     request.SortBy,
			SortOrder:  request.SortOrder,
		}, candidateIDs, limit)
	default:
		tagIDs, _, err := s.tagClient.QueryUserIDs(ctx, tagConditions, "any", segmentCandidateFetchLimit)
		if err != nil {
			return nil, 0, err
		}
		profileIDs, _, err := s.repo.ListSegmentUserIDs(ctx, domain.SegmentQueryRequest{
			Conditions: profileConditions,
			MatchType:  "any",
			SortBy:     request.SortBy,
			SortOrder:  request.SortOrder,
		}, segmentCandidateFetchLimit)
		if err != nil {
			return nil, 0, err
		}
		return s.repo.ExecuteSegmentSnapshotWithUserIDs(ctx, domain.SegmentQueryRequest{
			SortBy:    request.SortBy,
			SortOrder: request.SortOrder,
		}, mergeUniqueUserIDs(tagIDs, profileIDs), limit)
	}
}

func buildSegmentCSV(detail *domain.SegmentTaskDetail) ([]byte, error) {
	fields := detail.Fields
	if len(fields) == 0 {
		fields = []string{
			"msg_count_7d",
			"msg_count_30d",
			"message_days_30d",
			"message_activity_level",
			"last_message_gap_days",
			"night_message_ratio_high",
			"dominant_time_slot",
			"journey_stage",
			"risk_level",
			"last_message_at",
			"updated_at",
			"top_biz_themes",
			"intents",
		}
	}

	buffer := &bytes.Buffer{}
	writer := csv.NewWriter(buffer)
	header := append([]string{"user_id", "phone_masked"}, fields...)
	if err := writer.Write(header); err != nil {
		return nil, err
	}

	for _, item := range detail.Items {
		row := []string{fmt.Sprintf("%d", item.UserID), item.PhoneMasked}
		for _, field := range fields {
			row = append(row, formatSegmentCSVField(item.Profile, field))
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

func buildProfileRebuildCSV(items []domain.ProfileRebuildTaskItem) ([]byte, error) {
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

func formatSegmentCSVField(profile *domain.Profile, field string) string {
	if profile == nil {
		return ""
	}

	switch field {
	case "msg_count_7d":
		return fmt.Sprintf("%d", profile.MsgCount7D)
	case "msg_count_30d":
		return fmt.Sprintf("%d", profile.MsgCount30D)
	case "message_days_30d":
		return fmt.Sprintf("%d", profile.MessageDays30D)
	case "message_activity_level":
		return profile.MessageActivityLevel
	case "last_message_gap_days":
		return fmt.Sprintf("%d", profile.LastMessageGapDays)
	case "night_message_ratio_high":
		return strconv.FormatBool(profile.NightMessageRatioHigh)
	case "dominant_time_slot":
		return profile.DominantTimeSlot
	case "journey_stage":
		return profile.JourneyStage
	case "risk_level":
		return profile.RiskLevel
	case "last_message_at":
		return profile.LastMessageAt.Format(time.RFC3339)
	case "updated_at":
		return profile.UpdatedAt.Format(time.RFC3339)
	case "top_biz_themes":
		return strings.Join(profile.TopBizThemes, "|")
	case "intents":
		return strings.Join(profile.Intents, "|")
	case "phone_masked":
		return profile.PhoneMasked
	default:
		return ""
	}
}
