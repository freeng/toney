package service

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"user_persona/internal/contracts/events"
	"user_persona/services/tag-service/internal/domain"
)

var allowedDynamicTimeSlots = map[string]struct{}{
	"morning":   {},
	"afternoon": {},
	"evening":   {},
	"night":     {},
}

func (s *TagService) ListTagRules(ctx context.Context, request domain.TagRuleListRequest) ([]domain.TagRule, error) {
	request.TagCode = strings.TrimSpace(request.TagCode)
	rawStatus := request.Status
	request.Status = normalizeTagRuleStatus(request.Status)
	if strings.TrimSpace(rawStatus) != "" && request.Status == "" {
		return nil, errors.New("unsupported status")
	}
	return s.repo.ListTagRules(ctx, request)
}

func (s *TagService) GetTagRule(ctx context.Context, id int64) (*domain.TagRule, error) {
	if id <= 0 {
		return nil, errors.New("invalid rule id")
	}
	return s.repo.GetTagRule(ctx, id)
}

func (s *TagService) CreateTagRule(ctx context.Context, request domain.TagRuleUpsertRequest, actor string) (*domain.TagRule, error) {
	rule, err := s.buildTagRule(ctx, request, nil)
	if err != nil {
		return nil, err
	}

	created, err := s.repo.CreateTagRule(ctx, rule, normalizeRuleActor(actor))
	if err != nil {
		return nil, err
	}
	s.invalidateTagRuleCache()
	return created, nil
}

func (s *TagService) UpdateTagRule(ctx context.Context, id int64, request domain.TagRuleUpsertRequest, actor string) (*domain.TagRule, error) {
	if id <= 0 {
		return nil, errors.New("invalid rule id")
	}

	current, err := s.repo.GetTagRule(ctx, id)
	if err != nil {
		return nil, err
	}
	if current == nil {
		return nil, nil
	}

	rule, err := s.buildTagRule(ctx, request, current)
	if err != nil {
		return nil, err
	}

	updated, err := s.repo.UpdateTagRule(ctx, id, rule, normalizeRuleActor(actor))
	if err != nil {
		return nil, err
	}
	s.invalidateTagRuleCache()
	return updated, nil
}

func (s *TagService) SubmitTagRule(ctx context.Context, id int64, actor string) (*domain.TagRule, error) {
	if id <= 0 {
		return nil, errors.New("invalid rule id")
	}
	rule, err := s.repo.SubmitTagRule(ctx, id, normalizeRuleActor(actor))
	if err != nil {
		return nil, err
	}
	s.invalidateTagRuleCache()
	return rule, nil
}

func (s *TagService) ApproveTagRule(ctx context.Context, id int64, actor string, request domain.TagRuleReviewRequest) (*domain.TagRule, error) {
	if id <= 0 {
		return nil, errors.New("invalid rule id")
	}
	rule, err := s.repo.ApproveTagRule(ctx, id, normalizeRuleActor(actor), strings.TrimSpace(request.Comment))
	if err != nil {
		return nil, err
	}
	s.invalidateTagRuleCache()
	return rule, nil
}

func (s *TagService) RejectTagRule(ctx context.Context, id int64, actor string, request domain.TagRuleReviewRequest) (*domain.TagRule, error) {
	if id <= 0 {
		return nil, errors.New("invalid rule id")
	}
	rule, err := s.repo.RejectTagRule(ctx, id, normalizeRuleActor(actor), strings.TrimSpace(request.Comment))
	if err != nil {
		return nil, err
	}
	s.invalidateTagRuleCache()
	return rule, nil
}

func (s *TagService) ArchiveTagRule(ctx context.Context, id int64, actor string, request domain.TagRuleReviewRequest) (*domain.TagRule, error) {
	if id <= 0 {
		return nil, errors.New("invalid rule id")
	}
	rule, err := s.repo.ArchiveTagRule(ctx, id, normalizeRuleActor(actor), strings.TrimSpace(request.Comment))
	if err != nil {
		return nil, err
	}
	s.invalidateTagRuleCache()
	return rule, nil
}

func (s *TagService) RestoreTagRule(ctx context.Context, id int64, actor string, request domain.TagRuleRestoreRequest) (*domain.TagRule, error) {
	if id <= 0 {
		return nil, errors.New("invalid rule id")
	}
	rule, err := s.repo.RestoreTagRule(ctx, id, normalizeRuleActor(actor), strings.TrimSpace(request.Comment))
	if err != nil {
		return nil, err
	}
	s.invalidateTagRuleCache()
	return rule, nil
}

func (s *TagService) RollbackTagRuleVersion(ctx context.Context, id int64, version int, actor string, request domain.TagRuleRollbackRequest) (*domain.TagRule, error) {
	if id <= 0 {
		return nil, errors.New("invalid rule id")
	}
	if version <= 0 {
		return nil, errors.New("invalid rule version")
	}
	rule, err := s.repo.RollbackTagRuleVersion(ctx, id, version, normalizeRuleActor(actor), strings.TrimSpace(request.Comment))
	if err != nil {
		return nil, err
	}
	s.invalidateTagRuleCache()
	return rule, nil
}

func (s *TagService) PreviewAdhocTagRule(ctx context.Context, request domain.TagRulePreviewRequest) (*domain.TagRulePreviewResponse, error) {
	if request.Rule == nil {
		return nil, errors.New("rule is required")
	}
	event, err := normalizePreviewEvent(request)
	if err != nil {
		return nil, err
	}
	rule, err := s.buildTagRule(ctx, *request.Rule, nil)
	if err != nil {
		return nil, err
	}
	return s.previewWithRule(event, rule, 0, 0, "preview_only", request.IncludeBuiltIn), nil
}

func (s *TagService) PreviewStoredTagRule(ctx context.Context, id int64, request domain.TagRulePreviewRequest) (*domain.TagRulePreviewResponse, error) {
	if id <= 0 {
		return nil, errors.New("invalid rule id")
	}
	event, err := normalizePreviewEvent(request)
	if err != nil {
		return nil, err
	}

	versionNo := request.Version
	status := ""
	if versionNo > 0 {
		version, err := s.repo.GetTagRuleVersion(ctx, id, versionNo)
		if err != nil {
			return nil, err
		}
		if version == nil {
			return nil, nil
		}
		return s.previewWithRule(event, tagRuleFromPreviewVersion(*version), id, versionNo, version.Status, request.IncludeBuiltIn), nil
	}

	rule, err := s.repo.GetTagRule(ctx, id)
	if err != nil {
		return nil, err
	}
	if rule == nil {
		return nil, nil
	}
	versionNo = rule.CurrentVersion
	status = rule.Status
	return s.previewWithRule(event, *rule, id, versionNo, status, request.IncludeBuiltIn), nil
}

func (s *TagService) ListTagRuleVersions(ctx context.Context, id int64) ([]domain.TagRuleVersion, error) {
	if id <= 0 {
		return nil, errors.New("invalid rule id")
	}
	return s.repo.ListTagRuleVersions(ctx, id)
}

func (s *TagService) ListTagRuleAuditLogs(ctx context.Context, request domain.TagRuleAuditListRequest) (*domain.TagRuleAuditListResponse, error) {
	if request.RuleID < 0 {
		return nil, errors.New("rule_id must be >= 0")
	}
	request.Actor = strings.TrimSpace(request.Actor)
	rawAction := request.Action
	request.Action = normalizeRuleAction(request.Action)
	if strings.TrimSpace(rawAction) != "" && request.Action == "" {
		return nil, errors.New("unsupported action")
	}
	page, size, err := normalizeTagRuleAuditPage(request.Page, request.Size)
	if err != nil {
		return nil, err
	}
	request.Page = page
	request.Size = size
	if request.CreatedFrom != nil && request.CreatedTo != nil && request.CreatedFrom.After(*request.CreatedTo) {
		return nil, errors.New("created_from must be <= created_to")
	}
	return s.repo.ListTagRuleAuditLogs(ctx, request)
}

func (s *TagService) ReplayAdhocTagRule(ctx context.Context, request domain.TagRuleReplayRequest) (*domain.TagRuleReplayResponse, error) {
	if request.Rule == nil {
		return nil, errors.New("rule is required")
	}
	normalized, err := normalizeReplayRequest(request)
	if err != nil {
		return nil, err
	}
	rule, err := s.buildTagRule(ctx, *request.Rule, nil)
	if err != nil {
		return nil, err
	}
	return s.replayWithRule(ctx, rule, 0, 0, "preview_only", normalized)
}

func (s *TagService) ReplayStoredTagRule(ctx context.Context, id int64, request domain.TagRuleReplayRequest) (*domain.TagRuleReplayResponse, error) {
	if id <= 0 {
		return nil, errors.New("invalid rule id")
	}
	normalized, err := normalizeReplayRequest(request)
	if err != nil {
		return nil, err
	}

	if normalized.Version > 0 {
		version, err := s.repo.GetTagRuleVersion(ctx, id, normalized.Version)
		if err != nil {
			return nil, err
		}
		if version == nil {
			return nil, nil
		}
		return s.replayWithRule(ctx, tagRuleFromPreviewVersion(*version), id, normalized.Version, version.Status, normalized)
	}

	rule, err := s.repo.GetTagRule(ctx, id)
	if err != nil {
		return nil, err
	}
	if rule == nil {
		return nil, nil
	}
	return s.replayWithRule(ctx, *rule, id, rule.CurrentVersion, rule.Status, normalized)
}

func (s *TagService) DetectAdhocTagRuleConflicts(ctx context.Context, request domain.TagRuleConflictRequest) (*domain.TagRuleConflictResponse, error) {
	if request.Rule == nil {
		return nil, errors.New("rule is required")
	}
	rule, err := s.buildTagRule(ctx, *request.Rule, nil)
	if err != nil {
		return nil, err
	}
	items, err := s.detectRuleConflicts(ctx, 0, rule, request.IncludeArchived)
	if err != nil {
		return nil, err
	}
	return &domain.TagRuleConflictResponse{
		Status: "preview_only",
		Total:  len(items),
		Items:  items,
	}, nil
}

func (s *TagService) DetectStoredTagRuleConflicts(ctx context.Context, id int64, request domain.TagRuleConflictRequest) (*domain.TagRuleConflictResponse, error) {
	if id <= 0 {
		return nil, errors.New("invalid rule id")
	}

	if request.Version > 0 {
		version, err := s.repo.GetTagRuleVersion(ctx, id, request.Version)
		if err != nil {
			return nil, err
		}
		if version == nil {
			return nil, nil
		}
		rule := tagRuleFromPreviewVersion(*version)
		items, err := s.detectRuleConflicts(ctx, id, rule, request.IncludeArchived)
		if err != nil {
			return nil, err
		}
		return &domain.TagRuleConflictResponse{
			RuleID:  id,
			Version: request.Version,
			Status:  version.Status,
			Total:   len(items),
			Items:   items,
		}, nil
	}

	rule, err := s.repo.GetTagRule(ctx, id)
	if err != nil {
		return nil, err
	}
	if rule == nil {
		return nil, nil
	}
	items, err := s.detectRuleConflicts(ctx, id, *rule, request.IncludeArchived)
	if err != nil {
		return nil, err
	}
	return &domain.TagRuleConflictResponse{
		RuleID:  id,
		Version: rule.CurrentVersion,
		Status:  rule.Status,
		Total:   len(items),
		Items:   items,
	}, nil
}

func (s *TagService) evaluateMessage(ctx context.Context, event events.SmsMessageCreated) (domain.RuleResult, error) {
	builtIn := s.engine.Evaluate(event)

	activeRules, err := s.getActiveTagRules(ctx)
	if err != nil {
		return domain.RuleResult{}, err
	}
	if len(activeRules) == 0 {
		return builtIn, nil
	}

	dynamic := s.engine.EvaluateDynamic(event, activeRules)
	return mergeRuleResults(builtIn, dynamic), nil
}

func (s *TagService) getActiveTagRules(ctx context.Context) ([]domain.TagRule, error) {
	s.tagRuleCacheMu.RLock()
	cacheAt := s.tagRuleCacheAt
	cachedRules := copyTagRules(s.tagRuleCache)
	cacheTTL := s.tagRuleCacheTTL
	s.tagRuleCacheMu.RUnlock()

	if cacheTTL <= 0 {
		cacheTTL = defaultTagRuleCacheTTL
	}
	if !cacheAt.IsZero() && time.Since(cacheAt) <= cacheTTL {
		return cachedRules, nil
	}

	rules, err := s.repo.ListActiveTagRules(ctx)
	if err != nil {
		if !cacheAt.IsZero() {
			return cachedRules, nil
		}
		return nil, err
	}

	s.tagRuleCacheMu.Lock()
	s.tagRuleCache = copyTagRules(rules)
	s.tagRuleCacheAt = time.Now()
	s.tagRuleCacheMu.Unlock()
	return rules, nil
}

func (s *TagService) invalidateTagRuleCache() {
	s.tagRuleCacheMu.Lock()
	s.tagRuleCache = nil
	s.tagRuleCacheAt = time.Time{}
	s.tagRuleCacheMu.Unlock()
}

func (s *TagService) buildTagRule(ctx context.Context, request domain.TagRuleUpsertRequest, current *domain.TagRule) (domain.TagRule, error) {
	rule := domain.TagRule{}
	if current != nil {
		rule = *current
		rule.Keywords = slices.Clone(current.Keywords)
		rule.ExcludeKeywords = slices.Clone(current.ExcludeKeywords)
		rule.RegexPatterns = slices.Clone(current.RegexPatterns)
		rule.Platforms = slices.Clone(current.Platforms)
		rule.TimeSlots = slices.Clone(current.TimeSlots)
	}

	if name := strings.TrimSpace(request.Name); name != "" {
		rule.Name = name
	}
	if description := strings.TrimSpace(request.Description); description != "" || current == nil {
		rule.Description = description
	}

	if request.Enabled != nil {
		rule.Enabled = *request.Enabled
	} else if current == nil {
		rule.Enabled = true
	}

	if request.Priority != 0 {
		rule.Priority = request.Priority
	} else if rule.Priority == 0 {
		rule.Priority = 100
	}

	if matchMode := strings.ToLower(strings.TrimSpace(request.MatchMode)); matchMode != "" {
		rule.MatchMode = matchMode
	} else if rule.MatchMode == "" {
		rule.MatchMode = "any"
	}

	if len(request.Keywords) > 0 {
		rule.Keywords = normalizeStringSlice(request.Keywords)
	}
	if len(request.ExcludeKeywords) > 0 {
		rule.ExcludeKeywords = normalizeStringSlice(request.ExcludeKeywords)
	}
	if len(request.RegexPatterns) > 0 {
		rule.RegexPatterns = normalizeStringSlice(request.RegexPatterns)
	}
	if len(request.Platforms) > 0 {
		rule.Platforms = normalizeStringSlice(request.Platforms)
	}
	if len(request.TimeSlots) > 0 {
		rule.TimeSlots = normalizeTimeSlots(request.TimeSlots)
	}

	if request.RequiresCode != nil {
		rule.RequiresCode = *request.RequiresCode
	} else if current == nil {
		rule.RequiresCode = false
	}
	if request.MarkAsAuth != nil {
		rule.MarkAsAuth = *request.MarkAsAuth
	} else if current == nil {
		rule.MarkAsAuth = false
	}

	if tagCode := strings.TrimSpace(request.TagCode); tagCode != "" {
		rule.TagCode = tagCode
	}
	if tagValue := strings.TrimSpace(request.TagValue); tagValue != "" {
		rule.TagValue = tagValue
	}

	if request.Score != 0 {
		rule.Score = request.Score
	} else if rule.Score == 0 {
		rule.Score = 0.9
	}
	if request.Confidence != 0 {
		rule.Confidence = request.Confidence
	} else if rule.Confidence == 0 {
		rule.Confidence = 0.8
	}

	if source := strings.TrimSpace(request.Source); source != "" {
		rule.Source = source
	} else if rule.Source == "" {
		rule.Source = "rule_center"
	}

	if request.IsPrimary != nil {
		rule.IsPrimary = *request.IsPrimary
	} else if current == nil {
		rule.IsPrimary = false
	}

	if request.TTLHours != 0 {
		rule.TTLHours = request.TTLHours
	} else if rule.TTLHours == 0 {
		rule.TTLHours = 24 * 30
	}

	if err := validateTagRule(rule); err != nil {
		return domain.TagRule{}, err
	}

	exists, err := s.repo.TagDefinitionExists(ctx, rule.TagCode)
	if err != nil {
		return domain.TagRule{}, err
	}
	if !exists {
		return domain.TagRule{}, fmt.Errorf("tag_code %q is not defined", rule.TagCode)
	}

	return rule, nil
}

func validateTagRule(rule domain.TagRule) error {
	if strings.TrimSpace(rule.Name) == "" {
		return errors.New("name is required")
	}
	if strings.TrimSpace(rule.TagCode) == "" {
		return errors.New("tag_code is required")
	}
	if strings.TrimSpace(rule.TagValue) == "" {
		return errors.New("tag_value is required")
	}
	switch rule.MatchMode {
	case "any", "all":
	default:
		return errors.New("match_mode must be any or all")
	}
	if rule.Priority < 0 || rule.Priority > 10000 {
		return errors.New("priority must be between 0 and 10000")
	}
	if rule.Score < 0 || rule.Score > 1 {
		return errors.New("score must be between 0 and 1")
	}
	if rule.Confidence < 0 || rule.Confidence > 1 {
		return errors.New("confidence must be between 0 and 1")
	}
	if rule.TTLHours < 0 || rule.TTLHours > 24*365 {
		return errors.New("ttl_hours must be between 0 and 8760")
	}
	if len(rule.Keywords) == 0 && len(rule.RegexPatterns) == 0 && len(rule.Platforms) == 0 && len(rule.TimeSlots) == 0 && !rule.RequiresCode {
		return errors.New("at least one matcher is required")
	}

	for _, slot := range rule.TimeSlots {
		if _, ok := allowedDynamicTimeSlots[slot]; !ok {
			return fmt.Errorf("unsupported time_slot %q", slot)
		}
	}
	for _, pattern := range rule.RegexPatterns {
		if _, err := regexp.Compile(pattern); err != nil {
			return fmt.Errorf("invalid regex pattern %q", pattern)
		}
	}
	return nil
}

func normalizeTagRuleStatus(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "":
		return ""
	case "draft":
		return "draft"
	case "pending_review":
		return "pending_review"
	case "approved":
		return "approved"
	case "rejected":
		return "rejected"
	case "archived":
		return "archived"
	default:
		return ""
	}
}

func normalizeRuleAction(action string) string {
	switch strings.ToLower(strings.TrimSpace(action)) {
	case "":
		return ""
	case "create":
		return "create"
	case "update":
		return "update"
	case "submit":
		return "submit"
	case "approve", "approved":
		return "approve"
	case "reject", "rejected":
		return "reject"
	case "archive", "archived":
		return "archive"
	default:
		return ""
	}
}

func normalizeTagRuleAuditPage(page, size int) (int, int, error) {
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

func normalizeRuleActor(actor string) string {
	actor = strings.TrimSpace(actor)
	if actor == "" {
		return "anonymous"
	}
	return actor
}

func normalizePreviewEvent(request domain.TagRulePreviewRequest) (events.SmsMessageCreated, error) {
	content := strings.TrimSpace(request.Content)
	if content == "" {
		return events.SmsMessageCreated{}, errors.New("content is required")
	}
	if request.SentAt.IsZero() {
		return events.SmsMessageCreated{}, errors.New("sent_at is required")
	}
	phone := strings.TrimSpace(request.Phone)
	if phone == "" {
		phone = "13800000000"
	}
	return events.SmsMessageCreated{
		MessageID: 0,
		UserID:    0,
		Phone:     phone,
		Content:   content,
		SentAt:    request.SentAt,
		CreatedAt: time.Now(),
	}, nil
}

func normalizeReplayRequest(request domain.TagRuleReplayRequest) (domain.TagRuleReplayRequest, error) {
	if request.StartAt != nil && request.EndAt != nil && request.StartAt.After(*request.EndAt) {
		return domain.TagRuleReplayRequest{}, errors.New("start_at must be <= end_at")
	}
	if request.Limit <= 0 {
		request.Limit = 200
	}
	if request.Limit > 5000 {
		return domain.TagRuleReplayRequest{}, errors.New("limit must be <= 5000")
	}
	if request.SampleSize <= 0 {
		request.SampleSize = 20
	}
	if request.SampleSize > 100 {
		return domain.TagRuleReplayRequest{}, errors.New("sample_size must be <= 100")
	}
	return request, nil
}

func (s *TagService) detectRuleConflicts(ctx context.Context, selfRuleID int64, target domain.TagRule, includeArchived bool) ([]domain.TagRuleConflictItem, error) {
	candidates, err := s.repo.ListTagRules(ctx, domain.TagRuleListRequest{})
	if err != nil {
		return nil, err
	}

	items := make([]domain.TagRuleConflictItem, 0)
	for _, candidate := range candidates {
		if candidate.ID == selfRuleID {
			continue
		}
		if !includeArchived && candidate.Status == "archived" {
			continue
		}
		conflict, ok := compareRuleConflict(target, candidate)
		if !ok {
			continue
		}
		items = append(items, conflict)
	}

	sort.Slice(items, func(i, j int) bool {
		if items[i].OverlapScore == items[j].OverlapScore {
			return items[i].RuleID < items[j].RuleID
		}
		return items[i].OverlapScore > items[j].OverlapScore
	})
	return items, nil
}

func (s *TagService) previewWithRule(event events.SmsMessageCreated, rule domain.TagRule, ruleID int64, version int, status string, includeBuiltIn bool) *domain.TagRulePreviewResponse {
	dynamic := s.engine.EvaluateDynamic(event, []domain.TagRule{rule})
	response := &domain.TagRulePreviewResponse{
		RuleID:         ruleID,
		Version:        version,
		Status:         status,
		Matched:        len(dynamic.Tags) > 0,
		IncludeBuiltIn: includeBuiltIn,
		Preview:        toPreviewResult(dynamic),
	}
	if includeBuiltIn {
		builtin := s.engine.Evaluate(event)
		combined := mergeRuleResults(builtin, dynamic)
		builtinPreview := toPreviewResult(builtin)
		combinedPreview := toPreviewResult(combined)
		response.BuiltinPreview = &builtinPreview
		response.CombinedPreview = &combinedPreview
	}
	return response
}

func (s *TagService) replayWithRule(ctx context.Context, rule domain.TagRule, ruleID int64, version int, status string, request domain.TagRuleReplayRequest) (*domain.TagRuleReplayResponse, error) {
	eventsToReplay, err := s.repo.ListMessageEventsForRuleReplay(ctx, request.StartAt, request.EndAt, request.Limit)
	if err != nil {
		return nil, err
	}

	response := &domain.TagRuleReplayResponse{
		RuleID:          ruleID,
		Version:         version,
		Status:          status,
		IncludeBuiltIn:  request.IncludeBuiltIn,
		PlatformSummary: make(map[string]int),
		TimeSlotSummary: make(map[string]int),
		Samples:         make([]domain.TagRuleReplaySample, 0),
	}
	matchedUsers := make(map[int64]struct{})

	for _, event := range eventsToReplay {
		response.Scanned++
		dynamic := s.engine.EvaluateDynamic(event, []domain.TagRule{rule})
		builtin := domain.RuleResult{}
		combined := dynamic
		if request.IncludeBuiltIn {
			builtin = s.engine.Evaluate(event)
			combined = mergeRuleResults(builtin, dynamic)
			if len(builtin.Tags) > 0 {
				response.BuiltinMatched++
			}
			if len(combined.Tags) > 0 {
				response.CombinedMatched++
			}
		}
		if len(dynamic.Tags) == 0 {
			continue
		}

		response.Matched++
		matchedUsers[event.UserID] = struct{}{}
		response.PlatformSummary[dynamic.Platform]++
		response.TimeSlotSummary[dynamic.TimeSlot]++

		if len(response.Samples) < request.SampleSize {
			sample := domain.TagRuleReplaySample{
				MessageID:   event.MessageID,
				UserID:      event.UserID,
				PhoneMasked: maskPhone(event.Phone),
				SentAt:      event.SentAt,
				Platform:    dynamic.Platform,
				TimeSlot:    dynamic.TimeSlot,
				Excerpt:     buildReplayExcerpt(event.Content),
				Tags:        append([]domain.UserTag{}, dynamic.Tags...),
			}
			if request.IncludeBuiltIn {
				sample.BuiltinTags = append([]domain.UserTag{}, builtin.Tags...)
				sample.CombinedTags = append([]domain.UserTag{}, combined.Tags...)
			}
			response.Samples = append(response.Samples, sample)
		}
	}

	response.MatchedUsers = len(matchedUsers)
	if response.Scanned > 0 {
		response.MatchRate = float64(response.Matched) / float64(response.Scanned)
	}
	if len(response.PlatformSummary) == 0 {
		response.PlatformSummary = nil
	}
	if len(response.TimeSlotSummary) == 0 {
		response.TimeSlotSummary = nil
	}
	return response, nil
}

func toPreviewResult(result domain.RuleResult) domain.TagRulePreviewResult {
	return domain.TagRulePreviewResult{
		Platform:  result.Platform,
		TimeSlot:  result.TimeSlot,
		IsAuth:    result.IsAuth,
		Tags:      append([]domain.UserTag{}, result.Tags...),
		Evidences: append([]domain.TagEvidence{}, result.Evidences...),
	}
}

func maskPhone(phone string) string {
	phone = strings.TrimSpace(phone)
	if len(phone) < 7 {
		return phone
	}
	return phone[:3] + "****" + phone[len(phone)-4:]
}

func buildReplayExcerpt(content string) string {
	excerpt := []rune(strings.TrimSpace(content))
	if len(excerpt) > 80 {
		excerpt = excerpt[:80]
	}
	trimmed := string(excerpt)
	return regexp.MustCompile(`\d{4,8}`).ReplaceAllString(trimmed, "****")
}

func compareRuleConflict(target, candidate domain.TagRule) (domain.TagRuleConflictItem, bool) {
	reasons := make([]string, 0)
	score := 0.0

	sameTagCode := strings.EqualFold(target.TagCode, candidate.TagCode)
	sameTagValue := strings.EqualFold(target.TagValue, candidate.TagValue)
	if sameTagCode {
		score += 0.35
		reasons = append(reasons, "same tag_code")
	}
	if sameTagCode && sameTagValue {
		score += 0.2
		reasons = append(reasons, "same tag_value")
	}

	sharedKeywords := intersectLooseStrings(target.Keywords, candidate.Keywords)
	if len(sharedKeywords) > 0 {
		score += 0.2
		reasons = append(reasons, "shared keywords")
	}

	sharedRegex := intersectExactStrings(target.RegexPatterns, candidate.RegexPatterns)
	if len(sharedRegex) > 0 {
		score += 0.15
		reasons = append(reasons, "shared regex patterns")
	}

	sharedPlatforms, platformCompatible := compatibleScope(target.Platforms, candidate.Platforms)
	if platformCompatible {
		score += 0.05
		if len(sharedPlatforms) > 0 {
			reasons = append(reasons, "shared platforms")
		} else {
			reasons = append(reasons, "platform scope overlaps")
		}
	}

	sharedTimeSlots, timeSlotCompatible := compatibleScope(target.TimeSlots, candidate.TimeSlots)
	if timeSlotCompatible {
		score += 0.05
		if len(sharedTimeSlots) > 0 {
			reasons = append(reasons, "shared time slots")
		} else {
			reasons = append(reasons, "time slot scope overlaps")
		}
	}

	if target.RequiresCode == candidate.RequiresCode {
		score += 0.05
		reasons = append(reasons, "same code requirement")
	}

	if len(target.Keywords) == 0 || len(candidate.Keywords) == 0 {
		score += 0.05
		reasons = append(reasons, "one rule is broad keyword-wise")
	}

	if score < 0.5 || !(sameTagCode || len(sharedKeywords) > 0 || len(sharedRegex) > 0) {
		return domain.TagRuleConflictItem{}, false
	}

	severity := "low"
	switch {
	case score >= 0.8:
		severity = "high"
	case score >= 0.65:
		severity = "medium"
	}

	return domain.TagRuleConflictItem{
		RuleID:              candidate.ID,
		Name:                candidate.Name,
		Status:              candidate.Status,
		TagCode:             candidate.TagCode,
		TagValue:            candidate.TagValue,
		Severity:            severity,
		OverlapScore:        score,
		Reasons:             uniqueStrings(reasons),
		SharedKeywords:      sharedKeywords,
		SharedRegexPatterns: sharedRegex,
		SharedPlatforms:     sharedPlatforms,
		SharedTimeSlots:     sharedTimeSlots,
	}, true
}

func intersectLooseStrings(left, right []string) []string {
	items := make([]string, 0)
	seen := make(map[string]struct{})
	for _, l := range left {
		lt := strings.ToLower(strings.TrimSpace(l))
		if lt == "" {
			continue
		}
		for _, r := range right {
			rt := strings.ToLower(strings.TrimSpace(r))
			if rt == "" {
				continue
			}
			if lt == rt || strings.Contains(lt, rt) || strings.Contains(rt, lt) {
				key := lt
				if len(rt) < len(lt) {
					key = rt
				}
				if _, ok := seen[key]; ok {
					continue
				}
				seen[key] = struct{}{}
				items = append(items, key)
			}
		}
	}
	sort.Strings(items)
	return items
}

func intersectExactStrings(left, right []string) []string {
	lookup := make(map[string]struct{}, len(left))
	for _, item := range left {
		trimmed := strings.TrimSpace(item)
		if trimmed == "" {
			continue
		}
		lookup[strings.ToLower(trimmed)] = struct{}{}
	}
	items := make([]string, 0)
	for _, item := range right {
		trimmed := strings.TrimSpace(item)
		if trimmed == "" {
			continue
		}
		key := strings.ToLower(trimmed)
		if _, ok := lookup[key]; ok {
			items = append(items, trimmed)
		}
	}
	sort.Strings(items)
	return uniqueStrings(items)
}

func compatibleScope(left, right []string) ([]string, bool) {
	if len(left) == 0 || len(right) == 0 {
		return nil, true
	}
	shared := intersectExactStrings(left, right)
	return shared, len(shared) > 0
}

func uniqueStrings(items []string) []string {
	if len(items) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(items))
	result := make([]string, 0, len(items))
	for _, item := range items {
		trimmed := strings.TrimSpace(item)
		if trimmed == "" {
			continue
		}
		key := strings.ToLower(trimmed)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, trimmed)
	}
	return result
}

func tagRuleFromPreviewVersion(version domain.TagRuleVersion) domain.TagRule {
	return domain.TagRule{
		Name:            version.Name,
		Description:     version.Description,
		Enabled:         version.Enabled,
		Status:          version.Status,
		Priority:        version.Priority,
		MatchMode:       version.MatchMode,
		Keywords:        append([]string{}, version.Keywords...),
		ExcludeKeywords: append([]string{}, version.ExcludeKeywords...),
		RegexPatterns:   append([]string{}, version.RegexPatterns...),
		Platforms:       append([]string{}, version.Platforms...),
		TimeSlots:       append([]string{}, version.TimeSlots...),
		RequiresCode:    version.RequiresCode,
		MarkAsAuth:      version.MarkAsAuth,
		TagCode:         version.TagCode,
		TagValue:        version.TagValue,
		Score:           version.Score,
		Confidence:      version.Confidence,
		Source:          version.Source,
		IsPrimary:       version.IsPrimary,
		TTLHours:        version.TTLHours,
	}
}

func normalizeStringSlice(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	normalized := make([]string, 0, len(values))
	for _, value := range values {
		trimmed := strings.TrimSpace(value)
		if trimmed == "" {
			continue
		}
		key := strings.ToLower(trimmed)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		normalized = append(normalized, trimmed)
	}
	return normalized
}

func normalizeTimeSlots(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	normalized := make([]string, 0, len(values))
	for _, value := range values {
		trimmed := strings.ToLower(strings.TrimSpace(value))
		if trimmed == "" {
			continue
		}
		if _, ok := seen[trimmed]; ok {
			continue
		}
		seen[trimmed] = struct{}{}
		normalized = append(normalized, trimmed)
	}
	return normalized
}

func mergeRuleResults(results ...domain.RuleResult) domain.RuleResult {
	merged := domain.RuleResult{}
	tagIndex := make(map[string]int)
	evidenceSeen := make(map[string]struct{})

	for _, result := range results {
		if merged.Platform == "" && result.Platform != "" {
			merged.Platform = result.Platform
		}
		if merged.TimeSlot == "" && result.TimeSlot != "" {
			merged.TimeSlot = result.TimeSlot
		}
		merged.IsAuth = merged.IsAuth || result.IsAuth

		for _, tag := range result.Tags {
			key := tag.TagCode + "\x00" + tag.TagValue
			if index, ok := tagIndex[key]; ok {
				if shouldReplaceTag(merged.Tags[index], tag) {
					merged.Tags[index] = tag
				}
				continue
			}
			tagIndex[key] = len(merged.Tags)
			merged.Tags = append(merged.Tags, tag)
		}

		for _, evidence := range result.Evidences {
			key := evidence.TagCode + "\x00" + fmt.Sprintf("%d", evidence.MessageID)
			if _, ok := evidenceSeen[key]; ok {
				continue
			}
			evidenceSeen[key] = struct{}{}
			merged.Evidences = append(merged.Evidences, evidence)
		}
	}

	return merged
}

func shouldReplaceTag(current, candidate domain.UserTag) bool {
	switch {
	case candidate.Confidence > current.Confidence:
		return true
	case candidate.Confidence < current.Confidence:
		return false
	case candidate.Score > current.Score:
		return true
	case candidate.Score < current.Score:
		return false
	case candidate.IsPrimary && !current.IsPrimary:
		return true
	default:
		return false
	}
}

func copyTagRules(rules []domain.TagRule) []domain.TagRule {
	if len(rules) == 0 {
		return nil
	}
	items := make([]domain.TagRule, 0, len(rules))
	for _, rule := range rules {
		item := rule
		item.Keywords = slices.Clone(rule.Keywords)
		item.ExcludeKeywords = slices.Clone(rule.ExcludeKeywords)
		item.RegexPatterns = slices.Clone(rule.RegexPatterns)
		item.Platforms = slices.Clone(rule.Platforms)
		item.TimeSlots = slices.Clone(rule.TimeSlots)
		items = append(items, item)
	}
	return items
}
