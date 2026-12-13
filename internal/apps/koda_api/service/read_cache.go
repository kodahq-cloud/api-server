package service

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/domain"
	"github.com/redis/go-redis/v9"
)

const projectReadCacheTTL = 5 * time.Minute

// ProjectReadCache caches per-project read queries in Redis to protect PostgreSQL
// during thundering-herd Pull* bursts from hundreds of concurrent clients.
type ProjectReadCache interface {
	GetEnvironments(ctx context.Context, projectID string) ([]*domain.Environment, bool)
	SetEnvironments(ctx context.Context, projectID string, envs []*domain.Environment)
	GetFolders(ctx context.Context, projectID string) ([]*domain.Folder, bool)
	SetFolders(ctx context.Context, projectID string, folders []*domain.Folder)
	GetRequests(ctx context.Context, projectID string) ([]*domain.Request, bool)
	SetRequests(ctx context.Context, projectID string, requests []*domain.Request)
	InvalidateProject(ctx context.Context, projectID string)
}

type redisProjectReadCache struct {
	client *redis.Client
}

// NewProjectReadCache creates a Redis-backed read cache for project collections.
func NewProjectReadCache(client *redis.Client) ProjectReadCache {
	if client == nil {
		return nil
	}
	return &redisProjectReadCache{client: client}
}

func envCacheKey(projectID string) string     { return fmt.Sprintf("koda-api:cache:proj:%s:envs", projectID) }
func folderCacheKey(projectID string) string  { return fmt.Sprintf("koda-api:cache:proj:%s:folders", projectID) }
func requestCacheKey(projectID string) string { return fmt.Sprintf("koda-api:cache:proj:%s:requests", projectID) }

func getCachedSlice[T any](ctx context.Context, client *redis.Client, key string) ([]T, bool) {
	if client == nil {
		return nil, false
	}
	val, err := client.Get(ctx, key).Bytes()
	if err != nil {
		return nil, false
	}
	var out []T
	if err := json.Unmarshal(val, &out); err != nil {
		return nil, false
	}
	return out, true
}

func setCachedSlice[T any](ctx context.Context, client *redis.Client, key string, data []T) {
	if client == nil {
		return
	}
	b, err := json.Marshal(data)
	if err != nil {
		return
	}
	_ = client.Set(ctx, key, b, projectReadCacheTTL).Err()
}

func (c *redisProjectReadCache) GetEnvironments(ctx context.Context, projectID string) ([]*domain.Environment, bool) {
	return getCachedSlice[*domain.Environment](ctx, c.client, envCacheKey(projectID))
}

func (c *redisProjectReadCache) SetEnvironments(ctx context.Context, projectID string, envs []*domain.Environment) {
	setCachedSlice(ctx, c.client, envCacheKey(projectID), envs)
}

func (c *redisProjectReadCache) GetFolders(ctx context.Context, projectID string) ([]*domain.Folder, bool) {
	return getCachedSlice[*domain.Folder](ctx, c.client, folderCacheKey(projectID))
}

func (c *redisProjectReadCache) SetFolders(ctx context.Context, projectID string, folders []*domain.Folder) {
	setCachedSlice(ctx, c.client, folderCacheKey(projectID), folders)
}

func (c *redisProjectReadCache) GetRequests(ctx context.Context, projectID string) ([]*domain.Request, bool) {
	return getCachedSlice[*domain.Request](ctx, c.client, requestCacheKey(projectID))
}

func (c *redisProjectReadCache) SetRequests(ctx context.Context, projectID string, requests []*domain.Request) {
	setCachedSlice(ctx, c.client, requestCacheKey(projectID), requests)
}

func (c *redisProjectReadCache) InvalidateProject(ctx context.Context, projectID string) {
	if c.client == nil || projectID == "" {
		return
	}
	_ = c.client.Del(ctx, envCacheKey(projectID), folderCacheKey(projectID), requestCacheKey(projectID)).Err()
}
