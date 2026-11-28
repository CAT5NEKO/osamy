package infrastructure

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"github.com/CAT5NEKO/osamy/internal/domain"
	"github.com/go-redis/redis/v8"
)

const (
	cacheKeyPrefix     = "osamy:v3:"
	MaxCacheValueBytes = 64 * 1024
)

type RedisCacheRepository struct {
	redisClient *redis.Client
	expiration  time.Duration
}

func NewRedisCacheRepository(redisClient *redis.Client, expiration time.Duration) *RedisCacheRepository {
	return &RedisCacheRepository{
		redisClient: redisClient,
		expiration:  expiration,
	}
}

func (repository *RedisCacheRepository) Get(ctx context.Context, url string) (*domain.PageSummary, error) {
	serializedData, fetchError := repository.redisClient.Get(ctx, buildCacheKey(url)).Result()
	if errors.Is(fetchError, redis.Nil) {
		return nil, nil
	}
	if fetchError != nil {
		return nil, fetchError
	}

	var pageSummary domain.PageSummary
	if unmarshalError := json.Unmarshal([]byte(serializedData), &pageSummary); unmarshalError != nil {
		return nil, unmarshalError
	}

	pageSummary.Finalize()
	return &pageSummary, nil
}

func (repository *RedisCacheRepository) Set(ctx context.Context, url string, pageSummary *domain.PageSummary) error {
	serializedData, marshalError := json.Marshal(pageSummary)
	if marshalError != nil {
		return marshalError
	}
	if len(serializedData) > MaxCacheValueBytes {
		return nil
	}

	return repository.redisClient.Set(ctx, buildCacheKey(url), serializedData, repository.expiration).Err()
}

func buildCacheKey(url string) string {
	digest := sha256.Sum256([]byte(url))
	return cacheKeyPrefix + hex.EncodeToString(digest[:])
}
