package tagclient

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"user_persona/services/profile-service/internal/domain"
)

type Client struct {
	baseURL    string
	httpClient *http.Client
}

type listTagsResponse struct {
	Items []domain.UserTag `json:"items"`
}

type queryUsersRequest struct {
	Conditions []queryUserCondition `json:"conditions"`
	MatchType  string               `json:"match_type,omitempty"`
	Limit      int                  `json:"limit,omitempty"`
}

type queryUserCondition struct {
	TagCode string   `json:"tag_code"`
	Op      string   `json:"op"`
	Value   string   `json:"value,omitempty"`
	Values  []string `json:"values,omitempty"`
}

type queryUsersResponse struct {
	Total   int     `json:"total"`
	UserIDs []int64 `json:"user_ids"`
}

type recentActiveUsersResponse struct {
	Limit   int     `json:"limit"`
	UserIDs []int64 `json:"user_ids"`
}

func NewClient(baseURL string) *Client {
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		httpClient: &http.Client{
			Timeout: 5 * time.Second,
		},
	}
}

func (c *Client) GetTagsByUserID(ctx context.Context, userID int64) ([]domain.UserTag, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/tags/users/"+strconv.FormatInt(userID, 10), nil)
	if err != nil {
		return nil, err
	}

	response, err := c.httpClient.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("tag-service returned status %d", response.StatusCode)
	}

	var payload listTagsResponse
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		return nil, err
	}

	return payload.Items, nil
}

func (c *Client) GetTagState(ctx context.Context, userID int64) (*domain.TagState, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/tag-state/users/"+strconv.FormatInt(userID, 10), nil)
	if err != nil {
		return nil, err
	}

	response, err := c.httpClient.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()

	if response.StatusCode == http.StatusNotFound {
		return nil, nil
	}
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("tag-service returned status %d", response.StatusCode)
	}

	var state domain.TagState
	if err := json.NewDecoder(response.Body).Decode(&state); err != nil {
		return nil, err
	}

	return &state, nil
}

func (c *Client) QueryUserIDs(ctx context.Context, conditions []domain.SegmentCondition, matchType string, limit int) ([]int64, int, error) {
	items := make([]queryUserCondition, 0, len(conditions))
	for _, condition := range conditions {
		items = append(items, queryUserCondition{
			TagCode: condition.TagCode,
			Op:      condition.Op,
			Value:   condition.Value,
			Values:  append([]string{}, condition.Values...),
		})
	}

	payload, err := json.Marshal(queryUsersRequest{
		Conditions: items,
		MatchType:  matchType,
		Limit:      limit,
	})
	if err != nil {
		return nil, 0, err
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/tag-segments/users/query", bytes.NewReader(payload))
	if err != nil {
		return nil, 0, err
	}
	request.Header.Set("Content-Type", "application/json")

	response, err := c.httpClient.Do(request)
	if err != nil {
		return nil, 0, err
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return nil, 0, fmt.Errorf("tag-service returned status %d", response.StatusCode)
	}

	var result queryUsersResponse
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		return nil, 0, err
	}

	return result.UserIDs, result.Total, nil
}

func (c *Client) ListRecentActiveUserIDs(ctx context.Context, limit int) ([]int64, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/tag-state/users/recent?limit="+strconv.Itoa(limit), nil)
	if err != nil {
		return nil, err
	}

	response, err := c.httpClient.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("tag-service returned status %d", response.StatusCode)
	}

	var result recentActiveUsersResponse
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		return nil, err
	}

	return result.UserIDs, nil
}
