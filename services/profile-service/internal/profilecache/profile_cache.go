package profilecache

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/go-redis/redis/v8"

	"user_persona/services/profile-service/internal/domain"
)

type Cache struct {
	client *redis.Client
}

func New(client *redis.Client) *Cache {
	return &Cache{client: client}
}

func (c *Cache) GetProfile(ctx context.Context, userID int64) (*domain.Profile, error) {
	value, err := c.client.Get(ctx, c.profileKey(userID)).Result()
	if err == redis.Nil {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	var profile domain.Profile
	if err := json.Unmarshal([]byte(value), &profile); err != nil {
		return nil, err
	}

	return &profile, nil
}

func (c *Cache) SetProfile(ctx context.Context, profile *domain.Profile) error {
	payload, err := json.Marshal(profile)
	if err != nil {
		return err
	}

	return c.client.Set(ctx, c.profileKey(profile.UserID), payload, time.Hour).Err()
}

func (c *Cache) DeleteProfile(ctx context.Context, userID int64) error {
	return c.client.Del(ctx, c.profileKey(userID)).Err()
}

func (c *Cache) GetTags(ctx context.Context, userID int64) ([]domain.UserTag, error) {
	value, err := c.client.Get(ctx, c.tagsKey(userID)).Result()
	if err == redis.Nil {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	var tags []domain.UserTag
	if err := json.Unmarshal([]byte(value), &tags); err != nil {
		return nil, err
	}

	return tags, nil
}

func (c *Cache) SetTags(ctx context.Context, userID int64, tags []domain.UserTag) error {
	payload, err := json.Marshal(tags)
	if err != nil {
		return err
	}

	return c.client.Set(ctx, c.tagsKey(userID), payload, time.Hour).Err()
}

func (c *Cache) DeleteTags(ctx context.Context, userID int64) error {
	return c.client.Del(ctx, c.tagsKey(userID)).Err()
}

func (c *Cache) profileKey(userID int64) string {
	return fmt.Sprintf("profile:current:%d", userID)
}

func (c *Cache) tagsKey(userID int64) string {
	return fmt.Sprintf("user:tags:%d", userID)
}
